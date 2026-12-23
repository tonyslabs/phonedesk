package main

import (
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const muxSocket = "/var/run/usbmuxd"

var (
	deviceIDRe = regexp.MustCompile(`<key>DeviceID</key>\s*<integer>(\d+)</integer>`)
	serialRe   = regexp.MustCompile(`<key>SerialNumber</key>\s*<string>([^<]+)</string>`)
	resultRe   = regexp.MustCompile(`<key>Number</key>\s*<integer>(\d+)</integer>`)
)

// muxPort invierte los bytes: usbmuxd espera el puerto en orden de red.
func muxPort(p uint16) uint16 { return p<<8 | p>>8 }

// muxRequest envía una petición plist a usbmuxd y devuelve el plist de respuesta.
func muxRequest(c net.Conn, fields string) (string, error) {
	body := `<?xml version="1.0" encoding="UTF-8"?><plist version="1.0"><dict>` +
		`<key>ClientVersionString</key><string>phonedesk</string>` +
		`<key>ProgName</key><string>phonedesk</string>` + fields + `</dict></plist>`
	// Cabecera: longitud total, versión 1, tipo 8 (plist), etiqueta.
	var head []byte
	for _, v := range []uint32{uint32(16 + len(body)), 1, 8, 1} {
		head = binary.LittleEndian.AppendUint32(head, v)
	}
	if _, err := c.Write(append(head, body...)); err != nil {
		return "", err
	}
	if _, err := io.ReadFull(c, head); err != nil {
		return "", err
	}
	size := binary.LittleEndian.Uint32(head)
	if size < 16 || size > 1<<20 {
		return "", fmt.Errorf("respuesta de usbmuxd con tamaño inválido: %d", size)
	}
	reply := make([]byte, size-16)
	_, err := io.ReadFull(c, reply)
	return string(reply), err
}

type muxDevice struct{ id, serial string }

// muxDevices saca los iPhone conectados por cable de la respuesta a ListDevices.
func muxDevices(reply string) []muxDevice {
	out := []muxDevice{}
	// Cada equipo trae un bloque Properties con sus datos.
	for _, block := range strings.Split(reply, "<key>Properties</key>")[1:] {
		block, _, _ = strings.Cut(block, "</dict>")
		id, serial := deviceIDRe.FindStringSubmatch(block), serialRe.FindStringSubmatch(block)
		if id == nil || serial == nil || strings.Contains(block, "<string>Network</string>") {
			continue
		}
		out = append(out, muxDevice{id[1], serial[1]})
	}
	return out
}

// muxList pide a usbmuxd los iPhone que están por cable.
func muxList() ([]muxDevice, error) {
	c, err := net.Dial("unix", muxSocket)
	if err != nil {
		return nil, err
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(5 * time.Second))
	reply, err := muxRequest(c, `<key>MessageType</key><string>ListDevices</string>`)
	if err != nil {
		return nil, err
	}
	return muxDevices(reply), nil
}

func seeIPhone(phones *registry, serial string) bool {
	return phones.allow(serial, "iPhone", "iPhone …"+serial[max(0, len(serial)-4):])
}

// dialUSB abre un túnel por cable hasta la app en un iPhone aprobado.
func dialUSB(port uint16, phones *registry) (net.Conn, string, error) {
	devices, err := muxList()
	if err != nil {
		return nil, "", err
	}
	err = fmt.Errorf("no hay ningún iPhone conectado")
	for _, d := range devices {
		if !seeIPhone(phones, d.serial) {
			err = fmt.Errorf("hay un iPhone sin aprobar (phonedesk-agent admin)")
			continue
		}
		var conn net.Conn
		if conn, err = muxConnect(d.id, port); err == nil {
			return conn, d.serial, nil
		}
	}
	return nil, "", err
}

func muxConnect(deviceID string, port uint16) (net.Conn, error) {
	c, err := net.Dial("unix", muxSocket)
	if err != nil {
		return nil, err
	}
	c.SetDeadline(time.Now().Add(5 * time.Second))
	reply, err := muxRequest(c, `<key>MessageType</key><string>Connect</string>`+
		`<key>DeviceID</key><integer>`+deviceID+`</integer>`+
		`<key>PortNumber</key><integer>`+strconv.Itoa(int(muxPort(port)))+`</integer>`)
	if err == nil {
		if r := resultRe.FindStringSubmatch(reply); r == nil || r[1] != "0" {
			err = fmt.Errorf("el iPhone no acepta la conexión (¿está abierta la app?)")
		}
	}
	if err != nil {
		c.Close()
		return nil, err
	}
	c.SetDeadline(time.Time{})
	return c, nil
}
