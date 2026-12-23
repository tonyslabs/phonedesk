package main

import (
	"encoding/json"
	"errors"
	"io/fs"
	"net"
	"os"
	"sort"
	"sync"
	"time"
)

const maxPhones = 50

type phone struct {
	Kind     string `json:"kind"`
	Name     string `json:"name"`
	Approved bool   `json:"approved"`
}

type phoneStatus struct {
	ID string `json:"id"`
	phone
	Present   bool `json:"present"`
	Connected bool `json:"connected"`
}

// registry recuerda qué teléfonos se vieron y cuáles aprobó el dueño. Por cable,
// uno sin aprobar no recibe datos. Es un filtro por número de serie: frena a quien
// enchufa otro teléfono, no a quien falsifica el serial del tuyo.
type registry struct {
	mu     sync.Mutex
	path   string
	known  map[string]*phone
	seen   map[string]time.Time
	active map[string]net.Conn
}

func openRegistry(path string) (*registry, error) {
	r := &registry{path: path, known: map[string]*phone{}, seen: map[string]time.Time{}, active: map[string]net.Conn{}}
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return r, nil
	}
	if err == nil {
		err = json.Unmarshal(b, &r.known)
	}
	if err != nil || r.known == nil {
		r.known = map[string]*phone{}
	}
	for id, p := range r.known {
		if p == nil {
			delete(r.known, id)
		}
	}
	return r, err
}

// allow anota que el teléfono está enchufado y dice si se puede hablar con él.
func (r *registry) allow(id, kind, name string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	p := r.known[id]
	if p == nil {
		if len(r.known) >= maxPhones {
			return false
		}
		p = &phone{Kind: kind, Name: name}
		r.known[id] = p
		r.saveLocked()
	}
	// Un serial aprobado como iPhone no vale para un Android, ni al revés.
	if p.Kind != kind {
		return false
	}
	r.seen[id] = time.Now()
	return p.Approved
}

// connected registra la conexión; devuelve false si la aprobación se retiró mientras tanto.
func (r *registry) connected(id string, conn net.Conn) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if p := r.known[id]; p == nil || !p.Approved {
		return false
	}
	r.active[id] = conn
	return true
}

func (r *registry) disconnected(id string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.active, id)
}

// approve cambia el permiso; al retirarlo se corta la conexión en el acto.
func (r *registry) approve(id string, ok bool) error {
	return r.change(id, ok, false)
}

func (r *registry) forget(id string) error {
	return r.change(id, false, true)
}

func (r *registry) change(id string, approved, forget bool) error {
	r.mu.Lock()
	p := r.known[id]
	if p == nil {
		r.mu.Unlock()
		return errors.New("teléfono desconocido")
	}
	p.Approved = approved
	if forget {
		delete(r.known, id)
	}
	conn := r.active[id]
	err := r.saveLocked()
	r.mu.Unlock()
	// Fuera del cerrojo: cerrar un túnel de adb puede tardar segundos.
	if conn != nil && !approved {
		conn.Close()
	}
	return err
}

func (r *registry) list() []phoneStatus {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := []phoneStatus{}
	for id, p := range r.known {
		_, connected := r.active[id]
		out = append(out, phoneStatus{ID: id, phone: *p, Connected: connected, Present: connected || time.Since(r.seen[id]) < 10*time.Second})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

func (r *registry) saveLocked() error {
	b, err := json.MarshalIndent(r.known, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(r.path+".tmp", b, 0o600); err != nil {
		return err
	}
	return os.Rename(r.path+".tmp", r.path)
}
