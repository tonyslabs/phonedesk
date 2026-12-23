package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// action es un comando que el teléfono puede pedir por su identificador.
type action struct {
	Label string   `json:"label"`
	Argv  []string `json:"argv"`
}

type button struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}

// Controles de música: siempre disponibles, fuera de la lista de botones del usuario.
var builtin = map[string]action{
	"prev":     {Argv: []string{"playerctl", "previous"}},
	"play":     {Argv: []string{"playerctl", "play-pause"}},
	"next":     {Argv: []string{"playerctl", "next"}},
	"vol-down": {Argv: []string{"pamixer", "-d", "5"}},
	"vol-up":   {Argv: []string{"pamixer", "-i", "5"}},
	"mute":     {Argv: []string{"pamixer", "-t"}},
}

// runner tiene la lista cerrada de acciones. Las del usuario se definen solo
// en un archivo de la PC; el teléfono nunca manda comandos ni argumentos.
type runner struct {
	mu   sync.RWMutex
	path string
	user map[string]action
}

func openRunner(path string) (*runner, error) {
	r := &runner{path: path, user: map[string]action{}}
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return r, nil
	}
	if err != nil {
		return r, err
	}
	var user map[string]action
	if err := json.Unmarshal(b, &user); err != nil {
		// Se aparta para que un guardado desde el editor no lo pise.
		if renameErr := os.Rename(path, path+".bad-"+time.Now().Format("20060102-150405")); renameErr != nil {
			return r, renameErr
		}
		return r, err
	}
	for id, a := range user {
		if validAction(id, a) {
			r.user[id] = a
		} else {
			log.Printf("actions.json: botón %q inválido, se ignora", id)
		}
	}
	return r, nil
}

func validAction(id string, a action) bool {
	_, taken := builtin[id]
	return !taken && keyRe.MatchString(id) && len(a.Argv) > 0 && a.Argv[0] != "" && len(a.Label) <= 40
}

func (r *runner) lookup(id string) (action, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	a, ok := r.user[id]
	return a, ok
}

// list devuelve las acciones completas, comandos incluidos: solo para el editor de la PC.
func (r *runner) list() map[string]action {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return maps.Clone(r.user)
}

// save reemplaza las acciones del usuario y las escribe en disco.
func (r *runner) save(raw []byte) error {
	var user map[string]action
	if err := json.Unmarshal(raw, &user); err != nil {
		return err
	}
	if len(user) > 32 {
		return errors.New("demasiados botones")
	}
	for id, a := range user {
		if !validAction(id, a) {
			return fmt.Errorf("botón inválido: %q", id)
		}
	}
	out, err := json.MarshalIndent(user, "", "  ")
	if err != nil {
		return err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := os.MkdirAll(filepath.Dir(r.path), 0o700); err != nil {
		return err
	}
	if old, err := os.ReadFile(r.path); err == nil {
		if err := os.WriteFile(r.path+".bak", old, 0o600); err != nil {
			return err
		}
	}
	if err := os.WriteFile(r.path+".tmp", out, 0o600); err != nil {
		return err
	}
	if err := os.Rename(r.path+".tmp", r.path); err != nil {
		return err
	}
	r.user = user
	return nil
}

func (r *runner) buttons() []button {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := []button{}
	for id, a := range r.user {
		out = append(out, button{ID: id, Label: a.Label})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// run ejecuta una acción conocida e informa si existía.
func (r *runner) run(id string) bool {
	a, ok := builtin[id]
	if !ok {
		a, ok = slider(id)
	}
	if !ok {
		a, ok = r.lookup(id)
	}
	if !ok {
		log.Printf("acción desconocida: %q", id)
		return false
	}
	// No se espera ni se mata: un botón puede abrir una aplicación que sigue viva.
	cmd := exec.Command(a.Argv[0], a.Argv[1:]...)
	if err := cmd.Start(); err != nil {
		log.Printf("acción %s: %v", id, err)
		return true
	}
	go func() {
		if err := cmd.Wait(); err != nil {
			log.Printf("acción %s: %v", id, err)
		}
	}()
	return true
}

// isBuiltin distingue los controles de música de las acciones del usuario.
func isBuiltin(id string) bool {
	if _, ok := builtin[id]; ok {
		return true
	}
	_, ok := slider(id)
	return ok
}

// slider atiende "vol:N" y "seek:N" con N entero entre 0 y 100; nada más pasa al comando.
func slider(id string) (action, bool) {
	name, value, found := strings.Cut(id, ":")
	n, err := strconv.Atoi(value)
	if !found || err != nil || n < 0 || n > 100 {
		return action{}, false
	}
	switch name {
	case "vol":
		return action{Argv: []string{"pamixer", "--set-volume", strconv.Itoa(n)}}, true
	case "seek":
		t := nowPlaying()
		if t == nil || t.Length <= 0 {
			return action{}, false
		}
		return action{Argv: []string{"playerctl", "position", strconv.Itoa(int(t.Length * float64(n) / 100))}}, true
	}
	return action{}, false
}
