import Foundation

/// One connection loop at a time. Every callback is delivered on the same actor
/// as DeviceSession, and the generation check also applies after each suspension.
@MainActor
public final class OrbiPinWebSocket {
    public enum ConnectionState: Equatable, Sendable {
        case idle, connecting, connected, waiting
    }

    public var onMessage: ((ServerMessage) -> Void)?
    public var onStateChange: ((ConnectionState) -> Void)?

    private var task: URLSessionWebSocketTask?
    private var loop: Task<Void, Never>?

    public init() {}

    public func connect(request: URLRequest) {
        stop(notify: false)
        loop = Task { [weak self] in
            var attempt = 0
            while !Task.isCancelled && self != nil {
                self?.onStateChange?(.connecting)
                let session = URLSession(configuration: .ephemeral, delegate: DeviceEndpointPolicy.shared, delegateQueue: nil)
                let connection = session.webSocketTask(with: request)
                self?.task = connection
                connection.resume()
                var received = false
                do {
                    while !Task.isCancelled {
                        let frame = try await connection.receive()
                        guard !Task.isCancelled, self?.task === connection else { break }
                        if !received {
                            received = true
                            attempt = 0
                            self?.onStateChange?(.connected)
                        }
                        self?.handle(frame)
                    }
                } catch {
                    // Reconnect below unless this session was explicitly replaced.
                }
                session.invalidateAndCancel()
                guard !Task.isCancelled, self?.task === connection else { break }
                self?.task = nil
                self?.onStateChange?(.waiting)
                attempt += 1
                try? await Task.sleep(for: .seconds(1 << min(attempt, 4)))
            }
        }
    }

    public func stop(notify: Bool = true) {
        loop?.cancel()
        loop = nil
        task?.cancel(with: .goingAway, reason: nil)
        task = nil
        if notify { onStateChange?(.idle) }
    }

    deinit {
        loop?.cancel()
        task?.cancel(with: .goingAway, reason: nil)
    }

    private func handle(_ message: URLSessionWebSocketTask.Message) {
        let data: Data
        switch message {
        case .string(let text): data = Data(text.utf8)
        case .data(let payload): data = payload
        @unknown default: return
        }
        if let decoded = try? JSONDecoder().decode(ServerMessage.self, from: data) {
            onMessage?(decoded)
        }
    }
}
