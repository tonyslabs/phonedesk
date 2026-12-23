package main

import (
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"strings"
	"time"
)

// webHandler sirve el modo IP. Escucha solo en loopback y se publica en la
// tailnet con `tailscale serve`, que aporta TLS y limita quién llega.
func webHandler(c *collector, page string) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		fmt.Fprint(w, page)
	})
	mux.HandleFunc("GET /events", func(w http.ResponseWriter, r *http.Request) {
		f, ok := w.(http.Flusher)
		if !ok {
			http.Error(w, "sin streaming", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Cache-Control", "no-store")
		tick := time.NewTicker(time.Second)
		defer tick.Stop()
		for {
			b, err := json.Marshal(c.get())
			if err != nil {
				return
			}
			if _, err := fmt.Fprintf(w, "data: %s\n\n", b); err != nil {
				return
			}
			f.Flush()
			select {
			case <-r.Context().Done():
				return
			case <-tick.C:
			}
		}
	})
	mux.HandleFunc("POST /action/{name}", func(w http.ResponseWriter, r *http.Request) {
		// La cabecera propia obliga a un preflight que otro sitio web no pasa.
		if r.Header.Get("X-Phonedesk") != "1" {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		if !runAction(r.PathValue("name")) {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	return onlyKnownHosts(mux)
}

// onlyKnownHosts corta el DNS rebinding: solo se atiende por loopback o por la tailnet.
func onlyKnownHosts(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host := r.Host
		if h, _, err := net.SplitHostPort(host); err == nil {
			host = h
		}
		if host != "127.0.0.1" && host != "localhost" && !strings.HasSuffix(host, ".ts.net") {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}
