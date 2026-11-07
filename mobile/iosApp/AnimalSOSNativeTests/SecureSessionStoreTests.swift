@testable import AnimalSOS
import ComposeApp
import XCTest

final class SecureSessionStoreTests: XCTestCase {
    func testKeychainReopensReplacesAndDeletesARecord() throws {
        let name = "demo-session-xctest"
        let store = MainViewControllerKt.createIosSecureSessionStore(access: IOSSecureSessionAccess(name: name))
        try store.clear()
        addTeardownBlock { try store.clear() }

        XCTAssertNil(try store.read())
        try store.write(value: "DEMO private session payload")
        let reopened = MainViewControllerKt.createIosSecureSessionStore(access: IOSSecureSessionAccess(name: name))
        XCTAssertEqual(try reopened.read(), "DEMO private session payload")
        try reopened.write(value: "DEMO rotated session")
        XCTAssertEqual(try store.read(), "DEMO rotated session")
        try reopened.clear()
        XCTAssertNil(try store.read())
    }
}
