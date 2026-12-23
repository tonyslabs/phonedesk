package main

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

// phonebox es el proxy local de PhoneBox, de donde salen cuotas y flota.
// Si no responde, esas tarjetas simplemente no se muestran.
const phonebox = "http://127.0.0.1:8770/agent/api/"

type limit struct {
	Label    string  `json:"label"`
	Percent  float64 `json:"percent"`
	ResetsAt int64   `json:"resetsAt"`
}

type provider struct {
	Name   string  `json:"name"`
	Limits []limit `json:"limits"`
}

type node struct {
	Title string `json:"title"`
	Value string `json:"value"`
	Sub   string `json:"sub"`
	Level string `json:"level"`
}

type system struct {
	Host    string `json:"host"`
	CPU     int    `json:"cpu"`
	RAM     int    `json:"ram"`
	Temp    int    `json:"temp"`
	Battery int    `json:"battery"`
}

type track struct {
	Status string `json:"status"`
	Title  string `json:"title"`
	Artist string `json:"artist"`
}

type snapshot struct {
	System system     `json:"system"`
	Music  *track     `json:"music"`
	AI     []provider `json:"ai"`
	Fleet  []node     `json:"fleet"`
}

// collector junta los datos en segundo plano para que leerlos nunca bloquee.
type collector struct {
	mu   sync.RWMutex
	snap snapshot
}

func (c *collector) get() snapshot {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.snap
}

func (c *collector) update(f func(*snapshot)) {
	c.mu.Lock()
	defer c.mu.Unlock()
	f(&c.snap)
}

func (c *collector) run(ctx context.Context) {
	go every(ctx, 30*time.Second, func() {
		ai, fleet := fetchQuotas(), fetchFleet()
		c.update(func(s *snapshot) { s.AI, s.Fleet = ai, fleet })
	})
	var prevBusy, prevTotal uint64
	every(ctx, time.Second, func() {
		busy, total := cpuTimes(readFile("/proc/stat"))
		sys := system{RAM: ramPercent(readFile("/proc/meminfo")), Temp: cpuTemp(), Battery: battery()}
		sys.Host, _ = os.Hostname()
		if total > prevTotal && prevTotal > 0 {
			sys.CPU = int(100 * (busy - prevBusy) / (total - prevTotal))
		}
		prevBusy, prevTotal = busy, total
		music := nowPlaying()
		c.update(func(s *snapshot) { s.System, s.Music = sys, music })
	})
}

func every(ctx context.Context, d time.Duration, f func()) {
	tick := time.NewTicker(d)
	defer tick.Stop()
	for {
		f()
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

func readFile(path string) string {
	b, _ := os.ReadFile(path)
	return string(b)
}

// cpuTimes devuelve el tiempo ocupado y total de la primera línea de /proc/stat.
func cpuTimes(stat string) (busy, total uint64) {
	line, _, _ := strings.Cut(stat, "\n")
	f := strings.Fields(line)
	if len(f) < 6 || f[0] != "cpu" {
		return 0, 0
	}
	var idle uint64
	// Solo hasta "steal": "guest" ya va incluido en "user".
	for i, v := range f[1:min(len(f), 9)] {
		n, _ := strconv.ParseUint(v, 10, 64)
		total += n
		if i == 3 || i == 4 {
			idle += n
		}
	}
	return total - idle, total
}

func ramPercent(meminfo string) int {
	kb := map[string]int{}
	for _, line := range strings.Split(meminfo, "\n") {
		if f := strings.Fields(line); len(f) > 1 {
			kb[f[0]], _ = strconv.Atoi(f[1])
		}
	}
	if kb["MemTotal:"] == 0 {
		return 0
	}
	return 100 * (kb["MemTotal:"] - kb["MemAvailable:"]) / kb["MemTotal:"]
}

func cpuTemp() int {
	dirs, _ := filepath.Glob("/sys/class/hwmon/hwmon*")
	for _, d := range dirs {
		switch strings.TrimSpace(readFile(d + "/name")) {
		case "k10temp", "coretemp", "zenpower":
			n, _ := strconv.Atoi(strings.TrimSpace(readFile(d + "/temp1_input")))
			return n / 1000
		}
	}
	return 0
}

// battery devuelve -1 si el equipo no tiene batería.
func battery() int {
	files, _ := filepath.Glob("/sys/class/power_supply/BAT*/capacity")
	if len(files) == 0 {
		return -1
	}
	n, err := strconv.Atoi(strings.TrimSpace(readFile(files[0])))
	if err != nil {
		return -1
	}
	return n
}

func nowPlaying() *track {
	ctx, cancel := context.WithTimeout(context.Background(), 800*time.Millisecond)
	defer cancel()
	out, err := exec.CommandContext(ctx, "playerctl", "metadata", "--format", "{{status}}\t{{title}}\t{{artist}}").Output()
	if err != nil {
		return nil
	}
	f := strings.SplitN(strings.TrimRight(string(out), "\n"), "\t", 3)
	if len(f) != 3 || f[1] == "" {
		return nil
	}
	return &track{Status: f[0], Title: f[1], Artist: f[2]}
}

var client = &http.Client{Timeout: 8 * time.Second}

func getJSON(path string, v any) error {
	req, err := http.NewRequest(http.MethodGet, phonebox+path, nil)
	if err != nil {
		return err
	}
	req.Header.Set("X-PhoneBox-Panel", "1")
	res, err := client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	return json.NewDecoder(res.Body).Decode(v)
}

func fetchQuotas() []provider {
	var r struct {
		Providers []provider `json:"providers"`
	}
	if getJSON("quotas", &r) != nil {
		return nil
	}
	out := []provider{}
	for _, p := range r.Providers {
		if len(p.Limits) > 0 {
			out = append(out, p)
		}
	}
	return out
}

func fetchFleet() []node {
	var r struct {
		Items map[string]struct {
			Data json.RawMessage `json:"data"`
		} `json:"items"`
	}
	if getJSON("push", &r) != nil {
		return nil
	}
	out := []node{}
	for _, key := range []string{"fleet-home", "fleet-vps"} {
		// Otras claves de push usan "value" numérico: cada nodo se decodifica aparte.
		var n node
		if it, ok := r.Items[key]; ok && json.Unmarshal(it.Data, &n) == nil {
			out = append(out, n)
		}
	}
	return out
}
