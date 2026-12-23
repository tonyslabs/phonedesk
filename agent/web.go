package main

import (
	"crypto/subtle"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"time"
)

// webHandler sirve el modo IP. Escucha solo en loopback y se publica en la
// tailnet con `tailscale serve`, que aporta TLS y limita quién llega.
func webHandler(a *app) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		fmt.Fprint(w, a.page)
	})
	mux.HandleFunc("GET /editor", func(w http.ResponseWriter, r *http.Request) {
		if !local(r) {
			http.Error(w, "el editor solo se abre en la PC", http.StatusForbidden)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		fmt.Fprint(w, editorPage)
	})
	// Los comandos de los botones se ven y se cambian solo desde esta PC.
	mux.HandleFunc("GET /actions", func(w http.ResponseWriter, r *http.Request) {
		if !a.owner(r) {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(a.actions.list())
	})
	mux.HandleFunc("POST /actions", func(w http.ResponseWriter, r *http.Request) {
		if !a.owner(r) {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		raw, ok := readBody(w, r)
		if !ok {
			return
		}
		if err := a.actions.save(raw); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("GET /events", func(w http.ResponseWriter, r *http.Request) {
		f, ok := w.(http.Flusher)
		if !ok {
			http.Error(w, "sin streaming", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Cache-Control", "no-store")
		tick := time.NewTicker(time.Second)
		defer tick.Stop()
		sentArt := ""
		for {
			b, err := json.Marshal(withArt(a.stateFor(a.trusted(r)), &sentArt))
			if err != nil {
				return
			}
			if _, err := fmt.Fprintf(w, "data: %s\n\n", b); err != nil {
				return
			}
			f.Flush()
			select {
			case <-r.Context().Done():
				return
			case <-tick.C:
			}
		}
	})
	mux.HandleFunc("POST /action/{name}", func(w http.ResponseWriter, r *http.Request) {
		// La cabecera propia obliga a un preflight que otro sitio web no pasa.
		if r.Header.Get("X-Phonedesk") != "1" {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		name := r.PathValue("name")
		if !isBuiltin(name) && !a.trusted(r) {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		if !a.actions.run(name) {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("POST /config", func(w http.ResponseWriter, r *http.Request) {
		if !a.trusted(r) {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		raw, ok := readBody(w, r)
		if !ok {
			return
		}
		if err := a.config.set(raw); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	// Cualquier script de la PC puede mostrar un dato. No entra por la red:
	// `tailscale serve` conserva el nombre *.ts.net y aquí solo vale loopback.
	mux.HandleFunc("POST /push/{key}", func(w http.ResponseWriter, r *http.Request) {
		if !local(r) {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		raw, ok := readBody(w, r)
		if !ok {
			return
		}
		key := r.PathValue("key")
		if !keyRe.MatchString(key) || !json.Valid(raw) {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if !a.data.push(key, raw) {
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	a.adminRoutes(mux)
	return onlyKnownHosts(mux)
}

// onlyKnownHosts corta el DNS rebinding: solo se atiende por loopback o por la tailnet.
func onlyKnownHosts(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Sin marcos ajenos: enmarcar el panel permitiría robar toques con sus permisos.
		w.Header().Set("X-Frame-Options", "SAMEORIGIN")
		w.Header().Set("Content-Security-Policy", "frame-ancestors 'self'")
		host := hostname(r.Host)
		if host != "127.0.0.1" && host != "localhost" && !strings.HasSuffix(host, ".ts.net") {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func hostname(hostport string) string {
	if h, _, err := net.SplitHostPort(hostport); err == nil {
		return h
	}
	return hostport
}

// readBody exige la cabecera propia (contra CSRF) y limita el tamaño.
func readBody(w http.ResponseWriter, r *http.Request) ([]byte, bool) {
	if r.Header.Get("X-Phonedesk") != "1" {
		w.WriteHeader(http.StatusForbidden)
		return nil, false
	}
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxConfig))
	if err != nil {
		w.WriteHeader(http.StatusRequestEntityTooLarge)
		return nil, false
	}
	return raw, true
}

// local indica que la petición viene de esta PC y no de `tailscale serve`, que
// puede conservar un Host falso pero siempre añade X-Forwarded-For.
func local(r *http.Request) bool {
	host := hostname(r.Host)
	return (host == "127.0.0.1" || host == "localhost") && r.Header.Get("X-Forwarded-For") == ""
}

// trusted decide quién puede editar y usar los botones propios sin cable: esta
// PC o el usuario de la tailnet indicado en PHONEDESK_LOGIN.
func (a *app) trusted(r *http.Request) bool {
	return local(r) || (a.login != "" && r.Header.Get("Tailscale-User-Login") == a.login)
}

// owner exige además la clave del editor: es lo único que permite ver o definir comandos.
func (a *app) owner(r *http.Request) bool {
	got := r.Header.Get("X-Phonedesk-Token")
	return local(r) && a.token != "" && subtle.ConstantTimeCompare([]byte(got), []byte(a.token)) == 1
}
