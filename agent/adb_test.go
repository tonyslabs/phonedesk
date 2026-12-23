package main

import (
	"bytes"
	"slices"
	"testing"
)

func TestCabledSkipsNetworkDevices(t *testing.T) {
	list := "List of devices attached\n" +
		"emulator-5554  device product:sdk\n" +
		"R3CN          device usb:3-1 product:o1s\n" +
		"192.168.1.25:5555  device product:tcl\n" +
		"ZY22          unauthorized usb:3-2\n"
	if got := cabled(list); !slices.Equal(got, []string{"emulator-5554", "R3CN"}) {
		t.Errorf("got %v", got)
	}
}

func TestGreetingNeedsKey(t *testing.T) {
	for name, want := range map[string]bool{"clave": true, "otra": false, "": false} {
		var b bytes.Buffer
		if err := writeFrame(&b, message{Type: "hello", Name: name}); err != nil {
			t.Fatal(err)
		}
		if greeted(&b, "clave") != want {
			t.Errorf("%q", name)
		}
	}
}
