// Command phonedesk-agent muestra datos de la PC en el teléfono conectado por cable.
package main

import (
	_ "embed"
	"log"
	"net"
	"os"
	"strings"
	"time"
)

const appPort = 7420

//go:embed panel.html
var panel string

func main() {
	last := ""
	for {
		c, err := dialUSB(appPort)
		if err == nil {
			log.Print("conectado por cable")
			last = ""
			err = serve(c)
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
func serve(c net.Conn) error {
	defer c.Close()
	done := make(chan error, 1)
	go func() {
		for {
			m, err := readFrame(c)
			if err != nil {
				done <- err
				return
			}
			// En el prototipo las acciones solo se registran; no ejecutan nada.
			log.Printf("acción del teléfono: %q", m.Name)
		}
	}()

	send := func(m message) error {
		c.SetWriteDeadline(time.Now().Add(5 * time.Second))
		return writeFrame(c, m)
	}
	if err := send(message{Type: "html", HTML: panel}); err != nil {
		return err
	}
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	for {
		select {
		case err := <-done:
			return err
		case <-tick.C:
			if err := send(message{Type: "data", Data: stats()}); err != nil {
				return err
			}
		}
	}
}

func stats() map[string]string {
	host, _ := os.Hostname()
	load, _ := os.ReadFile("/proc/loadavg")
	mem, _ := os.ReadFile("/proc/meminfo")
	free := ""
	for _, line := range strings.Split(string(mem), "\n") {
		if f := strings.Fields(line); len(f) > 1 && f[0] == "MemAvailable:" {
			free = f[1] + " kB"
		}
	}
	loadNow, _, _ := strings.Cut(string(load), " ")
	return map[string]string{
		"host": host,
		"time": time.Now().Format("15:04:05"),
		"load": loadNow,
		"free": free,
	}
}
