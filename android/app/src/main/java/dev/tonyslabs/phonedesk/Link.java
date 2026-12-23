package dev.tonyslabs.phonedesk;

import android.net.LocalServerSocket;
import android.net.LocalSocket;
import android.os.Handler;
import android.os.Looper;
import android.system.ErrnoException;
import android.system.Os;
import android.system.OsConstants;

import java.io.DataInputStream;
import java.io.DataOutputStream;
import java.io.IOException;
import java.nio.charset.StandardCharsets;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;

import org.json.JSONException;
import org.json.JSONObject;

/** Escucha a la PC por el cable. Mensajes: 4 bytes de longitud (big-endian) + JSON. */
final class Link {
    private static final String NAME = "phonedesk";
    private static final int SHELL_UID = 2000;
    static volatile String key = "";
    private static final int MAX_FRAME = 8 << 20;

    interface Listener {
        void onMessage(JSONObject message);
        void onDisconnect();
    }

    private final Listener listener;
    private final Handler main = new Handler(Looper.getMainLooper());
    private final ExecutorService writer = Executors.newSingleThreadExecutor();
    private volatile LocalServerSocket server;
    private volatile LocalSocket current;

    Link(Listener listener) {
        this.listener = listener;
    }

    synchronized void start() {
        if (server != null) return;
        try {
            // Socket local, no un puerto: se puede comprobar quién se conecta.
            server = new LocalServerSocket(NAME);
        } catch (IOException e) {
            main.postDelayed(this::start, 2000);
            return;
        }
        LocalServerSocket accepting = server;
        new Thread(() -> accept(accepting)).start();
    }

    /** La actividad se destruye: ya no se volverá a usar. */
    void release() {
        stop();
        writer.shutdown();
    }

    synchronized void stop() {
        main.removeCallbacksAndMessages(null);
        close(current);
        current = null;
        if (server == null) return;
        LocalServerSocket closing = server;
        server = null;
        try {
            // En Android cerrar no despierta a accept(); apagar el descriptor sí.
            Os.shutdown(closing.getFileDescriptor(), OsConstants.SHUT_RDWR);
            closing.close();
        } catch (ErrnoException | IOException ignored) {
            // Cerrando: no hay nada que recuperar.
        }
    }

    void send(JSONObject message) {
        LocalSocket socket = current;
        if (socket == null) return;
        byte[] body = message.toString().getBytes(StandardCharsets.UTF_8);
        writer.execute(() -> {
            try {
                DataOutputStream out = new DataOutputStream(socket.getOutputStream());
                out.writeInt(body.length);
                out.write(body);
                out.flush();
            } catch (IOException e) {
                close(socket);
            }
        });
    }

    private void accept(LocalServerSocket accepting) {
        while (server == accepting) {
            LocalSocket socket = null;
            try {
                socket = accepting.accept();
                if (adopt(accepting, socket)) {
                    LocalSocket adopted = socket;
                    new Thread(() -> read(adopted)).start();
                }
            } catch (IOException | JSONException e) {
                // Al apagar el servidor accept() falla y el bucle termina.
                close(socket);
                // Si falla seguido, que no queme la CPU.
                android.os.SystemClock.sleep(500);
            }
        }
    }

    private synchronized boolean adopt(LocalServerSocket accepting, LocalSocket socket)
            throws IOException, JSONException {
        int uid = socket.getPeerCredentials().getUid();
        // Solo adb (shell o root): ninguna otra app del teléfono. Tampoco si ya se detuvo.
        if ((uid != SHELL_UID && uid != 0) || server != accepting) {
            close(socket);
            return false;
        }
        close(current);
        current = socket;
        // El saludo confirma a la PC que la app está abierta y que es la real.
        send(new JSONObject().put("type", "hello").put("name", key));
        return true;
    }

    private void read(LocalSocket socket) {
        try {
            DataInputStream in = new DataInputStream(socket.getInputStream());
            while (true) {
                int size = in.readInt();
                if (size <= 0 || size > MAX_FRAME) break;
                byte[] body = new byte[size];
                in.readFully(body);
                JSONObject message = new JSONObject(new String(body, StandardCharsets.UTF_8));
                main.post(() -> {
                    if (current == socket) listener.onMessage(message);
                });
            }
        } catch (IOException | JSONException e) {
            // Cable desconectado o mensaje ilegible: se cierra abajo.
        }
        close(socket);
        main.post(() -> {
            // Solo avisa si se cayó la conexión vigente, no una ya reemplazada.
            if (current == socket) {
                current = null;
                listener.onDisconnect();
            }
        });
    }

    private static void close(LocalSocket socket) {
        if (socket == null) return;
        try {
            socket.shutdownInput();
            socket.shutdownOutput();
        } catch (IOException ignored) {
            // Ya estaba apagado.
        }
        try {
            socket.close();
        } catch (IOException ignored) {
            // Ya estaba cerrado.
        }
    }
}
