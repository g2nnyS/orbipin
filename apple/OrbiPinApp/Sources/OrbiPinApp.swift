import OrbiPinCore
import SwiftUI
import UIKit

@main
struct OrbiPinApp: App {
    @UIApplicationDelegateAdaptor(AppDelegate.self) private var appDelegate
    @StateObject private var model = AppModel()

    var body: some Scene {
        WindowGroup {
            RootView()
                .environmentObject(model)
                .task {
                    await model.start()
                }
        }
    }
}

/// Receives the APNs device token from UIKit and hands it to `PushRegistrar`.
final class AppDelegate: NSObject, UIApplicationDelegate {
    func application(
        _ application: UIApplication,
        didFinishLaunchingWithOptions launchOptions: [UIApplication.LaunchOptionsKey: Any]? = nil
    ) -> Bool {
        true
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
