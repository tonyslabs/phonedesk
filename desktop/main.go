// Command phonedesk es la ventana de escritorio del panel de administración.
// Todo el panel lo sirve el agente; esto solo lo muestra con su clave.
package main

import (
	"fmt"
	"html"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/linux"
)

const agent = "http://127.0.0.1:7421"

// startPage salta al panel si el agente responde; si no, lo explica y reintenta.
func startPage(dir string, up bool) string {
	token, err := os.ReadFile(filepath.Join(dir, "editor-token"))
	if up && err == nil {
		url := agent + "/admin#" + strings.TrimSpace(string(token))
		return `<!doctype html><meta charset="utf-8"><script>location.replace(` + fmt.Sprintf("%q", url) + `)</script>`
	}
	reason := "el agente no está corriendo"
	if up {
		reason = "no se pudo leer la clave: " + err.Error()
	}
	return `<!doctype html><meta charset="utf-8"><meta http-equiv="refresh" content="3">` +
		`<body style="background:#08080a;color:#9a9aa0;font:16px system-ui;display:grid;place-content:center;height:100vh;margin:0;text-align:center">` +
		`<p>phonedesk: ` + html.EscapeString(reason) + `</p><p>Se reintenta solo.</p>`
}

func alive() bool {
	client := http.Client{Timeout: time.Second}
	res, err := client.Get(agent + "/admin")
	if err != nil {
		return false
	}
	res.Body.Close()
	return res.StatusCode == http.StatusOK
}

func main() {
	config, err := os.UserConfigDir()
	if err != nil {
		log.Fatal(err)
	}
	dir := filepath.Join(config, "phonedesk")
	err = wails.Run(&options.App{
		Title:     "phonedesk",
		Width:     1200,
		Height:    760,
		MinWidth:  900,
		MinHeight: 560,
		AssetServer: &assetserver.Options{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Header().Set("Cache-Control", "no-store")
			fmt.Fprint(w, startPage(dir, alive()))
		})},
		Linux: &linux.Options{ProgramName: "phonedesk"},
	})
	if err != nil {
		log.Fatal(err)
	}
}
