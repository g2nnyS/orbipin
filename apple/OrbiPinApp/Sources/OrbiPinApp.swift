import OrbiPinCore
import SwiftUI
import UIKit
import UserNotifications

@main
struct OrbiPinApp: App {
    @UIApplicationDelegateAdaptor(AppDelegate.self) private var appDelegate
    @Environment(\.scenePhase) private var scenePhase

    private var model: AppModel { appDelegate.model }

    var body: some Scene {
        WindowGroup {
            AccountView(session: model.session, start: model.start, disconnect: model.disconnect)
        }
        .onChange(of: scenePhase) { _, phase in
            if phase == .background { model.enterBackground() }
        }
    }
}

/// Receives the APNs device token from UIKit and hands it to `PushRegistrar`.
@MainActor
final class AppDelegate: NSObject, UIApplicationDelegate, UNUserNotificationCenterDelegate {
    // A push-to-start wake can launch the process without creating a window.
    let model = AppModel()

    func application(
        _ application: UIApplication,
        didFinishLaunchingWithOptions launchOptions: [UIApplication.LaunchOptionsKey: Any]? = nil
    ) -> Bool {
        UNUserNotificationCenter.current().delegate = self
        model.observeActivityTokens()
        return true
    }

    nonisolated func userNotificationCenter(
        _ center: UNUserNotificationCenter, willPresent notification: UNNotification
    ) async -> UNNotificationPresentationOptions {
        [.banner, .list, .sound]
    }

    func applicationProtectedDataDidBecomeAvailable(_ application: UIApplication) {
        model.session.resumeAfterUnlock()
        model.observeActivityTokens()
    }

    func applicationDidEnterBackground(_ application: UIApplication) {
        model.enterBackground()
    }

    func application(_ application: UIApplication, didRegisterForRemoteNotificationsWithDeviceToken deviceToken: Data) {
        PushRegistrar.shared.didRegister(token: deviceToken)
    }

    func application(_ application: UIApplication, didFailToRegisterForRemoteNotificationsWithError error: Error) {
        PushRegistrar.shared.didFail()
    }
}

/// Bridges UIKit remote-notification registration to the app model.
final class PushRegistrar {
    static let shared = PushRegistrar()

    var onToken: ((String) -> Void)?
    private(set) var token: String?

    private init() {}

    func register() {
        DispatchQueue.main.async {
            UIApplication.shared.registerForRemoteNotifications()
        }
    }

    func didRegister(token data: Data) {
        let hex = data.hexString
        self.token = hex
        onToken?(hex)
    }

    func didFail() {
        // Registration can fail on simulators or without a push-capable profile.
    }
}
