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
	token   string
	phones  *registry
}

type state struct {
	snapshot
	Config  Config   `json:"config"`
	Buttons []button `json:"buttons"`
	Art     string   `json:"art,omitempty"` // solo cuando cambia la carátula
}

func (a *app) state() state {
	return state{snapshot: a.data.get(), Config: a.config.get(), Buttons: a.actions.buttons()}
}

// withArt adjunta la carátula si el receptor todavía no la tiene.
func withArt(s state, sent *string) state {
	if s.Music != nil && s.Music.ArtID != "" && s.Music.ArtID != *sent {
		if s.Art = artByID(s.Music.ArtID); s.Art != "" {
			*sent = s.Music.ArtID
		}
	}
	return s
}

// stateFor oculta notas, direcciones y datos propios a quien no es de confianza.
func (a *app) stateFor(trusted bool) state {
	s := a.state()
	if trusted {
		return s
	}
	s.Data = nil
	if s.Music != nil {
		m := *s.Music
		m.ArtID = "" // la carátula puede ser un archivo local
		s.Music = &m
	}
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
