# phonedesk

El teléfono como pantalla de la PC, por cable o por IP. Estado: prototipo del modo cable en iPhone.

## Piezas
- `agent/`: agente en Go que corre en la PC (hoy solo Linux, vía `usbmuxd`).
- `ios/`: app Swift con un `WKWebView`. Escucha en el puerto 7420, solo en loopback (llega el cable).

## Protocolo
Cada mensaje: 4 bytes (longitud, big-endian) + JSON UTF-8.
- PC → teléfono: `{"type":"html","html":"…"}` y `{"type":"data","data":{…}}`
- teléfono → PC: `{"type":"action","name":"…"}`

## Instalar el agente
Requiere `playerctl` y `pamixer`.
```
cd agent && go build -o ~/.local/bin/phonedesk-agent .
cp ../deploy/phonedesk.service ~/.config/systemd/user/ && systemctl --user enable --now phonedesk
```

## Modo IP
El agente sirve el panel en `127.0.0.1:7421`. Se publica en la tailnet con
`tailscale serve --bg --https=8444 http://127.0.0.1:7421` y la URL se escribe en la app
(tres dedos para cambiarla). Cualquier equipo de la tailnet puede ver el panel y controlar la música. Editar el
diseño y usar los botones propios por IP exige que `PHONEDESK_LOGIN` sea tu usuario de
Tailscale (por cable siempre se puede).

## Personalizar
- Editor web en la PC: `phonedesk-agent editor` (lo abre con su clave) o `http://127.0.0.1:7421/editor`
  (sin clave edita el diseño, no los botones).
- Consumo de IA: `examples/usage_source.py`, como servicio `phonedesk-usage`.
- El diseño se edita en el teléfono (mantener pulsado) y vive en `~/.config/phonedesk/config.json`.
- Botones propios, solo desde la PC, en `~/.config/phonedesk/actions.json` (se lee al arrancar):
  `{"term": {"label": "terminal", "argv": ["x-terminal-emulator"]}}`
- Datos propios: cualquier script de la PC puede mandarlos y aparecen como widget «Dato propio»:
  `curl -X POST -H 'X-Phonedesk: 1' -d '{"title":"Backup","value":"ok"}' http://127.0.0.1:7421/push/backup`
  (campos: `title`, `value`, `unit`, `sub`, `level`, `bars: [{label, percent}]`). Ejemplo en `examples/`.

La fuente Doto se distribuye bajo SIL Open Font License 1.1 (ver `agent/OFL-Doto.txt`).

## Aviso de refirma
La firma gratis dura 7 días.
- TUF: `deploy/signing/phonedesk-signing` (a `~/.local/bin`) con su `.service` y `.timer` de usuario.
- Homelab: `deploy/signing/aviso.py` en `~/scripts/phonedesk/`, cron `17 * * * *`. Publica en ntfy (`bakman-jobs`).
- La barra de qisland muestra la pastilla (vive en ese repo: `scripts/lib/phonedesk_sign`).

## Uso
1. GitHub Actions (`ios`) publica `phonedesk-unsigned.ipa` en el release `dev`: `gh release download dev`.
2. Firmarla e instalarla en el iPhone (iloader / IPAForge con un Apple ID).
3. Abrir la app y ejecutar `cd agent && go run .`
