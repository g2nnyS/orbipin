import OrbiPinCore
import SwiftUI
import UIKit

struct RootView: View {
    @EnvironmentObject private var model: AppModel

    var body: some View {
        if model.session.isPaired {
            SurfacesView()
        } else {
            PairingView()
        }
    }
}

struct PairingView: View {
    @EnvironmentObject private var model: AppModel
    @State private var serverURL = ""
    @State private var code = ""
    @FocusState private var focused: Field?

    private enum Field {
        case server
        case code
    }

    private var canSubmit: Bool {
        !model.isPairing
            && !serverURL.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
            && !code.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
    }

    var body: some View {
        NavigationStack {
            Form {
                Section {
                    TextField("pair.server_url", text: $serverURL)
                        .textInputAutocapitalization(.never)
                        .autocorrectionDisabled()
                        .keyboardType(.URL)
                        .textContentType(.URL)
                        .focused($focused, equals: .server)
                        .submitLabel(.next)
                        .onSubmit { focused = .code }
                        .onChange(of: serverURL) { _, _ in clearError() }
                    TextField("pair.code", text: $code)
                        .keyboardType(.numberPad)
                        .textContentType(.oneTimeCode)
                        .textInputAutocapitalization(.never)
                        .autocorrectionDisabled()
                        .focused($focused, equals: .code)
                        .submitLabel(.go)
                        .onSubmit { submit() }
                        .onChange(of: code) { _, newValue in
                            let digits = String(newValue.filter(\.isNumber).prefix(6))
                            if digits != newValue {
                                code = digits
                                return
                            }
                            clearError()
                            if digits.count == 6, canSubmit {
                                focused = nil
                                submit()
                            }
                        }
                }

                if let error = model.pairingError {
                    Section {
                        Text(error)
                            .font(.footnote)
                            .foregroundStyle(.red)
                    }
                }

                Section {
                    Button {
                        submit()
                    } label: {
                        HStack {
                            Spacer()
                            if model.isPairing {
                                ProgressView()
                            } else {
                                Text("pair.action")
                            }
                            Spacer()
                        }
                    }
                    .disabled(!canSubmit)
                    .accessibilityLabel(model.isPairing ? Text("pair.busy") : Text("pair.action"))
                }
            }
            .navigationTitle("OrbiPin")
        }
    }

    private func clearError() {
        if model.pairingError != nil {
            model.pairingError = nil
        }
    }

    private func submit() {
        guard canSubmit else { return }
        let url = serverURL
        let pairingCode = code
        Task {
            await model.pair(serverURLText: url, code: pairingCode)
            let feedback = UINotificationFeedbackGenerator()
            if model.pairingError == nil {
                feedback.notificationOccurred(.success)
            } else {
                feedback.notificationOccurred(.error)
            }
        }
    }
}
