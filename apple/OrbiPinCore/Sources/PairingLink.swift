import Foundation

/// Pairing and first-run setup have distinct URL hosts and code formats.
/// Never let a URL silently choose a different server via userinfo or a query.
public struct PairingLink: Equatable, Sendable {
    public let server: URL
    public let code: String
    public var isSetup: Bool { code.hasPrefix(Self.setupPrefix) }
    private static let setupPrefix = "op_setup_"

    public init?(_ value: String) {
        guard let components = URLComponents(string: value.trimmingCharacters(in: .whitespacesAndNewlines)),
              components.scheme?.lowercased() == "orbipin",
              let host = components.host?.lowercased(), ["pair", "setup"].contains(host),
              components.path.isEmpty, components.user == nil, components.password == nil,
              components.fragment == nil, components.port == nil,
              let items = components.queryItems, items.count == 2,
              let address = items.first(where: { $0.name == "server" })?.value,
              let target = URLComponents(string: address), target.scheme != nil,
              target.user == nil, target.password == nil, target.query == nil, target.fragment == nil,
              let url = OrbiPinClient.normalizeBaseURL(address),
              let rawCode = items.first(where: { $0.name == "code" })?.value,
              Self.validCode(rawCode), (host == "setup") == rawCode.hasPrefix(Self.setupPrefix)
        else { return nil }
        server = url
        code = rawCode
    }

    public static func validCode(_ value: String) -> Bool {
        if value.count == 6 { return value.allSatisfy { $0.isASCII && $0.isNumber } }
        guard value.hasPrefix(setupPrefix), value.count > setupPrefix.count, value.count <= 512 else { return false }
        return value.dropFirst(setupPrefix.count).allSatisfy {
            $0.isASCII && ($0.isLetter || $0.isNumber || $0 == "_" || $0 == "-")
        }
    }

    /// Only ordinary device invitations can be created by a paired device.
    public static func invitation(server: URL, code: String) -> URL? {
        guard code.count == 6, validCode(code),
              let target = OrbiPinClient.normalizeBaseURL(server.absoluteString),
              let address = target.absoluteString.addingPercentEncoding(withAllowedCharacters: .alphanumerics)
        else { return nil }
        return URL(string: "orbipin://pair?server=\(address)&code=\(code)")
    }
}
