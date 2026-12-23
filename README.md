# phonedesk

**Convertí un teléfono viejo en la segunda pantalla de tu PC**: consumo de tus agentes de IA,
música con carátula, estado del equipo, botones que lanzan lo que quieras y lo que se te ocurra
mandarle. Va **por cable USB** (sin Wi-Fi, sin chip, sin cuentas) o **por IP**, y el tablero se arma
desde el propio teléfono o desde la PC.

![Tablero principal en el iPhone: consumo de IA, reloj y música](docs/tablero.jpg)

**[Descargar la última versión](https://github.com/tonyslabs/phonedesk/releases/latest)** ·
[Instalación](#instalación) · [Administración](#administración) · [Personalizar](#personalizar) ·
[Seguridad](#seguridad) · [Problemas comunes](#problemas-comunes)

## Qué trae

- **Consumo de IA** en anillos: Claude, Codex, Antigravity o cualquier agente que mande sus datos.
- **Música** con carátula, progreso que se toca para saltar y controles.
- **Volumen** y silencio, en la ficha de botones.
- **Sistema**: CPU, RAM, temperatura y batería, en barras o anillos.
- **Reloj** (digital o de agujas), **calendario**, **temporizador**, **notas** y **páginas web**.
- **Botones propios** que ejecutan comandos definidos en la PC.
- **Datos propios**: cualquier script puede publicar una ficha con un `POST`.
- Varias páginas, temas, color y forma por ficha.

| Sistema y datos propios | Reproductor a pantalla completa |
|---|---|
| ![Sistema, servidores, volumen, calendario y temporizador](docs/sistema.jpg) | ![Música a pantalla completa](docs/musica.jpg) |

| Se edita en el teléfono: mantené pulsado | Android, con el tema de cristal |
|---|---|
| ![Modo edición](docs/edicion.jpg) | ![El tablero en Android](docs/android.jpg) |

## Cómo funciona

```
  PC (Linux)                                         Teléfono
┌──────────────────────────────┐    cable USB     ┌──────────────────┐
│ agente (Go)                  │◄────────────────►│ app iOS / Android│
│  · junta los datos           │  usbmuxd / adb   │  · muestra el    │
│  · sirve el panel (HTML)     │                  │    panel         │
│  · ejecuta las acciones      │◄─ ─ ─ ─ ─ ─ ─ ─ ►│  · devuelve      │
│  · panel de administración   │   IP (opcional)  │    toques        │
└──────────────────────────────┘                  └──────────────────┘
```

La app del teléfono es un visor: **el panel lo manda la PC**, así que cambiar el diseño o sumar
fichas no requiere reinstalar nada.

## Estado

Proyecto joven. El agente funciona en **Linux**. Hay app para **iPhone** (iOS 17 o superior) y
**Android** (8 o superior, probada solo en emulador). El agente para Windows y macOS está pendiente.

## Instalación

Son tres pasos: el agente en la PC, la app en el teléfono y aprobar el teléfono.

### 1. Agente (PC)

Necesita Go 1.27 o superior, `playerctl` y `pamixer`; además `usbmuxd` para iPhone o `adb` para
Android.

```sh
git clone https://github.com/tonyslabs/phonedesk && cd phonedesk/agent
go build -o ~/.local/bin/phonedesk-agent .
mkdir -p ~/.config/systemd/user
cp ../deploy/phonedesk.service ../deploy/phonedesk.socket ~/.config/systemd/user/
systemctl --user daemon-reload
systemctl --user enable --now phonedesk.socket phonedesk.service
```

El `.socket` retiene el puerto 7421 aunque el agente se reinicie, así otro proceso no puede ocuparlo
y hacerse con la clave del panel.

### 2a. App de iPhone

1. Bajá `phonedesk-unsigned.ipa` del [último release](https://github.com/tonyslabs/phonedesk/releases/latest).
2. Firmala e instalala con [iloader](https://github.com/nab138/iloader) u otra herramienta similar.
3. Abrila con el teléfono conectado por cable.

Con un Apple ID gratuito la firma **caduca cada 7 días** y hay que repetir el paso 2. En
`deploy/signing/` hay un aviso opcional (usa [ntfy](https://ntfy.sh) desde un segundo equipo; adaptá
las rutas a tu caso).

### 2b. App de Android

1. Activá la **depuración USB** en el teléfono, conectalo y aceptá la clave de la PC.
2. Instalá la app desde el panel de administración (botón **Instalar app**, después de aprobarlo), o
   a mano:
   ```sh
   adb install phonedesk.apk   # del último release
   ```
3. Abrí la app.

Para compilarla vos, desde la raíz del repo (JDK 17 o superior y el SDK de Android en `ANDROID_HOME`):

```sh
cd android && ./gradlew assembleDebug
adb install app/build/outputs/apk/debug/app-debug.apk
```

### 3. Aprobar el teléfono

Un teléfono nuevo **no recibe nada** hasta que lo aprobás:

```sh
phonedesk-agent admin
```

## Administración

El agente trae un panel para aprobar teléfonos, instalar la app en un Android, editar el tablero,
ver el registro y, con el aviso de `deploy/signing/` instalado (usa `pymobiledevice3`), cuántos días
le quedan a la firma de iPhone.

![Teléfonos conectados y ajustes](docs/admin-telefonos.jpg)

![Editor del tablero con vista previa en vivo](docs/admin-tablero.jpg)

Se abre en el navegador con `phonedesk-agent admin`, o como **app de escritorio** (necesita GTK 3 y
WebKitGTK 4.1). Desde la raíz del repo:

```sh
cd desktop && go build -tags desktop,production,webkit2_41 -o ~/.local/bin/phonedesk .
mkdir -p ~/.local/share/applications
cp ../deploy/phonedesk.desktop ~/.local/share/applications/
```

La ventana también compila para Windows, pero todavía no sirve allí porque falta el agente.

## Personalizar

- **Tablero:** desde el panel (vista previa en vivo, arrastrar y soltar, temas) o manteniendo
  pulsada la pantalla del teléfono. Se guarda en `~/.config/phonedesk/config.json`.
- **Botones:** desde el panel o en `~/.config/phonedesk/actions.json`. El comando es una lista y se
  ejecuta sin shell:
  ```json
  {"term": {"label": "terminal", "argv": ["x-terminal-emulator"]}}
  ```
  Si editás esos dos archivos a mano, reiniciá el agente: `systemctl --user restart phonedesk`.
- **Datos propios:** aparecen como ficha «Dato propio».
  ```sh
  curl -X POST -H 'X-Phonedesk: 1' -d '{"title":"Backup","value":"ok"}' http://127.0.0.1:7421/push/backup
  ```
  Campos: `title`, `value`, `unit`, `sub`, `level`, `note` y `bars: [{label, percent, reset}]`.
  Una ficha con `bars` se puede mostrar como anillo en «Consumo de IA».
- **Consumo de IA:** `examples/usage_source.py`. Codex se lee de sus sesiones locales; Claude y
  Antigravity salen de [PhoneBox](https://github.com/ersinkoc/phonebox), así que hace falta tenerlo o
  reemplazar esas funciones. Desde la raíz del repo:
  ```sh
  install -m755 examples/usage_source.py ~/.local/bin/phonedesk-usage
  cp deploy/phonedesk-usage.service ~/.config/systemd/user/
  systemctl --user enable --now phonedesk-usage
  ```

## Modo IP

El agente solo escucha en `127.0.0.1:7421`. Para usarlo sin cable hay que publicarlo, por ejemplo en
tu red de [Tailscale](https://tailscale.com):

```sh
tailscale serve --bg --https=8444 http://127.0.0.1:7421
```

Escribí esa dirección en la pantalla de espera de la app (tocá con tres dedos para cambiarla). Para
ver todo (consumo de IA, datos propios, notas, webs y carátulas), editar y usar tus botones por IP,
definí `PHONEDESK_LOGIN` con tu usuario de Tailscale en el
servicio:

```sh
systemctl --user edit phonedesk   # [Service] Environment=PHONEDESK_LOGIN=vos@ejemplo.com
systemctl --user restart phonedesk
```

## Seguridad

- El teléfono solo envía **identificadores** de acciones; los comandos se definen en la PC.
- Ver o cambiar comandos exige estar en la PC y tener la clave del panel (archivo `0600`).
- Por cable, un teléfono sin aprobar no recibe datos ni puede accionar nada.
- Por cable, cada conexión usa una clave que las páginas web embebidas no pueden leer.
- En Android otras apps del teléfono no pueden conectarse: solo `adb`.
- Por IP, cualquiera que alcance la dirección ve el panel (sin notas, direcciones, datos propios ni
  carátulas) y controla la música y el volumen.

**Límites conocidos**

- La aprobación es por número de serie: frena a quien enchufa otro teléfono, no a quien falsifica el
  serial del tuyo. Ninguno puede definir comandos.
- Al instalar el APK desde el panel se verifica que la descarga esté íntegra, no quién la publicó.

## Problemas comunes

| Qué pasa | Qué revisar |
|---|---|
| La app dice «esperando el cable» | Que el teléfono esté aprobado (`phonedesk-agent admin`) y el agente activo: `systemctl --user status phonedesk` |
| iPhone: no conecta | Que `usbmuxd` esté instalado y el teléfono haya confiado en la PC |
| iPhone: «No se pudo verificar la app» | La firma caducó, o el iPhone no tiene acceso a internet para validarla |
| Android: no aparece | Depuración USB activada y clave aceptada: `adb devices` debe decir `device` |
| Android: «otra versión firmada distinto» | Desinstalá la app del teléfono y volvé a instalarla |
| La música no aparece | El reproductor tiene que exponer MPRIS: `playerctl metadata` |

Registro del agente: pestaña **Registro** del panel, o `journalctl --user -u phonedesk -f`.

## Desarrollo

| Carpeta | Qué es |
|---|---|
| `agent/` | Agente en Go, panel del teléfono (`panel.html`), editor y administración |
| `ios/` | App Swift con `WKWebView`; escucha en el puerto 7420, solo loopback |
| `android/` | App Java con `WebView`; escucha en un socket local |
| `desktop/` | Ventana de escritorio (Wails) |
| `deploy/` | Servicios de systemd, acceso del menú y aviso de firma |

```sh
cd agent && go test ./...
cd desktop && go test -tags desktop,production,webkit2_41 ./...
```

**Protocolo del cable:** cada mensaje son 4 bytes (longitud, big-endian) + JSON UTF-8.

- PC → teléfono: `{"type":"html","html":"…"}` y `{"type":"data","data":{…}}`
- teléfono → PC: `{"type":"action","name":"<clave>|<acción>"}`, y en Android
  `{"type":"hello","name":"<clave>"}` al conectar

## Licencia y créditos

Código bajo licencia [MIT](LICENSE). La fuente [Doto](https://github.com/oliverlalan/Doto) se
distribuye bajo SIL Open Font License 1.1 (ver `agent/OFL-Doto.txt`).
