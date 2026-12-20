import OrbiPinCore
import OrbiPinUI
import SwiftUI

enum AppStyle {
    static let brand = OrbiPalette.standard.brand
    static let surface = OrbiPalette.cardBackground
    #if os(iOS)
    static let canvas = Color(.systemGroupedBackground)
    #else
    static let canvas = Color(nsColor: .windowBackgroundColor)
    #endif
}

/// The user navigates by card identity. Replacing the underlying surface does
/// not dismiss a detail page or change its selection.
struct CardLibrary: View {
    @ObservedObject var session: DeviceSession
    let disconnect: () async -> Void

    private enum Route: Hashable {
        case settings
        case card(String)
    }

    @State private var path: [Route] = []
    @State private var quickActionBusy = false
    @State private var creating = false
    @State private var enrolling = false
    @State private var browsing = false
    @State private var selectedExample: String?
    @State private var enrollmentRevision = 0
    @State private var error: String?

    var body: some View {
        NavigationStack(path: $path) {
            ScrollView {
                VStack(alignment: .leading, spacing: 16) {
                    HStack {
                        Text(verbatim: "OrbiPin")
                            .font(.system(.largeTitle, weight: .bold))
                            .tracking(-1.1)
                            .accessibilityAddTraits(.isHeader)
                        Spacer()
                        if !session.cards.isEmpty {
                            Menu {
                                Button { browsing = true } label: {
                                    Label {
                                        Text("browse", tableName: "Starters")
                                    } icon: { Image(systemName: "rectangle.stack") }
                                }
                                Button { creating = true } label: {
                                    Label("create.prepare", systemImage: "doc.on.doc")
                                }
                                if session.management != nil {
                                    Button { enrolling = true } label: {
                                        Label("agents.add", systemImage: "plus")
                                    }
                                }
                            } label: {
                                Image(systemName: "plus").font(.title2)
                                    .frame(width: 44, height: 44)
                                    .background(AppStyle.surface, in: Circle())
                            }
                            .menuStyle(.borderlessButton)
                            .menuIndicator(.hidden)
                            .fixedSize()
                            .accessibilityLabel(Text("create.title"))
                        }
                        Button {
                            path.append(.settings)
                        } label: {
                            Image(systemName: "gearshape")
                                .font(.title2)
                                .frame(width: 44, height: 44)
                                .background(AppStyle.surface, in: Circle())
                        }
                        .buttonStyle(.plain)
                        .accessibilityLabel(Text("device.settings"))
                    }
                    .padding(.horizontal, 4)
                    .padding(.bottom, 5)
                    if session.syncFailed || session.connection == .waiting {
                        SyncWarning(session: session)
                    }
                    if session.cards.isEmpty {
                        if session.lastSyncAt == nil, !session.syncFailed {
                            ProgressView().frame(maxWidth: .infinity).padding(.top, 70)
                        } else {
                            EmptyLibrary(client: session.management, enroll: { enrolling = true },
                                         create: { creating = true }, browse: { browsing = true })
                                .id(enrollmentRevision)
                        }
                    } else {
                        ForEach(session.cards) { card in
                            CardTile(card: card, session: session, open: {
                                path.append(.card(card.id))
                            }, resume: {
                                Task { await resume(card.id) }
                            })
                            .disabled(quickActionBusy)
                        }
                    }
                }
                .frame(maxWidth: 610)
                .padding(.horizontal, 18)
                .padding(.top, 18)
                .padding(.bottom, 32)
                .frame(maxWidth: .infinity)
            }
            .background(AppStyle.canvas)
            .refreshable { await session.refresh() }
            #if os(iOS)
            .toolbar(.hidden, for: .navigationBar)
            #endif
            .navigationDestination(for: Route.self) { route in
                switch route {
                case .settings:
                    DeviceSettings(session: session, disconnect: disconnect)
                case .card(let id):
                    CardDetail(session: session, id: id)
                }
            }
            .alert("action.failed", isPresented: Binding(get: { error != nil }, set: { if !$0 { error = nil } })) {
                Button("common.ok", role: .cancel) {}
            } message: { Text(error ?? "") }
        }
        // Discard retained child pages and sheets immediately on a role change.
        .environmentObject(session)
        .id(session.management != nil)
        .tint(AppStyle.brand)
        .sheet(isPresented: $creating) { CreateCardPrompt(client: session.management) }
        .sheet(isPresented: $browsing, onDismiss: {
            defer { selectedExample = nil }
            if let id = selectedExample, session.cards.count > 1, session.cards.contains(where: { $0.id == id }) {
                path.append(.card(id))
            }
        }) {
            StarterGallery(session: session.management == nil ? nil : session) { selectedExample = $0 }
        }
        .sheet(isPresented: $enrolling, onDismiss: { enrollmentRevision += 1 }) {
            if let client = session.management { AgentEnrollment(client: client) }
        }
        .onChange(of: session.management != nil) { _, authorized in
            if !authorized {
                enrolling = false
                creating = false
                browsing = false
                selectedExample = nil
                path.removeAll()
            }
        }
    }

