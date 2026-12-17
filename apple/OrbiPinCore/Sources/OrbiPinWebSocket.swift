import Foundation

/// Long-lived WebSocket connection to `GET /api/v1/ws?token=<device token>`.
/// Reconnects with capped exponential backoff until `stop()` is called.
public final class OrbiPinWebSocket: @unchecked Sendable {
    public enum ConnectionState: Equatable, Sendable {
        case idle
        case connecting
        case connected
        case waiting
    }

    public var onMessage: ((ServerMessage) -> Void)?
    public var onStateChange: ((ConnectionState) -> Void)?

    private var session: URLSession?
    private var task: URLSessionWebSocketTask?
    private var loop: Task<Void, Never>?
    private var stopped = true

    public init() {}

    public func connect(url: URL) {
        stop(notify: false)
        stopped = false
        loop = Task { [weak self] in
            await self?.run(url: url)
        }
    }

    public func stop(notify: Bool = true) {
        stopped = true
        loop?.cancel()
        loop = nil
        task?.cancel(with: .goingAway, reason: nil)
        task = nil
        session?.invalidateAndCancel()
        session = nil
        if notify {
            onStateChange?(.idle)
        }
    }

    private func run(url: URL) async {
        var attempt = 0
        while !Task.isCancelled && !stopped {
            emit(.connecting)
            let configuration = URLSessionConfiguration.default
            configuration.timeoutIntervalForRequest = 30
            configuration.waitsForConnectivity = false
            let currentSession = URLSession(configuration: configuration)
            session = currentSession
            let socketTask = currentSession.webSocketTask(with: url)
            task = socketTask
            socketTask.resume()

            var receivedAny = false
            do {
                while !Task.isCancelled && !stopped {
                    let message = try await socketTask.receive()
                    if !receivedAny {
                        receivedAny = true
                        attempt = 0
                        emit(.connected)
                    }
                    handle(message)
                }
            } catch {
                // Connection dropped or was cancelled; fall through to reconnect.
            }

            task = nil
            currentSession.invalidateAndCancel()
            session = nil

            if Task.isCancelled || stopped {
                break
            }
            emit(.waiting)
            attempt += 1
            let delay = min(30.0, pow(2.0, Double(min(attempt, 4))))
            try? await Task.sleep(nanoseconds: UInt64(delay * 1_000_000_000))
        }
        if !stopped {
            emit(.idle)
        }
    }

    private func handle(_ message: URLSessionWebSocketTask.Message) {
        let data: Data
        switch message {
        case .string(let text):
            data = Data(text.utf8)
        case .data(let payload):
            data = payload
        @unknown default:
            return
        }
        guard let decoded = try? JSONDecoder().decode(ServerMessage.self, from: data) else { return }
        deliverOnMain { $0.onMessage?(decoded) }
    }

    private func emit(_ state: ConnectionState) {
        deliverOnMain { $0.onStateChange?(state) }
    }

    private func deliverOnMain(_ body: @escaping (OrbiPinWebSocket) -> Void) {
        if Thread.isMainThread {
            body(self)
        } else {
            DispatchQueue.main.async { [weak self] in
                guard let self else { return }
                body(self)
            }
        }
    }
}
