package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestStartPage(t *testing.T) {
	dir := t.TempDir()
	if p := startPage(dir, true); strings.Contains(p, "location.replace") {
		t.Error("sin clave no debe saltar")
	}
	if err := os.WriteFile(filepath.Join(dir, "editor-token"), []byte("secreta\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if p := startPage(dir, true); !strings.Contains(p, `"http://127.0.0.1:7421/admin#secreta"`) {
		t.Error(p)
	}
	if p := startPage(dir, false); strings.Contains(p, "secreta") {
		t.Error("sin agente no se entrega la clave")
	}
}
