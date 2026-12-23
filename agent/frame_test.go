package main

import (
	"bytes"
	"encoding/binary"
	"testing"
)

func TestFrameRoundTrip(t *testing.T) {
	var buf bytes.Buffer
	if err := writeFrame(&buf, message{Type: "action", Name: "ping"}); err != nil {
		t.Fatal(err)
	}
	got, err := readFrame(&buf)
	if err != nil || got.Type != "action" || got.Name != "ping" {
		t.Fatalf("got %+v, err %v", got, err)
	}
}

func TestReadFrameRejectsHugeSize(t *testing.T) {
	buf := bytes.NewReader(binary.BigEndian.AppendUint32(nil, maxFrame+1))
	if _, err := readFrame(buf); err == nil {
		t.Fatal("se esperaba error")
	}
}

func TestMuxPortIsByteSwapped(t *testing.T) {
	if got := muxPort(7420); got != 64540 {
		t.Fatalf("got %d", got)
	}
}
