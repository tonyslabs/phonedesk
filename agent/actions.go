package main

import (
	"encoding/json"
	"errors"
	"io/fs"
	"log"
	"os"
	"os/exec"
	"sort"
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
type runner struct{ user map[string]action }

func openRunner(path string) (*runner, error) {
	r := &runner{user: map[string]action{}}
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return r, nil
	}
	if err != nil {
		return r, err
	}
	var user map[string]action
	if err := json.Unmarshal(b, &user); err != nil {
		return r, err
	}
	for id, a := range user {
		if _, taken := builtin[id]; !taken && keyRe.MatchString(id) && len(a.Argv) > 0 {
			r.user[id] = a
		}
	}
	return r, nil
}

func (r *runner) buttons() []button {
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
		a, ok = r.user[id]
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
	_, ok := builtin[id]
	return ok
}
