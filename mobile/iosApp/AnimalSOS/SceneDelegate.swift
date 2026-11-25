import ComposeApp
import UIKit

class SceneDelegate: UIResponder, UIWindowSceneDelegate {
    var window: UIWindow?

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
        window.rootViewController = MainViewControllerKt.MainViewController(
            mapFailure: ProcessInfo.processInfo.arguments.contains("-AnimalSOSMapFailure"),
            localAuth: localAuth,
            secureSessionAccess: IOSSecureSessionAccess()
        )
        self.window = window
        window.makeKeyAndVisible()
    }
}
