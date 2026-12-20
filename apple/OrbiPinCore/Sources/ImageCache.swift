import CoreGraphics
import CryptoKit
import Foundation
import ImageIO
import UniformTypeIdentifiers

#if canImport(UIKit)
import UIKit
public typealias PlatformImage = UIImage
#elseif canImport(AppKit)
import AppKit
public typealias PlatformImage = NSImage
#endif

/// Persistent cache for remote `image` nodes. Widget timelines prefetch URLs into the
/// shared App Group container and render from this cache; WidgetKit and Live Activities
/// cannot load remote images asynchronously.
public final class ImageCache: @unchecked Sendable {
    public static let shared: ImageCache = ImageCache(device: { currentDeviceID() })

    private static func currentDeviceID() -> String? { SharedStore.shared.deviceId }

    public let directory: URL
    private let lock = NSLock()
    private let device: @Sendable () -> String?
    private let session: URLSession

    init(directory: URL? = nil, device: @escaping @Sendable () -> String?) {
        self.device = device
        let configuration = URLSessionConfiguration.ephemeral
        configuration.httpCookieStorage = nil
        configuration.urlCache = nil
        configuration.urlCredentialStorage = nil
        session = URLSession(configuration: configuration)
        if let directory {
            self.directory = directory
        } else {
            let base = FileManager.default.containerURL(forSecurityApplicationGroupIdentifier: SharedStore.appGroupIdentifier)
                ?? FileManager.default.urls(for: .cachesDirectory, in: .userDomainMask).first
                ?? URL(fileURLWithPath: NSTemporaryDirectory(), isDirectory: true)
            self.directory = base.appendingPathComponent("OrbiPinImages", isDirectory: true)
        }
        try? FileManager.default.createDirectory(at: self.directory, withIntermediateDirectories: true)
    }

    func fileURL(for urlString: String, deviceID: String) -> URL {
        // Two accounts can use the same URL for different content.
        let digest = SHA256.hash(data: Data((deviceID + "\0" + urlString).utf8))
            .map { String(format: "%02x", $0) }
            .joined()
        return directory.appendingPathComponent(digest).appendingPathExtension("img")
    }

    func clear() {
        lock.withLock {
            let files = try? FileManager.default.contentsOfDirectory(at: directory, includingPropertiesForKeys: nil)
            for file in files ?? [] where file.pathExtension == "img" {
                try? FileManager.default.removeItem(at: file)
            }
        }
    }

    public func cachedImage(for urlString: String) -> PlatformImage? {
        guard let id = device(),
              let data = try? Data(contentsOf: fileURL(for: urlString, deviceID: id)),
              device() == id else { return nil }
        return PlatformImage(data: data)
    }

    public func load(_ urlString: String, timeout: TimeInterval = 5) async -> PlatformImage? {
        guard let id = device(),
              let url = URL(string: urlString), url.scheme?.lowercased() == "https",
              url.host != nil, url.user == nil, url.password == nil else { return nil }
        if let image = cachedImage(for: urlString) { return image }
        var request = URLRequest(url: url, timeoutInterval: timeout)
        request.setValue("image/*", forHTTPHeaderField: "Accept")
        do {
            let (bytes, response) = try await session.bytes(for: request, delegate: DeviceEndpointPolicy.shared)
            defer { bytes.task.cancel() }
            let limit = 4 * 1024 * 1024
            guard let http = response as? HTTPURLResponse, (200..<300).contains(http.statusCode),
                  response.expectedContentLength <= limit else { return nil }
            var data = Data()
            for try await byte in bytes {
                guard data.count < limit else { return nil }
                data.append(byte)
            }
            guard !Task.isCancelled, let image = Self.downscale(data, maxPixelSize: 600),
                  let encoded = Self.encodePNG(image) else { return nil }
            return lock.withLock {
                guard device() == id else { return nil }
                try? encoded.write(to: fileURL(for: urlString, deviceID: id), options: .atomic)
                return PlatformImage(data: encoded)
            }
        } catch {
            return nil
        }
    }

    /// A widget may have been signed out while the timeline was loading.
    public func prefetch(urls: [String], deviceID: String, timeout: TimeInterval = 3, maxCount: Int = 6) async {
        var seen = Set<String>()
        await withTaskGroup(of: Void.self) { group in
            for url in urls where seen.count < maxCount && seen.insert(url).inserted {
                group.addTask {
                    guard self.device() == deviceID else { return }
                    _ = await self.load(url, timeout: timeout)
                }
            }
        }
    }

    private static func downscale(_ data: Data, maxPixelSize: Int) -> CGImage? {
        guard let source = CGImageSourceCreateWithData(data as CFData, nil) else { return nil }
        let options: [CFString: Any] = [
            kCGImageSourceCreateThumbnailFromImageAlways: true,
            kCGImageSourceCreateThumbnailWithTransform: true,
            kCGImageSourceThumbnailMaxPixelSize: maxPixelSize,
            kCGImageSourceShouldCacheImmediately: true,
        ]
        return CGImageSourceCreateThumbnailAtIndex(source, 0, options as CFDictionary)
    }

    private static func encodePNG(_ image: CGImage) -> Data? {
        let data = NSMutableData()
        guard let destination = CGImageDestinationCreateWithData(data, UTType.png.identifier as CFString, 1, nil) else {
            return nil
        }
        CGImageDestinationAddImage(destination, image, nil)
        guard CGImageDestinationFinalize(destination) else { return nil }
        return data as Data
    }
}
