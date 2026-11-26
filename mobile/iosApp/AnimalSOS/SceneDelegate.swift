import ComposeApp
import UIKit

class SceneDelegate: UIResponder, UIWindowSceneDelegate {
    var window: UIWindow?

    func sceneDidDisconnect(_ scene: UIScene) {
        (UIApplication.shared.delegate as? AppDelegate)?.photoPicker.disconnect()
    }

    func sceneWillEnterForeground(_ scene: UIScene) {
        MainViewControllerKt.appDidEnterForeground()
    }

    func sceneDidBecomeActive(_ scene: UIScene) {
        MainViewControllerKt.setChatForeground(active: true)
    }

    func sceneWillResignActive(_ scene: UIScene) {
        MainViewControllerKt.setChatForeground(active: false)
    }

    func scene(
        _ scene: UIScene,
        willConnectTo session: UISceneSession,
        options connectionOptions: UIScene.ConnectionOptions
    ) {
        guard let windowScene = scene as? UIWindowScene else { return }
        let window = UIWindow(windowScene: windowScene)
        #if DEBUG && targetEnvironment(simulator)
        let localAuth = true
        #else
        let localAuth = false
        #endif
        guard let app = UIApplication.shared.delegate as? AppDelegate else { return }
        window.rootViewController = MainViewControllerKt.MainViewController(
            mapFailure: ProcessInfo.processInfo.arguments.contains("-AnimalSOSMapFailure"),
            localAuth: localAuth,
            secureSessionAccess: IOSSecureSessionAccess(),
            pushRegistration: app.pushRegistration,
            photoPicker: app.photoPicker,
            messageDraftAccess: IOSSecureSessionAccess(name: "chat-draft-v1")
        )
        app.photoPicker.presenter = window.rootViewController
        self.window = window
        window.makeKeyAndVisible()
        if let response = connectionOptions.notificationResponse { app.pushRegistration.open(response) }
    }
}
