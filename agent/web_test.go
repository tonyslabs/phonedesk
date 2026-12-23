package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestActionRequiresHeaderAndKnownName(t *testing.T) {
	h := webHandler(testApp(t))
	for _, tc := range []struct {
		header, path string
		want         int
	}{
		{"", "/action/play", http.StatusForbidden},
		{"1", "/action/rm", http.StatusNotFound},
	} {
		req := httptest.NewRequest(http.MethodPost, "http://localhost"+tc.path, nil)
		req.Header.Set("X-Phonedesk", tc.header)
		res := httptest.NewRecorder()
		h.ServeHTTP(res, req)
		if res.Code != tc.want {
			t.Errorf("%s: got %d, want %d", tc.path, res.Code, tc.want)
		}
	}
}

func TestForeignHostIsRejected(t *testing.T) {
	res := httptest.NewRecorder()
	webHandler(testApp(t)).ServeHTTP(res, httptest.NewRequest(http.MethodGet, "http://evil.example/", nil))
	if res.Code != http.StatusForbidden {
		t.Errorf("got %d", res.Code)
	}
}

func TestParsers(t *testing.T) {
	busy, total := cpuTimes("cpu  10 0 10 70 10 0 0 0 5 0\n")
	if busy != 20 || total != 100 {
		t.Errorf("cpu: %d/%d", busy, total)
	}
	if got := ramPercent("MemTotal: 1000 kB\nMemAvailable: 250 kB\n"); got != 75 {
		t.Errorf("ram: %d", got)
	}
}

func TestRenderPanelEmbedsFont(t *testing.T) {
	if p := renderPanel(); strings.Contains(p, "DOTO_BASE64") || !strings.Contains(p, "base64,AA") {
		t.Error("la fuente no quedó incrustada")
	}
}

func testApp(t *testing.T) *app {
	s, err := openStore(filepath.Join(t.TempDir(), "config.json"))
	if err != nil {
		t.Fatal(err)
	}
	return &app{data: newCollector(), config: s, actions: &runner{}}
}

func TestConfigValidation(t *testing.T) {
	a := testApp(t)
	if err := defaultConfig().validate(); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{
		`{"accent":"red","font":"mono","pages":[{}]}`,
		`{"accent":"#ffffff","font":"mono","pages":[]}`,
		`{"accent":"#ffffff","font":"mono","pages":[{"widgets":[{"type":"web","w":1,"h":1,"url":"javascript:alert(1)"}]}]}`,
		`{"accent":"#ffffff","font":"mono","pages":[{"widgets":[{"type":"x","w":1,"h":1}]}]}`,
	} {
		if a.config.set([]byte(bad)) == nil {
			t.Errorf("se aceptó %s", bad)
		}
	}
	a.handle(`cfg:{"accent":"#00ff00","font":"mono","pages":[{"widgets":[]}]}`)
	again, err := openStore(a.config.path)
	if err != nil || again.get().Accent != "#00ff00" {
		t.Fatalf("no persistió: %v %+v", err, again.get())
	}
}

func TestPushOnlyFromLoopback(t *testing.T) {
	a := testApp(t)
	h := webHandler(a)
	for url, want := range map[string]int{
		"http://127.0.0.1:7421/push/x": http.StatusNoContent,
		"http://pc.tail.ts.net/push/x": http.StatusForbidden,
	} {
		req := httptest.NewRequest(http.MethodPost, url, strings.NewReader(`{"value":1}`))
		req.Header.Set("X-Phonedesk", "1")
		res := httptest.NewRecorder()
		h.ServeHTTP(res, req)
		if res.Code != want {
			t.Errorf("%s: %d", url, res.Code)
		}
	}
	if string(a.data.get().Data["x"]) != `{"value":1}` {
		t.Error("no se guardó el dato")
	}
}

func TestRemoteNeedsTrustedLogin(t *testing.T) {
	a := testApp(t)
	a.login = "yo@example.com"
	h := webHandler(a)
	body := `{"accent":"#00ff00","font":"mono","pages":[{}]}`
	for login, want := range map[string]int{"": http.StatusForbidden, "otro@example.com": http.StatusForbidden, "yo@example.com": http.StatusNoContent} {
		req := httptest.NewRequest(http.MethodPost, "http://pc.tail.ts.net/config", strings.NewReader(body))
		req.Header.Set("X-Phonedesk", "1")
		req.Header.Set("X-Forwarded-For", "100.0.0.1")
		req.Header.Set("Tailscale-User-Login", login)
		res := httptest.NewRecorder()
		h.ServeHTTP(res, req)
		if res.Code != want {
			t.Errorf("%q: %d", login, res.Code)
		}
	}
	// Un Host falso reenviado por el proxy no cuenta como local.
	req := httptest.NewRequest(http.MethodPost, "http://127.0.0.1/push/x", strings.NewReader("{}"))
	req.Header.Set("X-Phonedesk", "1")
	req.Header.Set("X-Forwarded-For", "100.0.0.1")
	res := httptest.NewRecorder()
	h.ServeHTTP(res, req)
	if res.Code != http.StatusForbidden {
		t.Errorf("push: %d", res.Code)
	}
	if w := a.config.get().Pages[0].Widgets; w == nil {
		t.Error("widgets quedó en null")
	}
}

