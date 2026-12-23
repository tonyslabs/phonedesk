package dev.tonyslabs.phonedesk;

import android.app.Activity;
import android.content.SharedPreferences;
import android.graphics.Color;
import android.net.Uri;
import android.os.Bundle;
import android.os.Handler;
import android.os.Looper;
import android.text.TextUtils;
import android.view.MotionEvent;
import android.view.View;
import android.view.Window;
import android.view.WindowInsets;
import android.view.WindowInsetsController;
import android.view.WindowManager;
import android.webkit.WebResourceError;
import android.webkit.WebResourceRequest;
import android.webkit.WebResourceResponse;
import android.webkit.WebView;
import android.webkit.WebViewClient;
import android.widget.Toast;

import androidx.webkit.WebViewCompat;
import androidx.webkit.WebViewFeature;

import java.util.Collections;

import org.json.JSONException;
import org.json.JSONObject;

/** Muestra el panel. Por cable lo manda la PC; sin cable se usa el modo IP o la espera. */
public class MainActivity extends Activity implements Link.Listener {
    private static final String ADDRESS = "address";
    private final Handler main = new Handler(Looper.getMainLooper());
    private final Runnable retry = this::retryLoad;
    private Link link;
    private WebView web;
    private final Runnable timeout = this::timedOut;
    private boolean onCable;
    private boolean panelShown;
    private String panel = "";
    private boolean started;

    @Override
    protected void onCreate(Bundle state) {
        super.onCreate(state);
        requestWindowFeature(Window.FEATURE_NO_TITLE);
        getWindow().addFlags(WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON);

        web = new WebView(this);
        web.setBackgroundColor(Color.BLACK);
        web.getSettings().setJavaScriptEnabled(true);
        web.getSettings().setDomStorageEnabled(true);
        web.getSettings().setAllowFileAccess(false);
        web.setOverScrollMode(View.OVER_SCROLL_NEVER);
        // Ignora toques si otra app tiene algo encima.
        web.setFilterTouchesWhenObscured(true);
        web.setWebViewClient(new Client());
        // Tocar con tres dedos abre la pantalla de dirección desde cualquier panel.
        web.setOnTouchListener((view, event) -> {
            if (event.getActionMasked() == MotionEvent.ACTION_POINTER_DOWN && event.getPointerCount() == 3) {
                main.removeCallbacks(retry);
                web.stopLoading();
                showWaiting("");
            }
            return false;
        });
        setContentView(web);

        if (!WebViewFeature.isFeatureSupported(WebViewFeature.WEB_MESSAGE_LISTENER)) {
            Toast.makeText(this, "Actualizá Android System WebView", Toast.LENGTH_LONG).show();
            return;
        }
        // A diferencia de addJavascriptInterface, dice si el mensaje viene del marco principal.
        WebViewCompat.addWebMessageListener(web, "phonedeskNative", Collections.singleton("*"),
                (view, message, origin, isMainFrame, reply) -> {
                    if (isMainFrame && message.getData() != null) fromPage(message.getData());
                });
        link = new Link(this);
    }

    @Override
    protected void onStart() {
        super.onStart();
        if (link == null) return;
        started = true;
        web.onResume();
        link.start();
        showIdle();
    }

    /** En segundo plano no se carga, reintenta ni ejecuta nada. */
    @Override
    protected void onStop() {
        super.onStop();
        if (link == null) return;
        started = false;
        onCable = false;
        link.stop();
        main.removeCallbacks(retry);
        main.removeCallbacks(timeout);
        web.stopLoading();
        web.onPause();
    }

    @Override
    protected void onDestroy() {
        main.removeCallbacksAndMessages(null);
        if (link != null) link.release();
        web.destroy();
        super.onDestroy();
    }

    @Override
    public void onWindowFocusChanged(boolean focused) {
        super.onWindowFocusChanged(focused);
        if (focused) immersive();
    }

    private void immersive() {
        if (android.os.Build.VERSION.SDK_INT >= 30) {
            WindowInsetsController bars = getWindow().getInsetsController();
            if (bars == null) return;
            bars.hide(WindowInsets.Type.systemBars());
            bars.setSystemBarsBehavior(WindowInsetsController.BEHAVIOR_SHOW_TRANSIENT_BARS_BY_SWIPE);
        } else {
            getWindow().getDecorView().setSystemUiVisibility(View.SYSTEM_UI_FLAG_IMMERSIVE_STICKY
                    | View.SYSTEM_UI_FLAG_FULLSCREEN | View.SYSTEM_UI_FLAG_HIDE_NAVIGATION);
        }
    }

