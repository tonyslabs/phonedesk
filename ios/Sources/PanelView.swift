import SwiftUI
import WebKit

/// Muestra el panel que manda la PC y le devuelve las acciones del usuario.
struct PanelView: UIViewRepresentable {
    let link: Link

    private static let waiting = """
    <meta name="viewport" content="width=device-width,initial-scale=1">
    <body style="margin:0;height:100vh;display:grid;place-items:center;background:#000;color:#888;font:24px ui-monospace">
    phonedesk · esperando el cable</body>
    """

    func makeCoordinator() -> Coordinator { Coordinator(link: link) }

    func makeUIView(context: Context) -> WKWebView {
        let config = WKWebViewConfiguration()
        config.userContentController.add(context.coordinator, name: "phonedesk")
        let web = WKWebView(frame: .zero, configuration: config)
        web.isOpaque = false
        web.backgroundColor = .black
        web.scrollView.isScrollEnabled = false
        web.scrollView.contentInsetAdjustmentBehavior = .never
        web.loadHTMLString(Self.waiting, baseURL: nil)

        link.onMessage = { [weak web] message in
            switch message["type"] as? String {
            case "html":
                web?.loadHTMLString(message["html"] as? String ?? "", baseURL: nil)
            case "data":
                // Los datos van como argumento, nunca concatenados en el código.
                web?.callAsyncJavaScript("window.phonedesk?.data(d)",
                                         arguments: ["d": message["data"] ?? [:]],
                                         in: nil, in: .page, completionHandler: nil)
            default:
                break
            }
        }
        link.start()
        return web
    }

    func updateUIView(_ uiView: WKWebView, context: Context) {}

    final class Coordinator: NSObject, WKScriptMessageHandler {
        private let link: Link
        init(link: Link) { self.link = link }

        func userContentController(_ controller: WKUserContentController, didReceive message: WKScriptMessage) {
            guard let name = message.body as? String else { return }
            link.send(["type": "action", "name": name])
        }
    }
}
