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
    public static let shared = ImageCache()

    public let directory: URL
    private let lock = NSLock()

    public init(directory: URL? = nil) {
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

    public func fileURL(for urlString: String) -> URL {
        let digest = SHA256.hash(data: Data(urlString.utf8))
            .map { String(format: "%02x", $0) }
            .joined()
        return directory.appendingPathComponent(digest).appendingPathExtension("img")
    }

    public func cachedImage(for urlString: String) -> PlatformImage? {
        lock.lock()
        let fileURL = self.fileURL(for: urlString)
        lock.unlock()
        guard let data = try? Data(contentsOf: fileURL) else { return nil }
        return PlatformImage(data: data)
    }

    @discardableResult
    public func store(_ data: Data, for urlString: String, maxPixelSize: Int = 600) -> PlatformImage? {
        guard let downscaled = Self.downscale(data, maxPixelSize: maxPixelSize) else { return nil }
        guard let encoded = Self.encodePNG(downscaled) else { return nil }
        lock.lock()
        let fileURL = self.fileURL(for: urlString)
        try? encoded.write(to: fileURL, options: .atomic)
        lock.unlock()
        return PlatformImage(data: encoded)
    }

    /// Downloads and caches remote images in parallel. Best-effort: failures are ignored
    /// and renderers fall back to a placeholder.
    public func prefetch(urls: [String], timeout: TimeInterval = 3, maxCount: Int = 6) async {
        var candidates: [String] = []
        var seen = Set<String>()
        for url in urls {
            guard seen.insert(url).inserted else { continue }
            guard url.hasPrefix("https://") || url.hasPrefix("http://") else { continue }
            if cachedImage(for: url) != nil { continue }
            candidates.append(url)
            if candidates.count >= maxCount { break }
        }
        guard !candidates.isEmpty else { return }
        await withTaskGroup(of: Void.self) { group in
            for urlString in candidates {
                group.addTask { [weak self] in
                    guard let self, let url = URL(string: urlString) else { return }
                    var request = URLRequest(url: url)
                    request.timeoutInterval = timeout
                    request.setValue("image/*", forHTTPHeaderField: "Accept")
                    guard let (data, response) = try? await URLSession.shared.data(for: request),
                          data.count <= 4 * 1024 * 1024,
                          let http = response as? HTTPURLResponse,
                          (200..<300).contains(http.statusCode) else { return }
                    _ = self.store(data, for: urlString)
                }
            }
            await group.waitForAll()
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
