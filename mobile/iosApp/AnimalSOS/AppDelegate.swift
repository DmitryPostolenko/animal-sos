import ComposeApp
import UIKit

@main
class AppDelegate: UIResponder, UIApplicationDelegate {
    let pushRegistration: PushRegistration = IOSPushRegistration()
    let supportBilling: SupportBilling = IOSSupportBilling()

    func application(
        _ application: UIApplication,
        configurationForConnecting connectingSceneSession: UISceneSession,
        options: UIScene.ConnectionOptions
    ) -> UISceneConfiguration {
        UISceneConfiguration(name: "Default Configuration", sessionRole: connectingSceneSession.role)
    }
}
