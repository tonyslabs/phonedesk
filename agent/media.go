package main

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"time"
)

type track struct {
	Status   string  `json:"status"`
	Title    string  `json:"title"`
	Artist   string  `json:"artist"`
	Album    string  `json:"album"`
	ArtID    string  `json:"artId"`
	Position float64 `json:"position"` // segundos
	Length   float64 `json:"length"`   // segundos; 0 si no se sabe
}

type volume struct {
	Percent int  `json:"percent"`
	Muted   bool `json:"muted"`
}

// maxArt limita la carátula: viaja entera dentro de un mensaje.
const maxArt = 2 << 20

// arts recuerda las carátulas ya leídas, por identificador.
var arts = struct {
	sync.Mutex
	byID map[string]string
}{byID: map[string]string{}}

func output(name string, args ...string) (string, bool) {
	ctx, cancel := context.WithTimeout(context.Background(), 800*time.Millisecond)
	defer cancel()
	out, err := exec.CommandContext(ctx, name, args...).Output()
	return strings.TrimRight(string(out), "\n"), err == nil
}

func nowPlaying() *track {
	out, ok := output("playerctl", "metadata", "--format",
		"{{status}}\x1f{{title}}\x1f{{artist}}\x1f{{album}}\x1f{{position}}\x1f{{mpris:length}}\x1f{{mpris:artUrl}}")
	f := strings.Split(out, "\x1f")
	if !ok || len(f) != 7 || f[1] == "" {
		return nil
	}
	return &track{Status: f[0], Title: f[1], Artist: f[2], Album: f[3],
		Position: micros(f[4]), Length: micros(f[5]), ArtID: loadArt(f[6])}
}

func micros(s string) float64 {
	n, _ := strconv.ParseFloat(s, 64)
	return n / 1e6
}

// loadArt convierte la carátula en algo que el teléfono pueda mostrar y devuelve su identificador.
func loadArt(raw string) string {
	if raw == "" {
		return ""
	}
	stamp := raw
	// Algunos reproductores reescriben siempre la misma ruta.
	if u, err := url.Parse(raw); err == nil && u.Scheme == "file" {
		if info, err := os.Stat(u.Path); err == nil {
			stamp += info.ModTime().String()
		}
	}
	sum := sha256.Sum256([]byte(stamp))
	id := hex.EncodeToString(sum[:8])
	arts.Lock()
	defer arts.Unlock()
	if _, done := arts.byID[id]; done {
		return id
	}
	src := artSource(raw)
	if src == "" {
		return ""
	}
	if len(arts.byID) > 20 {
		clear(arts.byID)
	}
	arts.byID[id] = src
	return id
}

// artSource acepta una dirección https o un archivo local que de verdad sea una imagen.
func artSource(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	if u.Scheme == "https" {
		return raw
	}
	if u.Scheme != "file" {
		return ""
	}
	// Cualquier reproductor elige la ruta: solo se leen archivos normales y con forma de imagen.
	info, err := os.Stat(u.Path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > maxArt {
		return ""
	}
	f, err := os.Open(u.Path)
	if err != nil {
		return ""
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, maxArt))
	if err != nil {
		return ""
	}
	kind := http.DetectContentType(b)
	if kind != "image/jpeg" && kind != "image/png" && kind != "image/webp" {
		return ""
	}
	return "data:" + kind + ";base64," + base64.StdEncoding.EncodeToString(b)
}

func artByID(id string) string {
	arts.Lock()
	defer arts.Unlock()
	return arts.byID[id]
}

func currentVolume() *volume {
	// pamixer sale con error si está silenciado, así que solo se mira la salida.
	out, _ := output("pamixer", "--get-volume", "--get-mute")
	f := strings.Fields(out)
	if len(f) != 2 {
		return nil
	}
	n, err := strconv.Atoi(f[1])
	if err != nil {
		return nil
	}
	return &volume{Percent: n, Muted: f[0] == "true"}
}
