package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestActionRequiresHeaderAndKnownName(t *testing.T) {
	h := webHandler(&collector{}, "")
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
	webHandler(&collector{}, "").ServeHTTP(res, httptest.NewRequest(http.MethodGet, "http://evil.example/", nil))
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
