package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

// Widget es una ficha del tablero. La rejilla de cada página es de 4×2.
type Widget struct {
	Type string `json:"type"`
	W    int    `json:"w"`
	H    int    `json:"h"`
	Text string `json:"text,omitempty"` // nota
	URL  string `json:"url,omitempty"`  // página web
	Key  string `json:"key,omitempty"`  // dato propio

	Color string   `json:"color,omitempty"` // acento propio de la ficha
	Style string   `json:"style,omitempty"` // variante de dibujo
	Keys  []string `json:"keys,omitempty"`  // agentes del widget de IA
}

type Page struct {
	Widgets []Widget `json:"widgets"`
}

// Config es el diseño que se edita desde el teléfono. No contiene comandos.
type Config struct {
	Accent string `json:"accent"`
	Font   string `json:"font"`
	Card   string `json:"card,omitempty"`
	Radius string `json:"radius,omitempty"`
	Back   string `json:"back,omitempty"`
	Pages  []Page `json:"pages"`
}

const (
	maxConfig  = 64 << 10
	maxPages   = 8
	maxWidgets = 16
)

var (
	widgetTypes = map[string]bool{"clock": true, "system": true, "music": true, "buttons": true,
		"note": true, "web": true, "data": true, "ai": true, "calendar": true, "timer": true}
	// Valores admitidos; la cadena vacía significa "el de fábrica".
	styles  = map[string]bool{"": true, "digital": true, "analog": true, "rings": true, "bars": true}
	cards   = map[string]bool{"": true, "filled": true, "outline": true, "glass": true}
	radii   = map[string]bool{"": true, "round": true, "soft": true, "square": true}
	backs   = map[string]bool{"": true, "black": true, "glow": true, "art": true}
	colorRe = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)
	keyRe   = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,40}$`)
)

func defaultConfig() Config {
	return Config{Accent: "#e5392f", Font: "dots", Pages: []Page{{Widgets: []Widget{
		{Type: "clock", W: 2, H: 1}, {Type: "system", W: 1, H: 1}, {Type: "note", W: 1, H: 1},
		{Type: "music", W: 2, H: 1}, {Type: "buttons", W: 2, H: 1},
	}}}}
}

func allKeys(keys []string) bool {
	for _, k := range keys {
		if !keyRe.MatchString(k) {
			return false
		}
	}
	return true
}

func validURL(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && u.Scheme == "https" && u.Host != "" && !strings.ContainsAny(raw, " \t\n")
}

// normalize convierte listas ausentes en vacías: el panel no admite null.
func (c Config) normalize() {
	for i := range c.Pages {
		if c.Pages[i].Widgets == nil {
			c.Pages[i].Widgets = []Widget{}
		}
	}
}

func (c Config) count() (n int) {
	for _, p := range c.Pages {
		n += 1 + len(p.Widgets)
	}
	return n
}

// validate rechaza cualquier diseño que el panel no sepa dibujar.
func (c Config) validate() error {
	if !colorRe.MatchString(c.Accent) {
		return errors.New("color inválido")
	}
	if c.Font != "dots" && c.Font != "mono" && c.Font != "system" {
		return errors.New("fuente inválida")
	}
	if !cards[c.Card] || !radii[c.Radius] || !backs[c.Back] {
		return errors.New("estilo inválido")
	}
	if len(c.Pages) < 1 || len(c.Pages) > maxPages {
		return errors.New("número de páginas inválido")
	}
	for _, p := range c.Pages {
		if len(p.Widgets) > maxWidgets {
			return errors.New("demasiados widgets")
		}
		for _, w := range p.Widgets {
			switch {
			case !widgetTypes[w.Type]:
				return fmt.Errorf("widget desconocido: %q", w.Type)
			case w.W < 1 || w.W > 4 || w.H < 1 || w.H > 2:
				return errors.New("tamaño inválido")
			case w.URL != "" && !validURL(w.URL):
				return errors.New("la web debe usar https")
			case w.Key != "" && !keyRe.MatchString(w.Key):
				return errors.New("clave de dato inválida")
			case w.Color != "" && !colorRe.MatchString(w.Color):
				return errors.New("color inválido")
			case !styles[w.Style]:
				return errors.New("estilo inválido")
			case len(w.Keys) > 8 || !allKeys(w.Keys):
				return errors.New("lista de agentes inválida")
			}
		}
	}
	return nil
}

// store guarda el diseño en disco y lo sirve desde memoria.
type store struct {
	mu   sync.RWMutex
	path string
	cfg  Config
}

// openStore carga el diseño; si no existe o está dañado usa el de fábrica sin pisar el archivo.
func openStore(path string) (*store, error) {
	s := &store{path: path, cfg: defaultConfig()}
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return s, err
	}
	var c Config
	if err = json.Unmarshal(b, &c); err == nil {
		err = c.validate()
	}
	if err != nil {
		// Se aparta para que un guardado posterior no lo pise.
		bad := path + ".bad-" + time.Now().Format("20060102-150405")
		if renameErr := os.Rename(path, bad); renameErr != nil {
			return s, renameErr
		}
		return s, fmt.Errorf("%w (apartado en %s)", err, bad)
	}
	c.normalize()
	s.cfg = c
	return s, nil
}

func (s *store) get() Config {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.cfg
}

func (s *store) set(raw []byte) error {
	if len(raw) > maxConfig {
		return errors.New("diseño demasiado grande")
	}
	var c Config
	if err := json.Unmarshal(raw, &c); err != nil {
		return err
	}
	if err := c.validate(); err != nil {
		return err
	}
	c.normalize()
	out, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := os.MkdirAll(filepath.Dir(s.path), 0o700); err != nil {
		return err
	}
	// Antes de borrar algo se guarda una copia: basta un toque para perder un widget.
	if c.count() < s.cfg.count() {
		if err := s.backup(); err != nil {
			return err
		}
	}
	if err := os.WriteFile(s.path+".tmp", out, 0o600); err != nil {
		return err
	}
	if err := os.Rename(s.path+".tmp", s.path); err != nil {
		return err
	}
	s.cfg = c
	return nil
}

const keptBackups = 10

func (s *store) backup() error {
	old, err := json.MarshalIndent(s.cfg, "", "  ")
	if err != nil {
		return err
	}
	name := s.path + ".bak-" + time.Now().Format("20060102-150405.000000")
	if err := os.WriteFile(name, old, 0o600); err != nil {
		return err
	}
	all, _ := filepath.Glob(s.path + ".bak-*")
	sort.Strings(all)
	for len(all) > keptBackups {
		_ = os.Remove(all[0])
		all = all[1:]
	}
	return nil
}
