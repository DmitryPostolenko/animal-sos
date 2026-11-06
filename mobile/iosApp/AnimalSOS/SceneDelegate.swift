import ComposeApp
import UIKit

class SceneDelegate: UIResponder, UIWindowSceneDelegate {
    var window: UIWindow?

    func sceneWillEnterForeground(_ scene: UIScene) {
        MainViewControllerKt.appDidEnterForeground()
    }

    func scene(
        _ scene: UIScene,
        willConnectTo session: UISceneSession,
        options connectionOptions: UIScene.ConnectionOptions
    ) {
        guard let windowScene = scene as? UIWindowScene else { return }
        let window = UIWindow(windowScene: windowScene)
        window.rootViewController = MainViewControllerKt.MainViewController(
            mapFailure: ProcessInfo.processInfo.arguments.contains("-AnimalSOSMapFailure")
        )
        self.window = window
        window.makeKeyAndVisible()
    }
}
