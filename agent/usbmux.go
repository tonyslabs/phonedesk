package main

import (
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"regexp"
	"strconv"
	"time"
)

const muxSocket = "/var/run/usbmuxd"

var (
	deviceIDRe = regexp.MustCompile(`<key>DeviceID</key>\s*<integer>(\d+)</integer>`)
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

// dialUSB abre un túnel por cable hasta un puerto del primer iPhone conectado.
func dialUSB(port uint16) (net.Conn, error) {
	list, err := net.Dial("unix", muxSocket)
	if err != nil {
		return nil, err
	}
	defer list.Close()
	list.SetDeadline(time.Now().Add(5 * time.Second))
	reply, err := muxRequest(list, `<key>MessageType</key><string>ListDevices</string>`)
	if err != nil {
		return nil, err
	}
	id := deviceIDRe.FindStringSubmatch(reply)
	if id == nil {
		return nil, fmt.Errorf("no hay ningún iPhone conectado")
	}

	c, err := net.Dial("unix", muxSocket)
	if err != nil {
		return nil, err
	}
	c.SetDeadline(time.Now().Add(5 * time.Second))
	reply, err = muxRequest(c, `<key>MessageType</key><string>Connect</string>`+
		`<key>DeviceID</key><integer>`+id[1]+`</integer>`+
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
