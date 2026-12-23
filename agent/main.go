// Command phonedesk-agent muestra datos de la PC en el teléfono conectado por cable.
package main

import (
	"context"
	"crypto/rand"
	_ "embed"
	"encoding/base64"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	appPort = 7420
	webAddr = "127.0.0.1:7421"
)

//go:embed panel.html
var panelTemplate string

//go:embed editor.html
var editorPage string

//go:embed doto.ttf
var doto []byte

// renderPanel mete la fuente dentro del HTML para que el modo cable no pida nada fuera.
func renderPanel() string {
	return strings.Replace(panelTemplate, "DOTO_BASE64", base64.StdEncoding.EncodeToString(doto), 1)
}

func main() {
	dir, err := os.UserConfigDir()
	if err != nil {
		log.Fatal(err)
	}
	dir = filepath.Join(dir, "phonedesk")
	if len(os.Args) > 1 && (os.Args[1] == "admin" || os.Args[1] == "editor") {
		if err := openPage(dir, os.Args[1]); err != nil {
			log.Fatal(err)
		}
		return
	}
	log.SetOutput(io.MultiWriter(os.Stderr, logs))
	token, err := loadToken(dir)
	if err != nil {
		log.Printf("clave del editor: %v (no se podrán editar botones)", err)
	}
	config, err := openStore(filepath.Join(dir, "config.json"))
	if err != nil {
		log.Printf("config.json: %v (se usa el diseño de fábrica)", err)
	}
	actions, err := openRunner(filepath.Join(dir, "actions.json"))
	if err != nil {
		log.Printf("actions.json: %v", err)
	}
	a := &app{data: newCollector(), config: config, actions: actions, page: renderPanel(), login: os.Getenv("PHONEDESK_LOGIN"), token: token}
	if a.phones, err = openRegistry(filepath.Join(dir, "phones.json")); err != nil {
		log.Printf("phones.json: %v (hay que aprobar los teléfonos de nuevo)", err)
	}
	go a.data.run(context.Background())
	// Sin su puerto el agente no sigue: otro proceso estaría recibiendo la clave del panel.
	ln, err := listener()
	if err != nil {
		log.Fatal(err)
	}
	go func() {
		srv := &http.Server{Handler: webHandler(a), ReadHeaderTimeout: 5 * time.Second}
		log.Printf("modo IP en http://%s", webAddr)
		log.Fatal(srv.Serve(ln))
	}()

	go a.phones.watch()
	// Cada tipo de teléfono tiene su propio cable; pueden estar los dos a la vez.
	go a.cable("Android", func() (net.Conn, string, error) { return dialADB(a.phones) })
	a.cable("iPhone", func() (net.Conn, string, error) { return dialUSB(appPort, a.phones) })
}

// cable mantiene una conexión con un tipo de teléfono y la recupera si se corta.
func (a *app) cable(name string, dial func() (net.Conn, string, error)) {
	last := ""
	for {
		conn, id, err := dial()
		if err == nil {
			if a.phones.connected(id, conn) {
				log.Printf("%s: conectado por cable", name)
				last = ""
				err = a.serve(conn)
				a.phones.disconnected(id)
			} else {
				conn.Close()
				err = fmt.Errorf("se retiró la aprobación")
			}
		}
		// Solo se registra cuando el error cambia, para no llenar el log al reintentar.
		if err.Error() != last {
			last = err.Error()
			log.Printf("%s: %s", name, last)
		}
		time.Sleep(2 * time.Second)
	}
}

// serve envía el panel y los datos hasta que la conexión se corte.
func (a *app) serve(conn net.Conn) error {
	defer conn.Close()
	// Clave de esta conexión: solo la conoce el panel. Una web embebida no puede
	// leerla, así que no puede disparar acciones por el puente de la app.
	key := rand.Text()
	done := make(chan error, 1)
	go func() {
		for {
			m, err := readFrame(conn)
			if err != nil {
				done <- err
				return
			}
			if msg, ok := strings.CutPrefix(m.Name, key+"|"); ok && m.Type == "action" {
				a.handle(msg)
			}
		}
	}()

	send := func(m message) error {
		conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
		return writeFrame(conn, m)
	}
	if err := send(message{Type: "html", HTML: strings.Replace(a.page, "CABLE_KEY", key, 1)}); err != nil {
		return err
	}
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	sentArt := ""
	for {
		select {
		case err := <-done:
			return err
		case <-tick.C:
			if err := send(message{Type: "data", Data: withArt(a.state(), &sentArt)}); err != nil {
				return err
			}
		}
	}
}
