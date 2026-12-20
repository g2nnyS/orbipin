import OrbiPinCore
import SwiftUI
#if os(iOS)
import AVFoundation
import VisionKit
#endif

struct PairingForm: View {
    let busy: Bool
    @Binding var error: String?
    let pair: (String, String) async -> Void

    @State private var server = ""
    @State private var code = ""
    @State private var manual = false
    @State private var scanning = false
    @State private var confirmation = false
    @State private var scanned: PairingLink?
    @FocusState private var field: Field?

    private enum Field { case address, code }
    private var privateCode: Bool { code.hasPrefix("op_setup_") }

    var body: some View {
        GeometryReader { proxy in
            ScrollView {
                VStack(spacing: 20) {
                    Image("OrbiPinLogo")
                        .resizable()
                        .frame(width: 76, height: 76)
                        .clipShape(RoundedRectangle(cornerRadius: 19, style: .continuous))
                        .accessibilityHidden(true)
                    Text("pair.heading").font(.title.bold())
                    #if os(iOS)
                    if manual {
                        manualFields
                    } else {
                        Text("pair.scanIntro").multilineTextAlignment(.center)
                            .foregroundStyle(.secondary)
                        Button { Task { await requestScan() } } label: {
                            Label("pair.scan", systemImage: "qrcode.viewfinder")
                                .frame(maxWidth: .infinity, minHeight: 30)
                        }
                        .buttonStyle(.borderedProminent).controlSize(.large)
                        pasteButton
                        Button("pair.manual") { manual = true }
                            .frame(minHeight: 34)
                    }
                    #else
                    pasteButton
                    manualFields
                    #endif
                    if let error {
                        Text(error).font(.callout).foregroundStyle(.red)
                            .multilineTextAlignment(.center)
                    }
                }
                .disabled(busy)
                .frame(maxWidth: 360)
                .padding(30)
                .frame(maxWidth: .infinity, minHeight: proxy.size.height)
            }
        }
        .tint(AppStyle.brand)
        .background(AppStyle.canvas)
        #if os(iOS)
        .sheet(isPresented: $scanning, onDismiss: {
            guard let link = scanned else { return }
            scanned = nil
            accept(link)
        }) {
            PairScanner { value in
                scanning = false
                guard let value, let link = PairingLink(value) else {
                    error = String(localized: "pair.scanError")
                    return
                }
                scanned = link
            }
            .ignoresSafeArea()
            .overlay(alignment: .topTrailing) {
                Button("common.cancel") { scanning = false }
                    .buttonStyle(.borderedProminent)
                    .padding()
            }
        }
        #endif
        .onOpenURL { url in
            guard !busy, !scanning else { return }
            receive(url.absoluteString)
        }
        .alert("pair.confirm", isPresented: $confirmation) {
            Button("common.cancel", role: .cancel) { code = "" }
            Button("pair.action") { submit() }
        } message: {
            if privateCode { Text("pair.setupConfirm \(server)") }
            else { Text(verbatim: server) }
        }
    }

    private var pasteButton: some View {
        Button {
            receive(Clipboard.read())
        } label: {
            Label("pair.paste", systemImage: "doc.on.clipboard")
                .frame(maxWidth: .infinity, minHeight: 28)
        }
        .buttonStyle(.bordered).controlSize(.large)
    }

    private func receive(_ value: String?) {
        guard let value, let link = PairingLink(value) else {
            error = String(localized: "pair.invalidLink")
            return
        }
        accept(link)
    }

    private func accept(_ link: PairingLink) {
        field = nil
        error = nil
        server = link.server.absoluteString
        code = link.code
        confirmation = true
    }

    private var manualFields: some View {
        VStack(spacing: 16) {
            Text("pair.manualIntro")
                .multilineTextAlignment(.center).foregroundStyle(.secondary)
            VStack(spacing: 0) {
                TextField("pair.server_url", text: $server)
                    .focused($field, equals: .address)
                    .autocorrectionDisabled()
                    #if os(iOS)
                    .keyboardType(.URL)
                    .textContentType(.URL)
                    .textInputAutocapitalization(.never)
                    .submitLabel(.next)
                    #endif
                    .onSubmit { field = .code }
                    .onChange(of: server) { _, value in
                        error = nil
                        if let link = PairingLink(value) { accept(link) }
                    }
                    .padding(16)
                Divider().padding(.leading, 16)
                // Password fields offer to save disposable codes. A one-time
                // input accepts digits and setup text, masking the latter.
                TextField("pair.code", text: $code)
                    .focused($field, equals: .code)
                    .monospacedDigit()
                    .autocorrectionDisabled()
                    .foregroundStyle(privateCode ? Color.clear : Color.primary)
                    .tint(privateCode ? Color.clear : AppStyle.brand)
                    .privacySensitive(privateCode)
                    .accessibilityValue(Text(verbatim: privateCode ? "••••••••" : code))
                    .overlay(alignment: .leading) {
                        if privateCode {
                            HStack {
                                Image(systemName: "lock.fill")
                                Text(verbatim: "••••••••")
                                Spacer()
                                Button { code = "" } label: {
                                    Image(systemName: "xmark.circle.fill")
                                }
                                .buttonStyle(.plain)
                                .accessibilityLabel(Text("common.cancel"))
                            }
                            .foregroundStyle(.secondary)
                        }
                    }
                    #if os(iOS)
                    .keyboardType(.asciiCapable)
                    .textInputAutocapitalization(.never)
                    .textContentType(.oneTimeCode)
                    #endif
                    .onSubmit(confirm)
                    .onChange(of: code) { _, value in
                        error = nil
                        if let link = PairingLink(value) { accept(link) }
                        else { code = value.trimmingCharacters(in: .whitespacesAndNewlines) }
                    }
                    .padding(16)
            }
            .textFieldStyle(.plain)
            .background(AppStyle.surface, in: RoundedRectangle(cornerRadius: 17))
            Button(action: confirm) {
                if busy {
                    ProgressView().frame(maxWidth: .infinity, minHeight: 28)
                } else {
                    Text("pair.action").frame(maxWidth: .infinity, minHeight: 28)
                }
            }
            .buttonStyle(.borderedProminent).controlSize(.large)
            .disabled(!PairingLink.validCode(code) || server.isEmpty)
            #if os(iOS)
            Button("pair.scan") { manual = false; error = nil }
                .frame(minHeight: 44)
            #endif
        }
    }

    private func confirm() {
        guard !busy, PairingLink.validCode(code), !server.isEmpty else { return }
        guard let normalized = OrbiPinClient.normalizeBaseURL(server) else {
            error = String(localized: "pair.error.invalid_url")
            return
        }
        field = nil
        server = normalized.absoluteString
        confirmation = true
    }

    private func submit() {
        guard !busy, PairingLink.validCode(code), !server.isEmpty else { return }
        manual = true
        let address = server, secret = code
        Task { await pair(address, secret) }
    }

    #if os(iOS)
    private func requestScan() async {
        guard DataScannerViewController.isSupported else {
            manual = true
            error = String(localized: "pair.scanUnavailable")
            return
        }
        guard await AVCaptureDevice.requestAccess(for: .video), DataScannerViewController.isAvailable else {
            manual = true
            error = String(localized: "pair.cameraDenied")
            return
        }
        error = nil
        scanning = true
    }
    #endif
}
