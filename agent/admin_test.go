package main

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

func TestAdminNeedsOwner(t *testing.T) {
	a := testApp(t)
	a.token = "clave-de-prueba-muy-larga"
	var err error
	if a.phones, err = openRegistry(filepath.Join(t.TempDir(), "phones.json")); err != nil {
		t.Fatal(err)
	}
	a.phones.allow("x", "Android", "uno")
	h := webHandler(a)
	try := func(method, path, host, token string, own bool, forwarded string) int {
		req := httptest.NewRequest(method, "http://"+host+path, strings.NewReader(`{"id":"x","action":"approve"}`))
		req.Header.Set("X-Phonedesk-Token", token)
		if own {
			req.Header.Set("X-Phonedesk", "1")
		}
		if forwarded != "" {
			req.Header.Set("X-Forwarded-For", forwarded)
		}
		res := httptest.NewRecorder()
		h.ServeHTTP(res, req)
		return res.Code
	}
	for name, code := range map[string]int{
		"estado sin clave":  try("GET", "/admin/status", "127.0.0.1", "", true, ""),
		"aprobar sin clave": try("POST", "/admin/phone", "127.0.0.1", "", true, ""),
		"por la tailnet":    try("POST", "/admin/phone", "pc.ts.net", a.token, true, "100.1.2.3"),
		"reenviado":         try("GET", "/admin/status", "127.0.0.1", a.token, true, "100.1.2.3"),
		"sin cabecera":      try("POST", "/admin/phone", "127.0.0.1", a.token, false, ""),
		"panel por tailnet": try("GET", "/admin", "pc.ts.net", "", false, "100.1.2.3"),
	} {
		if code != http.StatusForbidden {
			t.Errorf("%s: %d", name, code)
		}
	}
	if a.phones.allow("x", "Android", "uno") {
		t.Fatal("nadie sin permiso debe aprobar")
	}
	if code := try("POST", "/admin/phone", "127.0.0.1", a.token, true, ""); code != http.StatusNoContent {
		t.Errorf("dueño: %d", code)
	}
}

func TestModelOf(t *testing.T) {
	list := "ABC  device usb:1-1 product:p model:Galaxy_S21 device:o1s\n"
	if got := modelOf(list, "ABC"); got != "Galaxy S21" {
		t.Error(got)
	}
	if got := modelOf(list, "otro"); got != "Android" {
		t.Error(got)
	}
}
