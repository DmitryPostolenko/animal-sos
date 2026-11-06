import ComposeApp
import FirebaseCore
import FirebaseMessaging
import Foundation

final class IOSPushRegistration: NSObject, PushRegistration {
    func availability() -> PushAvailability {
        guard Bundle.main.url(forResource: "GoogleService-Info", withExtension: "plist") != nil,
              FirebaseApp.app() != nil else {
            return .notconfigured
        }
        return .configurationpresent
    }
}
