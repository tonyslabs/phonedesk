package main

import (
	"log"
	"strings"
)

// app reúne lo que comparten el modo cable y el modo IP.
type app struct {
	data    *collector
	config  *store
	actions *runner
	page    string
	login   string
}

type state struct {
	snapshot
	Config  Config   `json:"config"`
	Buttons []button `json:"buttons"`
}

func (a *app) state() state {
	return state{snapshot: a.data.get(), Config: a.config.get(), Buttons: a.actions.buttons()}
}

// stateFor oculta notas, direcciones y datos propios a quien no es de confianza.
func (a *app) stateFor(trusted bool) state {
	s := a.state()
	if trusted {
		return s
	}
	s.Data = nil
	pages := make([]Page, len(s.Config.Pages))
	for i, p := range s.Config.Pages {
		pages[i].Widgets = append([]Widget{}, p.Widgets...)
		for j := range pages[i].Widgets {
			pages[i].Widgets[j].Text, pages[i].Widgets[j].URL = "", ""
		}
	}
	s.Config.Pages = pages
	return s
}

// handle atiende un mensaje del panel: un diseño nuevo o una acción.
func (a *app) handle(msg string) {
	if raw, ok := strings.CutPrefix(msg, "cfg:"); ok {
		if err := a.config.set([]byte(raw)); err != nil {
			log.Printf("diseño rechazado: %v", err)
		}
		return
	}
	a.actions.run(msg)
}
