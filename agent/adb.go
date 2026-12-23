package main

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"fmt"
	"io"
	"net"
	"os/exec"
	"strings"
	"time"
)

func adb(args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "adb", args...).Output()
	return strings.TrimSpace(string(out)), err
}

// cabled devuelve los equipos conectados por USB y los emuladores de `adb devices -l`.
// Los que están por red (teles, teléfonos por Wi-Fi) no cuentan como cable.
func cabled(list string) []string {
	out := []string{}
	for _, line := range strings.Split(list, "\n") {
		f := strings.Fields(line)
		if len(f) > 1 && f[1] == "device" && (strings.HasPrefix(f[0], "emulator-") || (len(f) > 2 && strings.HasPrefix(f[2], "usb:"))) {
			out = append(out, f[0])
		}
	}
	return out
}

const (
	androidSocket = "localabstract:phonedesk"
	androidPkg    = "dev.tonyslabs.phonedesk"
)

// dialADB abre un túnel por cable hasta la app en el primer Android que la tenga abierta.
func dialADB(phones *registry) (net.Conn, string, error) {
	list, err := adb("devices", "-l")
	if err != nil {
		return nil, "", fmt.Errorf("adb no disponible: %w", err)
	}
	pending := false
	for _, serial := range cabled(list) {
		if !phones.allow(serial, "Android", modelOf(list, serial)) {
			pending = true
			continue
		}
		// Con la app cerrada no se hace nada: ni se la despierta ni se abre el túnel.
		if _, err := adb("-s", serial, "shell", "pidof", androidPkg); err != nil {
			continue
		}
		// Otra app del teléfono podría ocupar el nombre del socket. La clave solo
		// la puede entregar adb, así que solo la app real sabe devolverla.
		key := rand.Text()
		if _, err := adb("-s", serial, "shell", "am", "broadcast", "-n", androidPkg+"/.KeyReceiver", "--es", "key", key); err != nil {
			continue
		}
		local, err := adb("-s", serial, "forward", "tcp:0", androidSocket)
		if err != nil {
			continue
		}
		conn, err := net.Dial("tcp", "127.0.0.1:"+local)
		if err != nil {
			adb("-s", serial, "forward", "--remove", "tcp:"+local)
			continue
		}
		// El túnel se abre aunque la app esté cerrada: solo el saludo lo confirma.
		conn.SetReadDeadline(time.Now().Add(3 * time.Second))
		if greeted(conn, key) {
			conn.SetReadDeadline(time.Time{})
			return &forwarded{Conn: conn, serial: serial, local: local}, serial, nil
		}
		conn.Close()
		adb("-s", serial, "forward", "--remove", "tcp:"+local)
	}
	if pending {
		return nil, "", fmt.Errorf("hay un Android sin aprobar (phonedesk-agent admin)")
	}
	return nil, "", fmt.Errorf("ningún Android con la app abierta")
}

// modelOf saca el modelo que `adb devices -l` anota junto al serial.
func modelOf(list, serial string) string {
	for _, line := range strings.Split(list, "\n") {
		f := strings.Fields(line)
		if len(f) == 0 || f[0] != serial {
			continue
		}
		for _, field := range f {
			if model, ok := strings.CutPrefix(field, "model:"); ok {
				return strings.ReplaceAll(model, "_", " ")
			}
		}
	}
	return "Android"
}

func greeted(r io.Reader, key string) bool {
	m, err := readFrame(r)
	return err == nil && m.Type == "hello" && subtle.ConstantTimeCompare([]byte(m.Name), []byte(key)) == 1
}

// forwarded quita el túnel de adb al cerrar la conexión.
type forwarded struct {
	net.Conn
	serial, local string
}

func (f *forwarded) Close() error {
	err := f.Conn.Close()
	adb("-s", f.serial, "forward", "--remove", "tcp:"+f.local)
	return err
}
