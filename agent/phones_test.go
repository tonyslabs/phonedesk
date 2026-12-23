package main

import (
	"net"
	"path/filepath"
	"testing"
)

func TestUnapprovedPhoneIsRefused(t *testing.T) {
	path := filepath.Join(t.TempDir(), "phones.json")
	r, err := openRegistry(path)
	if err != nil {
		t.Fatal(err)
	}
	a, b := net.Pipe()
	defer b.Close()
	if r.allow("x", "Android", "uno") || r.connected("x", a) {
		t.Fatal("un teléfono nuevo no debe entrar")
	}
	if err := r.approve("x", true); err != nil {
		t.Fatal(err)
	}
	if !r.allow("x", "Android", "uno") || !r.connected("x", a) {
		t.Fatal("aprobado debe entrar")
	}
	saved, err := openRegistry(path)
	if err != nil || !saved.allow("x", "Android", "uno") {
		t.Fatal("la aprobación debe persistir", err)
	}
	if saved.allow("x", "iPhone", "otro") {
		t.Fatal("el permiso no cruza de plataforma")
	}
	if err := r.approve("x", false); err != nil {
		t.Fatal(err)
	}
	if _, err := a.Write([]byte("x")); err == nil {
		t.Fatal("quitar el acceso debe cortar la conexión")
	}
	if r.approve("nadie", true) == nil {
		t.Fatal("no se aprueba lo que no se vio")
	}
}

func TestMuxDevicesSkipsNetwork(t *testing.T) {
	entry := func(id, kind, serial string) string {
		return "<dict><key>DeviceID</key><integer>" + id + "</integer><key>Properties</key><dict>" +
			"<key>ConnectionType</key><string>" + kind + "</string><key>DeviceID</key><integer>" + id + "</integer>" +
			"<key>SerialNumber</key><string>" + serial + "</string></dict></dict>"
	}
	got := muxDevices(entry("3", "Network", "red") + entry("4", "USB", "cable"))
	if len(got) != 1 || got[0] != (muxDevice{"4", "cable"}) {
		t.Errorf("got %v", got)
	}
}

func TestChecksum(t *testing.T) {
	sums := "aa  phonedesk.apk\nbb  otro.ipa\n"
	if checksum(sums, "phonedesk.apk") != "aa" || checksum(sums, "falta") != "" {
		t.Error("suma incorrecta")
	}
}
