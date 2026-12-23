// Command phonedesk-agent muestra datos de la PC en el teléfono conectado por cable.
package main

import (
	"context"
	_ "embed"
	"encoding/base64"
	"log"
	"net"
	"net/http"
	"strings"
	"time"
)

const (
	appPort = 7420
	webAddr = "127.0.0.1:7421"
)

//go:embed panel.html
var panelTemplate string

//go:embed doto.ttf
var doto []byte

// renderPanel mete la fuente dentro del HTML para que el modo cable no pida nada fuera.
func renderPanel() string {
	return strings.Replace(panelTemplate, "DOTO_BASE64", base64.StdEncoding.EncodeToString(doto), 1)
}

func main() {
	page := renderPanel()
	c := &collector{snap: snapshot{System: system{Battery: -1}}}
	go c.run(context.Background())
	go func() {
		srv := &http.Server{Addr: webAddr, Handler: webHandler(c, page), ReadHeaderTimeout: 5 * time.Second}
		log.Printf("modo IP en http://%s", webAddr)
		log.Print(srv.ListenAndServe())
	}()

	last := ""
	for {
		conn, err := dialUSB(appPort)
		if err == nil {
			log.Print("conectado por cable")
			last = ""
			err = serve(conn, c, page)
		}
		// Solo se registra cuando el error cambia, para no llenar el log al reintentar.
		if err.Error() != last {
			last = err.Error()
			log.Print(last)
		}
		time.Sleep(2 * time.Second)
	}
}

// serve envía el panel y los datos hasta que la conexión se corte.
func serve(conn net.Conn, c *collector, page string) error {
	defer conn.Close()
	done := make(chan error, 1)
	go func() {
		for {
			m, err := readFrame(conn)
			if err != nil {
				done <- err
				return
			}
			if m.Type == "action" {
				runAction(m.Name)
			}
		}
	}()

	send := func(m message) error {
		conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
		return writeFrame(conn, m)
	}
	if err := send(message{Type: "html", HTML: page}); err != nil {
		return err
	}
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	for {
		select {
		case err := <-done:
			return err
		case <-tick.C:
			if err := send(message{Type: "data", Data: c.get()}); err != nil {
				return err
			}
		}
	}
}