    @Override
    public void onMessage(JSONObject message) {
        switch (message.optString("type")) {
            case "html":
                onCable = true;
                main.removeCallbacks(retry);
                panel = message.optString("html");
                showPanel();
                break;
            case "data":
                JSONObject data = message.optJSONObject("data");
                // El JSON se vuelve a serializar: nunca se ejecuta texto tal como llegó.
                if (data != null && panelShown) web.evaluateJavascript("window.phonedesk&&window.phonedesk.data(" + data + ")", null);
                break;
            default:
                break;
        }
    }

    @Override
    public void onDisconnect() {
        onCable = false;
        showIdle();
    }

    private void showPanel() {
        load(panel);
        panelShown = true;
    }

    private void load(String html) {
        panelShown = false;
        main.removeCallbacks(timeout);
        web.loadDataWithBaseURL(null, html, "text/html", "utf-8", null);
    }

    private SharedPreferences preferences() {
        return getPreferences(MODE_PRIVATE);
    }

    private String savedAddress() {
        return preferences().getString(ADDRESS, "");
    }

    /** Sin cable: carga la dirección guardada o, si no hay, la pantalla de espera. */
    private void showIdle() {
        main.removeCallbacks(retry);
        String address = savedAddress();
        if (!address.startsWith("https://")) {
            showWaiting("");
            return;
        }
        web.loadUrl(address);
        // Sin esto, un equipo inalcanzable deja la pantalla negra mucho rato.
        main.removeCallbacks(timeout);
        main.postDelayed(timeout, 8000);
    }

    private void showWaiting(String notice) {
        String field = "font:16px monospace;background:#000;color:#fff;border:1px solid #444;padding:8px 16px";
        load("<meta name=viewport content='width=device-width,initial-scale=1'>"
                + "<body style='margin:0;height:100vh;display:flex;flex-direction:column;align-items:center;"
                + "justify-content:center;gap:14px;background:#000;color:#888;font:18px monospace'>"
                + "<div>phonedesk · esperando el cable</div><div style='font-size:14px'>" + notice + "</div>"
                + "<form style='display:flex;gap:8px;width:90%;justify-content:center' "
                + "onsubmit=\"phonedeskNative.postMessage('ip:'+u.value);return false\">"
                + "<input id=u value=\"" + TextUtils.htmlEncode(savedAddress()) + "\" "
                + "placeholder='https://equipo.ts.net:8444/' autocapitalize=off autocorrect=off "
                + "style='flex:1;border-radius:12px;" + field + "'>"
                + "<button style='border-radius:999px;" + field + "'>conectar por IP</button></form>");
    }

    private void timedOut() {
        web.stopLoading();
        loadFailed();
    }

    /** No se olvida la dirección: se muestra la espera y se reintenta. */
    private void loadFailed() {
        if (onCable || !started) return;
        showWaiting("sin respuesta por IP, reintentando…");
        main.removeCallbacks(retry);
        main.postDelayed(retry, 10000);
    }

    private void retryLoad() {
        // Mientras se escribe la dirección no se recarga la pantalla.
        web.evaluateJavascript("document.activeElement&&document.activeElement.id==='u'", editing -> {
            if (onCable || !started) return;
            if ("true".equals(editing)) main.postDelayed(retry, 10000);
            else showIdle();
        });
    }

    private void fromPage(String text) {
        if (!text.startsWith("ip:")) {
            try {
                link.send(new JSONObject().put("type", "action").put("name", text));
            } catch (JSONException ignored) {
                // Una cadena siempre se puede serializar.
            }
            return;
        }
        // La dirección solo se acepta desde la pantalla local, nunca desde una página remota.
        if (!"about:blank".equals(web.getUrl())) return;
        String address = text.substring(3).trim();
        if (address.isEmpty()) {
            preferences().edit().remove(ADDRESS).apply();
            if (onCable) showPanel();
            else showWaiting("dirección borrada");
            return;
        }
        Uri uri = Uri.parse(address);
        if (!"https".equals(uri.getScheme()) || uri.getHost() == null) {
            showWaiting("la dirección debe empezar con https://");
            return;
        }
        preferences().edit().putString(ADDRESS, address).apply();
        // Con cable se guarda para después; el panel del cable sigue a la vista.
        if (onCable) showPanel();
        else showIdle();
    }

    private final class Client extends WebViewClient {
        @Override
        public void onPageCommitVisible(WebView view, String url) {
            main.removeCallbacks(timeout);
        }

        @Override
        public void onReceivedError(WebView view, WebResourceRequest request, WebResourceError error) {
            if (request.isForMainFrame()) loadFailed();
        }

        @Override
        public void onReceivedHttpError(WebView view, WebResourceRequest request, WebResourceResponse response) {
            if (request.isForMainFrame()) loadFailed();
        }
    }
}
