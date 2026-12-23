package main

import "time"

// watch anota lo que está enchufado. Va aparte de las conexiones porque, con un
// teléfono conectado, su bucle no vuelve a mirar y los demás no aparecerían.
func (r *registry) watch() {
	for {
		if list, err := adb("devices", "-l"); err == nil {
			for _, serial := range cabled(list) {
				r.allow(serial, "Android", modelOf(list, serial))
			}
		}
		if devices, err := muxList(); err == nil {
			for _, d := range devices {
				seeIPhone(r, d.serial)
			}
		}
		time.Sleep(2 * time.Second)
	}
}
