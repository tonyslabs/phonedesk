import SwiftUI
import UIKit
import WebKit

/// Muestra el panel. Por cable lo manda la PC; sin cable se usa el modo IP o la espera.
struct PanelView: UIViewRepresentable {
    let link: Link

    func makeCoordinator() -> Coordinator { Coordinator(link: link) }

    func makeUIView(context: Context) -> WKWebView {
        let coordinator = context.coordinator
        let config = WKWebViewConfiguration()
        config.userContentController.add(coordinator, name: "phonedesk")
        let web = WKWebView(frame: .zero, configuration: config)
        web.isOpaque = false
        web.backgroundColor = .black
        web.scrollView.isScrollEnabled = false
        web.scrollView.contentInsetAdjustmentBehavior = .never
        web.navigationDelegate = coordinator
        coordinator.web = web

        // Tocar con tres dedos abre la pantalla de dirección desde cualquier panel.
        let tap = UITapGestureRecognizer(target: coordinator, action: #selector(Coordinator.editAddress))
        tap.numberOfTouchesRequired = 3
        web.addGestureRecognizer(tap)

        link.onMessage = { [weak coordinator] message in coordinator?.receive(message) }
        link.onDisconnect = { [weak coordinator] in coordinator?.cableLost() }
        coordinator.showIdle()
        link.start()
        return web
    }

    func updateUIView(_ uiView: WKWebView, context: Context) {}

    final class Coordinator: NSObject, WKScriptMessageHandler, WKNavigationDelegate {
        private static let addressKey = "address"
        private let link: Link
        private var retry: DispatchWorkItem?
        private var onCable = false
        private var panelShown = false
        private var panel = ""
        weak var web: WKWebView?

        init(link: Link) { self.link = link }

        private var savedAddress: String { UserDefaults.standard.string(forKey: Self.addressKey) ?? "" }

        func receive(_ message: [String: Any]) {
            switch message["type"] as? String {
            case "html":
                onCable = true
                retry?.cancel()
                panel = message["html"] as? String ?? ""
                showPanel()
            case "data":
                guard panelShown else { return }
                // Los datos van como argumento, nunca concatenados en el código.
                web?.callAsyncJavaScript("window.phonedesk?.data(d)",
                                         arguments: ["d": message["data"] ?? [:]],
                                         in: nil, in: .page, completionHandler: nil)
            default:
                break
            }
        }

        private func showPanel() {
            web?.loadHTMLString(panel, baseURL: nil)
            panelShown = true
        }

        func cableLost() {
            onCable = false
            showIdle()
        }

        /// Sin cable: carga la dirección guardada o, si no hay, la pantalla de espera.
        func showIdle() {
            retry?.cancel()
            guard let url = URL(string: savedAddress), url.scheme == "https" else {
                return showWaiting(notice: "")
            }
            panelShown = false
            web?.load(URLRequest(url: url, timeoutInterval: 8))
        }

        @objc func editAddress() {
            retry?.cancel()
            web?.stopLoading()
            showWaiting(notice: "")
        }

        private func showWaiting(notice: String) {
            panelShown = false
            let value = savedAddress
                .replacingOccurrences(of: "&", with: "&amp;")
                .replacingOccurrences(of: "\"", with: "&quot;")
                .replacingOccurrences(of: "<", with: "&lt;")
            let field = "font:16px ui-monospace;background:#000;color:#fff;border:1px solid #444;padding:8px 16px"
            web?.loadHTMLString("""
            <meta name="viewport" content="width=device-width,initial-scale=1">
            <body style="margin:0;height:100vh;display:flex;flex-direction:column;align-items:center;justify-content:center;gap:14px;background:#000;color:#888;font:18px ui-monospace">
            <div>phonedesk · esperando el cable</div>
            <div style="font-size:14px">\(notice)</div>
            <form style="display:flex;gap:8px;width:90%;justify-content:center"
              onsubmit="webkit.messageHandlers.phonedesk.postMessage('ip:'+u.value);return false">
              <input id="u" value="\(value)" placeholder="https://equipo.ts.net:8444/" autocapitalize="off" autocorrect="off"
                style="flex:1;border-radius:12px;\(field)">
              <button style="border-radius:999px;\(field)">conectar por IP</button>
            </form>
            </body>
            """, baseURL: nil)
        }

        /// No se olvida la dirección: se muestra la espera y se reintenta.
        private func loadFailed() {
            guard !onCable else { return }
            showWaiting(notice: "sin respuesta por IP, reintentando…")
            let work = DispatchWorkItem { [weak self] in self?.retryLoad() }
            retry = work
            DispatchQueue.main.asyncAfter(deadline: .now() + 10, execute: work)
        }

        private func retryLoad() {
            web?.evaluateJavaScript("document.activeElement?.id === 'u'") { [weak self] editing, _ in
                guard let self, !self.onCable else { return }
                // Mientras se escribe la dirección no se recarga la pantalla.
                if editing as? Bool == true { return self.loadFailed() }
                self.showIdle()
            }
        }

        func userContentController(_ controller: WKUserContentController, didReceive message: WKScriptMessage) {
            guard message.frameInfo.isMainFrame, let name = message.body as? String else { return }
            guard name.hasPrefix("ip:") else {
                link.send(["type": "action", "name": name])
                return
            }
            // La dirección solo se acepta desde la pantalla local, nunca desde una página remota.
            guard message.frameInfo.isMainFrame, message.webView?.url?.absoluteString == "about:blank" else { return }
            let text = String(name.dropFirst(3)).trimmingCharacters(in: .whitespacesAndNewlines)
            if text.isEmpty {
                UserDefaults.standard.removeObject(forKey: Self.addressKey)
                return onCable ? showPanel() : showWaiting(notice: "dirección borrada")
            }
            guard let url = URL(string: text), url.scheme == "https", url.host != nil else {
                return showWaiting(notice: "la dirección debe empezar con https://")
            }
            UserDefaults.standard.set(text, forKey: Self.addressKey)
            // Con cable se guarda para después; el panel del cable sigue a la vista.
            onCable ? showPanel() : showIdle()
        }

        /// Un 502 u otro error HTTP cuenta como fallo, no como panel cargado.
        func webView(_ webView: WKWebView, decidePolicyFor navigationResponse: WKNavigationResponse,
                     decisionHandler: @escaping (WKNavigationResponsePolicy) -> Void) {
            if navigationResponse.isForMainFrame,
               let response = navigationResponse.response as? HTTPURLResponse,
               !(200..<300).contains(response.statusCode) {
                return decisionHandler(.cancel)
            }
            decisionHandler(.allow)
        }

        func webView(_ webView: WKWebView, didFailProvisionalNavigation navigation: WKNavigation!, withError error: Error) {
            // Una carga reemplazada por otra no es un fallo.
            guard (error as NSError).code != NSURLErrorCancelled else { return }
            loadFailed()
        }
    }
}
