package main

import (
	"net"
	"os"
	"strconv"
)

// listener usa el puerto que entrega systemd (phonedesk.socket) si lo hay: así
// no queda libre ni mientras el agente se reinicia.
func listener() (net.Listener, error) {
	if os.Getenv("LISTEN_PID") == strconv.Itoa(os.Getpid()) && os.Getenv("LISTEN_FDS") == "1" {
		f := os.NewFile(3, "phonedesk.socket")
		defer f.Close()
		return net.FileListener(f)
	}
	return net.Listen("tcp", webAddr)
}
