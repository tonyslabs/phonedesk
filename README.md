# phonedesk

**Convertí un teléfono viejo en la segunda pantalla de tu PC**: consumo de tus agentes de IA,
música con carátula, estado del equipo, botones que lanzan lo que quieras y lo que se te ocurra
mandarle. Se conecta **por cable USB** (sin Wi-Fi, sin chip, sin cuentas) o **por IP**, y el
tablero se arma desde el propio teléfono o desde un editor web en la PC.

![Tablero principal: consumo de IA, reloj y música](docs/tablero.jpg)

## Qué trae

- **Consumo de IA** en anillos: Claude, Codex, Antigravity o cualquier agente que mande sus datos.
- **Música** con carátula, progreso que se toca para saltar, controles y volumen.
- **Sistema**: CPU, RAM, temperatura y batería, en barras o anillos.
- **Reloj** (digital o de agujas), **calendario**, **temporizador**, **notas** y **páginas web**.
- **Botones propios** que ejecutan comandos definidos en la PC.
- **Datos propios**: cualquier script puede publicar una ficha con un `POST`.
- Varias páginas, temas, color y forma por ficha.

| Sistema y datos propios | Reproductor a pantalla completa |
|---|---|
| ![Sistema, servidores, volumen, calendario y temporizador](docs/sistema.jpg) | ![Música a pantalla completa](docs/musica.jpg) |

**Se edita en el teléfono**: mantené pulsado, y después agregá, mové, cambiá de tamaño o de estilo.

![Modo edición](docs/edicion.jpg)

## Estado

Es un proyecto joven. Hoy el agente funciona en **Linux** y hay app para **iPhone** (iOS 17 o
superior) y **Android** (8 o superior, probada en emulador). Windows y macOS están pendientes.

## Cómo está armado

- `agent/`: agente en Go. Junta los datos, sirve el panel y ejecuta las acciones.
- `ios/`: app Swift con un `WKWebView`. Escucha en el puerto 7420 solo en loopback: por ahí entra el cable.
- `android/`: app Java con un `WebView`. Escucha en un socket local al que solo llega `adb`.
- El panel es un único HTML, así que cambiarlo **no requiere recompilar la app**.

## Instalación

### 1. Agente
Necesita Go, `playerctl` y `pamixer`; `usbmuxd` para iPhone y `adb` para Android.
```sh
git clone https://github.com/tonyslabs/phonedesk && cd phonedesk/agent
go build -o ~/.local/bin/phonedesk-agent .
cp ../deploy/phonedesk.service ../deploy/phonedesk.socket ~/.config/systemd/user/
systemctl --user daemon-reload
systemctl --user enable --now phonedesk.socket phonedesk.service
```
Usá el `.socket`: retiene el puerto 7421 aunque el agente se reinicie, así otro proceso no puede
ocuparlo y hacerse con la clave del panel.

### 2. App del iPhone
1. Bajá `phonedesk-unsigned.ipa` del [último release](https://github.com/tonyslabs/phonedesk/releases/latest).
2. Firmala e instalala con [iloader](https://github.com/nab138/iloader) u otra herramienta similar.
3. Abrila con el teléfono conectado y [aprobalo](#administración).

Con un Apple ID gratuito la firma **caduca cada 7 días**. En `deploy/signing/` hay un aviso
opcional (usa [ntfy](https://ntfy.sh) desde un segundo equipo; adaptá rutas a tu caso).

### 3. App de Android
Bajá `phonedesk.apk` del [último release](https://github.com/tonyslabs/phonedesk/releases/latest) e
instalalo con la depuración USB activada (`adb install phonedesk.apk`). Para compilarlo necesitás JDK 17 o superior y el SDK de
Android (`ANDROID_HOME`):
```sh
cd android && ./gradlew assembleDebug
adb install app/build/outputs/apk/debug/app-debug.apk
```
Activá la depuración USB en el teléfono, aceptá la clave de la PC, abrí la app y [aprobá el teléfono](#administración).

## Administración

Una ventana de escritorio (o el navegador) para aprobar teléfonos, instalar la app en un Android,
editar el tablero y ver el registro.

```sh
phonedesk-agent admin        # en el navegador
```
Como app de escritorio (Linux; necesita GTK 3 y WebKitGTK 4.1):
```sh
cd desktop && go build -tags desktop,production,webkit2_41 -o ~/.local/bin/phonedesk .
cp ../deploy/phonedesk.desktop ~/.local/share/applications/
```
La ventana también compila para Windows, pero el agente todavía no.

**Cada teléfono nuevo hay que aprobarlo** antes de que reciba nada por cable.

## Personalizar

- **Editor web:** `phonedesk-agent editor`. Vista previa en vivo, arrastrar y soltar, temas y botones.
  Abrir `http://127.0.0.1:7421/editor` sin la clave edita el diseño, pero no los botones.
- **Diseño:** `~/.config/phonedesk/config.json`.
- **Botones:** `~/.config/phonedesk/actions.json`
  ```json
  {"term": {"label": "terminal", "argv": ["x-terminal-emulator"]}}
  ```
- **Datos propios:** aparecen como ficha «Dato propio».
  ```sh
  curl -X POST -H 'X-Phonedesk: 1' -d '{"title":"Backup","value":"ok"}' http://127.0.0.1:7421/push/backup
  ```
  Campos: `title`, `value`, `unit`, `sub`, `level`, `note` y `bars: [{label, percent, reset}]`.
  Una ficha con `bars` se puede mostrar como anillo en «Consumo de IA».
- **Consumo de IA:** `examples/usage_source.py`. Codex se lee de sus sesiones locales; Claude y
  Antigravity salen de [PhoneBox](https://github.com/ersinkoc/phonebox), así que hace falta
  tenerlo o reemplazar esas funciones.

## Modo IP

El agente solo escucha en `127.0.0.1:7421`. Para usarlo sin cable hay que publicarlo, por ejemplo
en tu red de Tailscale:
```sh
tailscale serve --bg --https=8444 http://127.0.0.1:7421
```
La dirección se escribe en la app (tocar con tres dedos para cambiarla).

## Seguridad

- El teléfono solo envía **identificadores** de acciones; los comandos se definen en la PC.
- Ver o cambiar comandos exige estar en la PC y tener la clave del editor (archivo `0600`).
- Por IP, cualquiera que alcance la dirección ve el panel (sin notas, direcciones, datos propios ni
  carátulas) y controla la música. Editar y usar botones propios exige que `PHONEDESK_LOGIN` sea
  tu usuario de Tailscale.
- Por cable, cada conexión usa una clave que las páginas web embebidas no pueden leer.
- En Android otras apps del teléfono no pueden conectarse: solo `adb`.
- Un teléfono sin aprobar no recibe datos ni puede accionar nada.
- **Límite:** la aprobación es por número de serie. Frena a quien enchufa otro teléfono, no a quien
  falsifica el serial del tuyo. Ninguno puede definir comandos.

## Protocolo del cable

Cada mensaje: 4 bytes (longitud, big-endian) + JSON UTF-8.
- PC → teléfono: `{"type":"html","html":"…"}` y `{"type":"data","data":{…}}`
- teléfono → PC: `{"type":"action","name":"<clave>|<acción>"}`

## Licencia y créditos

Código bajo licencia [MIT](LICENSE).

La fuente [Doto](https://github.com/oliverlalan/Doto) se distribuye bajo SIL Open Font License 1.1
(ver `agent/OFL-Doto.txt`).
