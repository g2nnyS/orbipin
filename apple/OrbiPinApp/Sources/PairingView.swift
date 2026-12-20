import SwiftUI
import VisionKit

struct RootView: View {
    @EnvironmentObject var model: AppModel

    var body: some View {
        if model.session.isPaired {
            CardLibrary(session: model.session, disconnect: model.disconnect)
        } else {
            PairingForm(busy: model.isPairing, error: $model.pairingError, pair: model.pair)
        }
    }
}

struct PairScanner: UIViewControllerRepresentable {
    var onResult: (String?) -> Void

    func makeCoordinator() -> Coordinator { Coordinator(onResult) }

    func makeUIViewController(context: Context) -> DataScannerViewController {
        let scanner = DataScannerViewController(
            recognizedDataTypes: [.barcode(symbologies: [.qr])],
            recognizesMultipleItems: false,
            isHighlightingEnabled: true
        )
        scanner.delegate = context.coordinator
        Task { @MainActor in
            do { try scanner.startScanning() }
            catch { context.coordinator.finish(scanner, result: nil) }
        }
        return scanner
    }

    func updateUIViewController(_ scanner: DataScannerViewController, context: Context) {}

    static func dismantleUIViewController(_ scanner: DataScannerViewController, coordinator: Coordinator) {
        scanner.stopScanning()
        scanner.delegate = nil
    }

    @MainActor final class Coordinator: NSObject, DataScannerViewControllerDelegate {
        private var result: ((String?) -> Void)?
        init(_ result: @escaping (String?) -> Void) { self.result = result }

        func dataScanner(_ scanner: DataScannerViewController, didAdd items: [RecognizedItem], allItems: [RecognizedItem]) {
            for case .barcode(let barcode) in items {
                finish(scanner, result: barcode.payloadStringValue)
                return
            }
        }

        func dataScanner(_ scanner: DataScannerViewController, becameUnavailableWithError error: DataScannerViewController.ScanningUnavailable) {
            finish(scanner, result: nil)
        }

        func finish(_ scanner: DataScannerViewController, result value: String?) {
            scanner.stopScanning()
            let completion = result
            result = nil
            completion?(value)
        }
    }
}
