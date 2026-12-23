package main

import (
	"crypto/rand"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// loadToken devuelve la clave del editor, creándola si falta. Solo la puede leer
// el dueño: estar en loopback no basta para definir comandos, porque cualquier
// usuario o proceso de la PC llega hasta ahí.
func loadToken(dir string) (string, error) {
	path := filepath.Join(dir, "editor-token")
	b, err := os.ReadFile(path)
	if err == nil && len(strings.TrimSpace(string(b))) >= 20 {
		return strings.TrimSpace(string(b)), nil
	}
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return "", err
	}
	token := rand.Text()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	return token, os.WriteFile(path, []byte(token), 0o600)
}

// openPage abre el panel o el editor con la clave. Va en un archivo privado y no en los
// argumentos del navegador, que otros usuarios pueden ver.
func openPage(dir, page string) error {
	token, err := loadToken(dir)
	if err != nil {
		return err
	}
	jump := filepath.Join(dir, "abrir-"+page+".html")
	html := fmt.Sprintf(`<meta http-equiv="refresh" content="0;url=http://%s/%s#%s">`, webAddr, page, token)
	if err := os.WriteFile(jump, []byte(html), 0o600); err != nil {
		return err
	}
	return exec.Command("xdg-open", jump).Run()
}
