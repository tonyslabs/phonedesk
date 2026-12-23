package main

import (
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

//go:embed admin.html
var adminPage string

const releaseURL = "https://github.com/tonyslabs/phonedesk/releases/latest/download/"

// logRing guarda las últimas líneas del registro para verlas desde el panel.
type logRing struct {
	mu    sync.Mutex
	lines []string
}

func (l *logRing) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.lines = append(l.lines, strings.TrimRight(string(p), "\n"))
	if len(l.lines) > 200 {
		l.lines = slices.Clone(l.lines[len(l.lines)-200:])
	}
	return len(p), nil
}

func (l *logRing) tail() []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]string{}, l.lines...)
}

var logs = &logRing{}

// signingExpiry lee lo que deja el aviso de firma de iOS; vacío si no se usa.
func signingExpiry() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	b, err := os.ReadFile(filepath.Join(home, ".local/state/phonedesk/expiry"))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

func (a *app) adminRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /admin", func(w http.ResponseWriter, r *http.Request) {
		if !local(r) {
			http.Error(w, "el panel de administración solo se abre en la PC", http.StatusForbidden)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		fmt.Fprint(w, adminPage)
	})
	mux.HandleFunc("GET /admin/status", func(w http.ResponseWriter, r *http.Request) {
		if !a.owner(r) {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{
			"phones": a.phones.list(), "login": a.login, "address": webAddr,
			"expiry": signingExpiry(), "log": logs.tail(),
		})
	})
	mux.HandleFunc("POST /admin/phone", func(w http.ResponseWriter, r *http.Request) {
		var req struct{ ID, Action string }
		if !a.adminBody(w, r, &req) {
			return
		}
		var err error
		switch req.Action {
		case "approve":
			err = a.phones.approve(req.ID, true)
		case "revoke":
			err = a.phones.approve(req.ID, false)
		case "forget":
			err = a.phones.forget(req.ID)
		case "install":
			err = installAPK(r.Context(), req.ID)
		default:
			err = fmt.Errorf("acción desconocida")
		}
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
}

func (a *app) adminBody(w http.ResponseWriter, r *http.Request, into any) bool {
	if !a.owner(r) {
		w.WriteHeader(http.StatusForbidden)
		return false
	}
	raw, ok := readBody(w, r)
	if !ok {
		return false
	}
	if err := json.Unmarshal(raw, into); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return false
	}
	return true
}

// checksum devuelve el SHA-256 que un archivo SHA256SUMS anota para name.
func checksum(sums, name string) string {
	for _, line := range strings.Split(sums, "\n") {
		if f := strings.Fields(line); len(f) == 2 && f[1] == name {
			return f[0]
		}
	}
	return ""
}

func download(ctx context.Context, url string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("descarga: %s", res.Status)
	}
	return io.ReadAll(io.LimitReader(res.Body, 100<<20))
}

// installAPK baja la app del último release, comprueba su suma y la instala.
func installAPK(ctx context.Context, serial string) error {
	list, err := adb("devices", "-l")
	if err != nil {
		return err
	}
	// Solo un equipo que esté por cable ahora: el dato no llega a adb sin comprobar.
	if !slices.Contains(cabled(list), serial) {
		return fmt.Errorf("ese Android no está conectado por cable")
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	sums, err := download(ctx, releaseURL+"SHA256SUMS")
	if err != nil {
		return err
	}
	apk, err := download(ctx, releaseURL+"phonedesk.apk")
	if err != nil {
		return err
	}
	got := sha256.Sum256(apk)
	if hex.EncodeToString(got[:]) != checksum(string(sums), "phonedesk.apk") {
		return fmt.Errorf("la suma del APK no coincide")
	}
	f, err := os.CreateTemp("", "phonedesk-*.apk")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(apk)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	out, err := exec.CommandContext(ctx, "adb", "-s", serial, "install", "-r", f.Name()).CombinedOutput()
	if err != nil {
		if strings.Contains(string(out), "INSTALL_FAILED_UPDATE_INCOMPATIBLE") {
			return fmt.Errorf("hay otra versión firmada distinto: desinstalala del teléfono y volvé a probar")
		}
		return fmt.Errorf("adb install: %s", strings.TrimSpace(string(out)))
	}
	_, err = adb("-s", serial, "shell", "am", "start", "-n", androidPkg+"/.MainActivity")
	return err
}