func TestDamagedConfigIsKept(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, []byte("{roto"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := openStore(path); err == nil {
		t.Fatal("se esperaba error")
	}
	if kept, _ := filepath.Glob(path + ".bad-*"); len(kept) != 1 {
		t.Fatal("no se apartó el archivo dañado")
	}
}

func TestUntrustedViewAndHeaders(t *testing.T) {
	a := testApp(t)
	a.data.push("secreto", []byte(`{}`))
	if err := a.config.set([]byte(`{"accent":"#00ff00","font":"mono","pages":[{"widgets":[{"type":"note","w":1,"h":1,"text":"privado"}]}]}`)); err != nil {
		t.Fatal(err)
	}
	s := a.stateFor(false)
	if s.Data != nil || s.Config.Pages[0].Widgets[0].Text != "" || a.config.get().Pages[0].Widgets[0].Text != "privado" {
		t.Errorf("vista no confiable: %+v", s)
	}
	if validURL("https://foo bar") || validURL("https://") {
		t.Error("URL inválida aceptada")
	}
	res := httptest.NewRecorder()
	webHandler(a).ServeHTTP(res, httptest.NewRequest(http.MethodGet, "http://localhost/", nil))
	if res.Header().Get("X-Frame-Options") != "SAMEORIGIN" {
		t.Error("falta X-Frame-Options")
	}
}

func TestEditorAndActionsAreLocalOnly(t *testing.T) {
	a := testApp(t)
	a.login = "yo@example.com"
	a.actions = &runner{path: filepath.Join(t.TempDir(), "actions.json")}
	h := webHandler(a)
	for _, path := range []string{"/editor", "/actions"} {
		req := httptest.NewRequest(http.MethodGet, "http://pc.tail.ts.net"+path, nil)
		req.Header.Set("Tailscale-User-Login", a.login)
		req.Header.Set("X-Forwarded-For", "100.0.0.1")
		res := httptest.NewRecorder()
		h.ServeHTTP(res, req)
		if res.Code != http.StatusForbidden {
			t.Errorf("%s remoto: %d", path, res.Code)
		}
	}
	if err := a.actions.save([]byte(`{"play":{"label":"x","argv":["id"]}}`)); err == nil {
		t.Error("se pudo pisar un control de fábrica")
	}
	if err := a.actions.save([]byte(`{"hola":{"label":"Hola","argv":["true"]}}`)); err != nil || len(a.actions.buttons()) != 1 {
		t.Fatalf("no guardó: %v", err)
	}
}

func TestSliderAndArt(t *testing.T) {
	for _, bad := range []string{"vol:101", "vol:-1", "vol:5;id", "rm:1", "vol"} {
		if _, ok := slider(bad); ok {
			t.Errorf("aceptado %q", bad)
		}
	}
	if a, ok := slider("vol:40"); !ok || a.Argv[2] != "40" {
		t.Error("vol:40")
	}
	secret := filepath.Join(t.TempDir(), "secreto")
	os.WriteFile(secret, []byte("clave privada"), 0o600)
	if artSource("file://"+secret) != "" || artSource("http://x/y.png") != "" || artSource("file:///dev/zero") != "" {
		t.Error("carátula que no es imagen aceptada")
	}
}

func TestActionsNeedToken(t *testing.T) {
	a := testApp(t)
	a.token = "clave-de-prueba-muy-larga"
	a.actions = &runner{path: filepath.Join(t.TempDir(), "actions.json")}
	h := webHandler(a)
	for token, want := range map[string]int{"": http.StatusForbidden, "otra": http.StatusForbidden, a.token: http.StatusNoContent} {
		req := httptest.NewRequest(http.MethodPost, "http://127.0.0.1/actions", strings.NewReader(`{"x":{"label":"x","argv":["true"]}}`))
		req.Header.Set("X-Phonedesk", "1")
		req.Header.Set("X-Phonedesk-Token", token)
		res := httptest.NewRecorder()
		h.ServeHTTP(res, req)
		if res.Code != want {
			t.Errorf("%q: %d", token, res.Code)
		}
	}
}
