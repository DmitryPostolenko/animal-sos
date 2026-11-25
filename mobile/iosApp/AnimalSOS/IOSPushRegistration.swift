import ComposeApp
import FirebaseCore
import FirebaseMessaging
import UIKit
import UserNotifications

final class IOSPushRegistration: NSObject, PushRegistration, MessagingDelegate, UNUserNotificationCenterDelegate {
    private let key = "dev.animalsos.device-push"
    private var generation = 0
    private var pending: PushTokenCallback?
    private var lastToken: String?
    private var deleting = false
    private var afterDelete: (() -> Void)?

    func availability() -> PushAvailability {
        Bundle.main.url(forResource: "GoogleService-Info", withExtension: "plist") == nil
            ? .notconfigured : .configurationpresent
    }

    func installDelegate() {
        if availability() == .configurationpresent {
            UNUserNotificationCenter.current().delegate = self
        }
    }

    func readPreference() -> String? { UserDefaults.standard.string(forKey: key) }

    func savePreference(value: String?) { UserDefaults.standard.set(value, forKey: key) }

    func requestToken(prompt: Bool, callback: PushTokenCallback) {
        guard availability() == .configurationpresent else { callback.unavailable(); return }
        if deleting {
            afterDelete = { self.requestToken(prompt: prompt, callback: callback) }
            return
        }
        generation += 1
        let request = generation
        let center = UNUserNotificationCenter.current()
        let proceed: (Bool) -> Void = { granted in
            DispatchQueue.main.async {
                guard request == self.generation else { return }
                guard granted else { callback.denied(); return }
                if FirebaseApp.app() == nil { FirebaseApp.configure() }
                Messaging.messaging().delegate = self
                self.pending = callback
                UIApplication.shared.registerForRemoteNotifications()
            }
        }
        if prompt {
            center.requestAuthorization(options: [.alert, .sound]) { granted, error in
                if error != nil { DispatchQueue.main.async { callback.unavailable() } } else { proceed(granted) }
            }
        } else {
            center.getNotificationSettings { settings in
                proceed([.authorized, .provisional, .ephemeral].contains(settings.authorizationStatus))
            }
        }
    }

    func registered(apnsToken: Data) {
        guard FirebaseApp.app() != nil, let callback = pending else { return }
        pending = nil
        let request = generation
        Messaging.messaging().apnsToken = apnsToken
        Messaging.messaging().token { token, _ in
            DispatchQueue.main.async {
                guard self.generation == request else { return }
                guard let token, !token.isEmpty else { callback.unavailable(); return }
                self.lastToken = token
                callback.received(token: token)
            }
        }
    }

    func registrationFailed() {
        pending?.unavailable()
        pending = nil
    }

    func messaging(_ messaging: Messaging, didReceiveRegistrationToken fcmToken: String?) {
        DispatchQueue.main.async {
            guard let token = fcmToken, self.pending == nil, self.lastToken != token else { return }
            self.lastToken = token
            MainViewControllerKt.pushTokenChanged()
        }
    }

    func stop() {
        generation += 1
        pending = nil
        lastToken = nil
        afterDelete = nil
        UNUserNotificationCenter.current().removeAllDeliveredNotifications()
        UIApplication.shared.unregisterForRemoteNotifications()
        if FirebaseApp.app() != nil && !deleting {
            deleting = true
            Messaging.messaging().delegate = nil
            Messaging.messaging().deleteToken { _ in
                DispatchQueue.main.async {
                    self.deleting = false
                    let resume = self.afterDelete
                    self.afterDelete = nil
                    resume?()
                }
            }
        }
    }

    func userNotificationCenter(_ center: UNUserNotificationCenter, willPresent notification: UNNotification,
                                withCompletionHandler completion: @escaping (UNNotificationPresentationOptions) -> Void) {
        if let id = Self.notificationId(notification.request.content.userInfo) {
            DispatchQueue.main.async { MainViewControllerKt.pushReceived(notificationId: id) }
        }
        completion([])
    }

    func userNotificationCenter(_ center: UNUserNotificationCenter, didReceive response: UNNotificationResponse,
                                withCompletionHandler completion: @escaping () -> Void) {
        DispatchQueue.main.async {
            self.open(response)
            completion()
        }
    }

    func open(_ response: UNNotificationResponse) {
        guard response.actionIdentifier == UNNotificationDefaultActionIdentifier,
              let id = Self.notificationId(response.notification.request.content.userInfo) else { return }
        MainViewControllerKt.pushTapped(notificationId: id)
    }

    static func notificationId(_ info: [AnyHashable: Any]) -> String? {
        guard let raw = info["notification_id"] as? String, let id = UUID(uuidString: raw) else { return nil }
        return id.uuidString.lowercased()
    }
}
