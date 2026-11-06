@testable import AnimalSOS
import ComposeApp
import UIKit
import XCTest

final class PushFoundationTests: XCTestCase {
    @MainActor
    func testPushIsOffWithoutProviderConfiguration() async throws {
        let bundle = Bundle.main
        XCTAssertNil(bundle.url(forResource: "GoogleService-Info", withExtension: "plist"))
        for key in [
            "FirebaseAppDelegateProxyEnabled",
            "FirebaseDataCollectionDefaultEnabled",
            "FirebaseMessagingAutoInitEnabled",
        ] {
            XCTAssertEqual(bundle.object(forInfoDictionaryKey: key) as? Bool, false, key)
        }

        let delegate = try XCTUnwrap(UIApplication.shared.delegate as? AppDelegate)
        XCTAssertEqual(delegate.pushRegistration.availability(), .notconfigured)
    }
}
