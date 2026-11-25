@testable import AnimalSOS
import ComposeApp
import UIKit
import XCTest

final class PushFoundationTests: XCTestCase {
    func testOnlyTypedNotificationUUIDIsRouted() {
        let id = "AAAAAAAA-AAAA-4AAA-8AAA-AAAAAAAAAAAA"
        XCTAssertEqual(IOSPushRegistration.notificationId(["notification_id": id, "case_id": "ignored"]), id.lowercased())
        XCTAssertNil(IOSPushRegistration.notificationId(["notification_id": 123]))
        XCTAssertNil(IOSPushRegistration.notificationId(["case_id": id]))
        XCTAssertNil(IOSPushRegistration.notificationId(["notification_id": "DEMO-invalid"]))
    }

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
