import XCTest

final class AnimalSOSUITests: XCTestCase {
    private var app: XCUIApplication!

    override func setUpWithError() throws {
        continueAfterFailure = false
        app = XCUIApplication()
        app.launchArguments += ["-AppleLanguages", "(en)", "-AppleLocale", "en_US"]
    }

    func testMapPanChangesSelectedLongitude() throws {
        app.launch()
        let map = element("animal_map")
        XCTAssertTrue(map.waitForExistence(timeout: 30))
        waitForLabel("map_status", containing: "Tap the map", timeout: 30)
        map.coordinate(withNormalizedOffset: CGVector(dx: 0.55, dy: 0.45)).tap()
        let latitude = element("latitude_input")
        let longitude = element("longitude_input")
        XCTAssertTrue(latitude.waitForExistence(timeout: 10))
        XCTAssertTrue(longitude.waitForExistence(timeout: 10))
        XCTAssertFalse(fieldValue(latitude).isEmpty)
        XCTAssertFalse(fieldValue(longitude).isEmpty)
        let initialLongitude = try XCTUnwrap(Double(fieldValue(longitude)))
        attach("map-pin")
        let start = map.coordinate(withNormalizedOffset: CGVector(dx: 0.3, dy: 0.5))
        let end = map.coordinate(withNormalizedOffset: CGVector(dx: 0.7, dy: 0.5))
        start.press(forDuration: 0.1, thenDragTo: end)
        map.coordinate(withNormalizedOffset: CGVector(dx: 0.55, dy: 0.45)).tap()
        let changedLongitude = NSPredicate { [self] _, _ in
            guard let value = Double(fieldValue(longitude)) else { return false }
            return abs(value - initialLongitude) > 0.0001
        }
        let moved = XCTNSPredicateExpectation(predicate: changedLongitude, object: longitude)
        XCTAssertEqual(XCTWaiter.wait(for: [moved], timeout: 10), .completed)
        attach("map-pan-verified")
        map.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: 0.5)).doubleTap()
        attach("map-zoom")
    }

    func testGPSUnavailableAndManualConfirmationResetsOnEdit() throws {
        app.launch()
        tap("use_location")
        XCTAssertTrue(element("location_unavailable").waitForExistence(timeout: 10))
        enter("12.5", in: "latitude_input")
        enter("-130.25", in: "longitude_input")
        tap("confirm_location")
        XCTAssertTrue(element("location_confirmed").waitForExistence(timeout: 10))
        attach("manual-confirmed")
        enter("12.6", in: "latitude_input")
        XCTAssertFalse(element("location_confirmed").exists)
    }

    func testMapFailureStillAllowsManualEntry() throws {
        app.launchArguments.append("-AnimalSOSMapFailure")
        app.launch()
        waitForLabel("map_status", containing: "Map unavailable", timeout: 30)
        enter("91", in: "latitude_input")
        enter("-130.25", in: "longitude_input")
        tap("confirm_location")
        XCTAssertTrue(element("coordinate_error").waitForExistence(timeout: 10))
        XCTAssertFalse(element("location_confirmed").exists)
        enter("12.5", in: "latitude_input")
        tap("confirm_location")
        XCTAssertTrue(element("location_confirmed").waitForExistence(timeout: 10))
        attach("map-failed-manual")
    }

    private func element(_ id: String) -> XCUIElement {
        app.descendants(matching: .any).matching(identifier: id).firstMatch
    }

    private func waitForLabel(_ id: String, containing value: String, timeout: TimeInterval) {
        let target = element(id)
        let predicate = NSPredicate(format: "label CONTAINS %@", value)
        let expectation = XCTNSPredicateExpectation(predicate: predicate, object: target)
        XCTAssertEqual(XCTWaiter.wait(for: [expectation], timeout: timeout), .completed)
    }

    private func reveal(_ target: XCUIElement) {
        // Scroll outside the map, first towards the bottom and then back to the top.
        // Compose may omit an off-screen node from the accessibility tree.
        for direction in [true, false] {
            for _ in 0..<8 {
                if target.exists && target.isHittable { return }
                let fromY = direction ? 0.85 : 0.55
                let toY = direction ? 0.55 : 0.85
                let from = app.coordinate(withNormalizedOffset: CGVector(dx: 0.9, dy: fromY))
                let to = app.coordinate(withNormalizedOffset: CGVector(dx: 0.9, dy: toY))
                from.press(forDuration: 0.1, thenDragTo: to)
            }
        }
        attach("unreachable-control")
        XCTAssertTrue(target.exists && target.isHittable, "Element is not reachable: \(target)")
    }

    private func tap(_ id: String) {
        let target = element(id)
        reveal(target)
        target.tap()
    }

    private func fieldValue(_ field: XCUIElement) -> String {
        (field.value as? String) ?? ""
    }

    private func enter(_ text: String, in id: String) {
        let field = element(id)
        reveal(field)
        field.tap()
        let existing = fieldValue(field)
        if !existing.isEmpty {
            field.typeText(String(repeating: XCUIKeyboardKey.delete.rawValue, count: existing.count))
        }
        field.typeText(text)
        let done = app.keyboards.buttons["Done"]
        if done.waitForExistence(timeout: 2) && done.isHittable {
            done.tap()
        } else {
            field.typeText("\n")
        }
    }

    private func attach(_ name: String) {
        let attachment = XCTAttachment(screenshot: XCUIScreen.main.screenshot())
        attachment.name = name
        attachment.lifetime = .keepAlways
        add(attachment)
    }
}
