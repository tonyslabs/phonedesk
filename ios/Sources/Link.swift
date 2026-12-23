import Combine
import Foundation
import Network

/// Escucha a la PC por el cable. Mensajes: 4 bytes de longitud (big-endian) + JSON.
final class Link: ObservableObject {
    static let port: NWEndpoint.Port = 7420
    private static let maxFrame = 8 << 20

    var onMessage: (([String: Any]) -> Void)?
    var onDisconnect: (() -> Void)?
    private var listener: NWListener?
    private var connection: NWConnection?

    func start() {
        guard listener == nil else { return }
        let params = NWParameters.tcp
        // usbmux entra por loopback; así nadie en la red puede mandar contenido.
        params.requiredInterfaceType = .loopback
        params.allowLocalEndpointReuse = true
        guard let new = try? NWListener(using: params, on: Self.port) else { return }
        new.newConnectionHandler = { [weak self] in self?.accept($0) }
        new.stateUpdateHandler = { [weak self] state in
            if case .failed = state {
                self?.stop()
                DispatchQueue.main.asyncAfter(deadline: .now() + 2) { self?.start() }
            }
        }
        new.start(queue: .main)
        listener = new
    }

    func stop() {
        let wasConnected = connection != nil
        connection?.cancel()
        listener?.cancel()
        connection = nil
        listener = nil
        // Al anular la conexión antes de ".cancelled", el aviso hay que darlo aquí.
        if wasConnected { onDisconnect?() }
    }

    func send(_ message: [String: Any]) {
        guard let connection, let body = try? JSONSerialization.data(withJSONObject: message) else { return }
        var size = UInt32(body.count).bigEndian
        var frame = Data(bytes: &size, count: 4)
        frame.append(body)
        connection.send(content: frame, completion: .contentProcessed { _ in })
    }

    private func accept(_ new: NWConnection) {
        connection?.cancel()
        connection = new
        new.stateUpdateHandler = { [weak self, weak new] state in
            switch state {
            case .cancelled, .failed:
                // Solo avisa si se cayó la conexión vigente, no una ya reemplazada.
                guard let self, self.connection === new else { return }
                self.connection = nil
                self.onDisconnect?()
            default:
                break
            }
        }
        new.start(queue: .main)
        readHeader(new)
    }

    private func readHeader(_ c: NWConnection) {
        read(c, 4) { [weak self] head in
            let size = head.reduce(0) { $0 << 8 | Int($1) }
            guard size > 0, size <= Self.maxFrame else { return c.cancel() }
            self?.read(c, size) { body in
                if let message = try? JSONSerialization.jsonObject(with: body) as? [String: Any] {
                    self?.onMessage?(message)
                }
                self?.readHeader(c)
            }
        }
    }

    private func read(_ c: NWConnection, _ count: Int, then: @escaping (Data) -> Void) {
        c.receive(minimumIncompleteLength: count, maximumLength: count) { data, _, _, error in
            guard error == nil, let data, data.count == count else { return c.cancel() }
            then(data)
        }
    }
}
