# phonedesk

El teléfono como pantalla de la PC, por cable o por IP. Estado: prototipo del modo cable en iPhone.

## Piezas
- `agent/`: agente en Go que corre en la PC (hoy solo Linux, vía `usbmuxd`).
- `ios/`: app Swift con un `WKWebView`. Escucha en el puerto 7420, solo en loopback (llega el cable).

## Protocolo
Cada mensaje: 4 bytes (longitud, big-endian) + JSON UTF-8.
- PC → teléfono: `{"type":"html","html":"…"}` y `{"type":"data","data":{…}}`
- teléfono → PC: `{"type":"action","name":"…"}`

## Uso
1. GitHub Actions (`ios`) publica `phonedesk-unsigned.ipa` en el release `dev`: `gh release download dev`.
2. Firmarla e instalarla en el iPhone (iloader / IPAForge con un Apple ID).
3. Abrir la app y ejecutar `cd agent && go run .`
