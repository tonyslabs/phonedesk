package main

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
)

// maxFrame limita lo que se acepta del teléfono para no reservar memoria sin control.
const maxFrame = 8 << 20

type message struct {
	Type string `json:"type"`
	HTML string `json:"html,omitempty"`
	Data any    `json:"data,omitempty"`
	Name string `json:"name,omitempty"`
}

func writeFrame(w io.Writer, m message) error {
	body, err := json.Marshal(m)
	if err != nil {
		return err
	}
	if len(body) > maxFrame {
		return fmt.Errorf("mensaje de %d bytes supera el máximo", len(body))
	}
	_, err = w.Write(append(binary.BigEndian.AppendUint32(nil, uint32(len(body))), body...))
	return err
}

func readFrame(r io.Reader) (message, error) {
	var m message
	var size uint32
	if err := binary.Read(r, binary.BigEndian, &size); err != nil {
		return m, err
	}
	if size > maxFrame {
		return m, fmt.Errorf("mensaje de %d bytes supera el máximo", size)
	}
	body := make([]byte, size)
	if _, err := io.ReadFull(r, body); err != nil {
		return m, err
	}
	return m, json.Unmarshal(body, &m)
}