    @MainActor
    private func resume(_ id: String) async {
        quickActionBusy = true
        defer { quickActionBusy = false }
        do {
            try await session.changeCard(id: id, change: CardChange(paused: false))
        } catch { self.error = AppMessage.forError(error) }
    }
}

private struct SyncWarning: View {
    @ObservedObject var session: DeviceSession

    var body: some View {
        HStack {
            Image(systemName: "wifi.exclamationmark").foregroundStyle(.orange)
            VStack(alignment: .leading, spacing: 3) {
                Text("sync.interrupted")
                if let date = session.lastSyncAt {
                    Text("sync.last \(date.formatted(date: .abbreviated, time: .shortened))")
                        .foregroundStyle(.secondary)
                }
            }
            Spacer()
            Button("common.refresh") { Task { await session.refresh() } }.buttonStyle(.borderless)
        }.font(.footnote)
    }
}

private struct EmptyLibrary: View {
    let client: ManagementClient?
    let enroll: () -> Void
    let create: () -> Void
    let browse: () -> Void
    @State private var needsAgent = true

    var body: some View {
        VStack(spacing: 16) {
            Image(systemName: "rectangle.stack.badge.plus")
                .font(.system(size: 48)).foregroundStyle(AppStyle.brand)
            Text("empty.create").font(.title2.bold())
            if client != nil && needsAgent {
                Button(action: enroll) {
                    Label("agents.add", systemImage: "plus").frame(maxWidth: .infinity)
                }
                .buttonStyle(.borderedProminent).controlSize(.large)
            } else {
                Button(action: create) {
                    Label("create.prepare", systemImage: "doc.on.doc").frame(maxWidth: .infinity)
                }
                .buttonStyle(.borderedProminent).controlSize(.large)
            }
            Button(action: browse) {
                Label {
                    Text("browse", tableName: "Starters")
                } icon: { Image(systemName: "rectangle.stack") }
                .frame(maxWidth: .infinity)
            }
            .buttonStyle(.bordered).controlSize(.large)
        }
        .frame(maxWidth: 380)
        .frame(maxWidth: .infinity)
        .padding(.horizontal, 10)
        .padding(.top, 58)
        .task(id: client != nil) {
            guard let client, let agents = try? await client.agents(), !Task.isCancelled else { return }
            needsAgent = !agents.contains { $0.revokedAt?.isEmpty != false }
        }
    }
}

private struct CreateCardPrompt: View {
    let client: ManagementClient?
    @Environment(\.dismiss) private var dismiss
    @State private var copied = false
    @State private var enrolling = false

    var body: some View {
        ScrollView {
            VStack(spacing: 18) {
                Text("create.title").font(.title2.bold())
                Text("empty.example")
                    .frame(maxWidth: .infinity, alignment: .leading)
                    .padding(16).background(AppStyle.canvas, in: RoundedRectangle(cornerRadius: 16))
                Button {
                    Clipboard.copy(String(localized: "empty.example"))
                    copied = true
                } label: {
                    Label(LocalizedStringKey(copied ? "common.copied" : "create.copy"),
                          systemImage: copied ? "checkmark" : "doc.on.doc")
                        .frame(maxWidth: .infinity)
                }
                .buttonStyle(.borderedProminent).controlSize(.large)
                if client != nil { Button("agents.add") { enrolling = true }.buttonStyle(.borderless) }
                Button("common.done") { dismiss() }.buttonStyle(.borderless).frame(minHeight: 34)
            }
            .padding(26)
        }
        .sheet(isPresented: $enrolling) {
            if let client { AgentEnrollment(client: client) }
        }
        .managementSheet()
    }
}

enum Clipboard {
    static func copy(_ text: String, sensitive: Bool = false) {
        #if os(iOS)
        if sensitive {
            UIPasteboard.general.setItems([["public.utf8-plain-text": text]],
                                          options: [.expirationDate: Date().addingTimeInterval(600)])
        } else {
            UIPasteboard.general.string = text
        }
        #else
        NSPasteboard.general.clearContents()
        NSPasteboard.general.setString(text, forType: .string)
        if sensitive {
            let revision = NSPasteboard.general.changeCount
            DispatchQueue.main.asyncAfter(deadline: .now() + 600) {
                if NSPasteboard.general.changeCount == revision { NSPasteboard.general.clearContents() }
            }
        }
        #endif
    }
}
