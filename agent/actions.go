package main

import (
	"context"
	"log"
	"os/exec"
	"time"
)

// actions es la lista cerrada de lo que el teléfono puede pedir. El teléfono
// solo manda el nombre; nunca argumentos ni comandos.
var actions = map[string][]string{
	"prev":     {"playerctl", "previous"},
	"play":     {"playerctl", "play-pause"},
	"next":     {"playerctl", "next"},
	"vol-down": {"pamixer", "-d", "5"},
	"vol-up":   {"pamixer", "-i", "5"},
	"mute":     {"pamixer", "-t"},
}

// runAction ejecuta una acción conocida e informa si existía.
func runAction(name string) bool {
	argv, ok := actions[name]
	if !ok {
		log.Printf("acción desconocida: %q", name)
		return false
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := exec.CommandContext(ctx, argv[0], argv[1:]...).Run(); err != nil {
		log.Printf("acción %s: %v", name, err)
	}
	return true
}
