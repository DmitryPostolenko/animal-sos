import Foundation
import XCTest

final class AnimalSOSUITests: XCTestCase {
    private var app: XCUIApplication!

    override func setUpWithError() throws {
        continueAfterFailure = false
        app = XCUIApplication()
        app.launchArguments += ["-AppleLanguages", "(en)", "-AppleLocale", "en_US"]
    }

    func testMapPanChangesSelectedLongitude() throws {
        launchFreshDraft()
        let map = element("animal_map")
        XCTAssertTrue(map.waitForExistence(timeout: 30))
        waitForLabel("map_status", containing: "Tap the map", timeout: 30)
        map.coordinate(withNormalizedOffset: CGVector(dx: 0.55, dy: 0.45)).tap()
        let latitude = element("latitude_input")
        let longitude = element("longitude_input")
        reveal(latitude)
        waitForCoordinate(latitude)
        reveal(longitude)
        waitForCoordinate(longitude)
        let initialLongitude = try XCTUnwrap(Double(fieldValue(longitude)))
        revealMap(map)
        attach("map-pin")
        let start = map.coordinate(withNormalizedOffset: CGVector(dx: 0.3, dy: 0.5))
        let end = map.coordinate(withNormalizedOffset: CGVector(dx: 0.7, dy: 0.5))
        start.press(forDuration: 0.1, thenDragTo: end)
        map.coordinate(withNormalizedOffset: CGVector(dx: 0.55, dy: 0.45)).tap()
        reveal(longitude)
        let changedLongitude = NSPredicate { [self] _, _ in
            guard let value = Double(fieldValue(longitude)) else { return false }
            return abs(value - initialLongitude) > 0.0001
        }
        let moved = XCTNSPredicateExpectation(predicate: changedLongitude, object: longitude)
        XCTAssertEqual(XCTWaiter.wait(for: [moved], timeout: 10), .completed)
        revealMap(map)
        attach("map-pan-verified")
        map.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: 0.5)).doubleTap()
        attach("map-zoom")
    }

    func testGPSUnavailableAndManualConfirmationResetsOnEdit() throws {
        launchFreshDraft()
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
        launchFreshDraft()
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

    func testDraftSurvivesProcessRestart() throws {
        launchFreshDraft()
        enter("-12.5", in: "latitude_input")
        enter("130.25", in: "longitude_input")
        tap("confirm_location")
        element("draft_details_tab").tap()
        let description = element("draft_description")
        enterReportDescription("DEMO restart draft")
        element("draft_location_tab").tap()
        element("draft_details_tab").tap()
        tap("draft_observed_hour")
        waitForSaved()
        let observed = element("draft_observed_at").label
        app.terminate()
        app.launch()
        waitForSaved()
        reveal(element("latitude_input"))
        XCTAssertEqual(fieldValue(element("latitude_input")), "-12.5")
        reveal(element("longitude_input"))
        XCTAssertEqual(fieldValue(element("longitude_input")), "130.25")
        element("draft_details_tab").tap()
        reveal(description)
        XCTAssertEqual(fieldValue(description), "DEMO restart draft")
        reveal(element("draft_observed_at"))
        XCTAssertEqual(element("draft_observed_at").label, observed)
        reveal(element("draft_review_required"))
        XCTAssertTrue(element("draft_review_required").exists)
        attach("draft-restored")
    }

    @MainActor
    func testMobilePublicationRecoversAfterProcessRestart() async throws {
        let marker = try? await localResponse(port: 18080, path: "/__publication_probe")
        try XCTSkipUnless(marker == Data("animal-sos-mobile-publication".utf8), "Requires the isolated Docker publication probe")
        app.launchArguments.append("-AnimalSOSMapFailure")
        app.launch()
        waitForSaved()
        if element("auth_account_action").label == "Profile" {
            tap("auth_account_action")
            tap("auth_sign_out")
            waitForLabel("auth_account_action", containing: "Sign in", timeout: 15)
            waitForSaved()
        }
        resetDraft()
        waitForLabel("map_status", containing: "Map unavailable", timeout: 30)
        setPublicationPoint(latitude: "1")
        tap("draft_details_tab")
        let description = "DEMO mobile publication iOS"
        let descriptionField = element("draft_description")
        enterReportDescription(description)
        tap("draft_location_tab")
        tap("draft_details_tab")
        tap("draft_animal_type")
        tap("draft_animal_type_dog")
        tap("draft_situation")
        tap("draft_situation_injured")
        waitForSaved()

        let email = "demo-publication-ios-\(UUID().uuidString)@example.invalid"
        tap("auth_account_action")
        enter(email, in: "auth_email")
        tap("auth_send_code")
        XCTAssertTrue(element("auth_code").waitForExistence(timeout: 25))
        let code = try await publicationMailCode(email: email)
        enter(code, in: "auth_code")
        tap("auth_accept_documents")
        tap("auth_verify")
        reveal(element("draft_ugc_consent"))
        reveal(descriptionField)
        XCTAssertEqual(fieldValue(descriptionField), description)

        tap("draft_location_tab")
        setPublicationPoint(latitude: "1")
        tap("draft_details_tab")
        approveAndPublish()
        reveal(element("draft_outside_coverage"))
        XCTAssertFalse(element("owner_case_confirmation").exists)
        reveal(descriptionField)
        XCTAssertEqual(fieldValue(descriptionField), description)

        tap("draft_location_tab")
        setPublicationPoint(latitude: "0.005")
        tap("draft_details_tab")
        approveAndPublish()
        reveal(element("draft_retry_needed"))
        XCTAssertFalse(element("owner_case_confirmation").exists)

        app.terminate()
        app.launch()
        waitForSaved()
        tap("draft_details_tab")
        reveal(element("draft_retry_needed"))
        reveal(descriptionField)
        XCTAssertEqual(fieldValue(descriptionField), description)
        tapPublish()
        XCTAssertTrue(element("owner_case_confirmation").waitForExistence(timeout: 30))
        XCTAssertTrue(element("owner_case_detail").exists)
        tap("app_nav_mine")
        XCTAssertTrue(element("case_mine_list").waitForExistence(timeout: 20))
        tap("app_nav_nearby")
        reveal(element("case_nearby_list"))
        tap("case_regional_contacts_toggle")
        reveal(element("case_regional_contacts"))
    }

    private func setPublicationPoint(latitude: String) {
        enter(latitude, in: "latitude_input")
        enter("0.005", in: "longitude_input")
        XCTAssertEqual(Double(fieldValue(element("latitude_input"))), Double(latitude))
        XCTAssertEqual(Double(fieldValue(element("longitude_input"))), 0.005)
        tap("confirm_location")
        XCTAssertTrue(element("location_confirmed").waitForExistence(timeout: 10))
        waitForSaved()
    }

    private func approveAndPublish() {
        let form = element("draft_details")
        let publish = element("draft_publish")
        reveal(publish, inside: form)
        if !publish.isEnabled {
            let consent = element("draft_ugc_consent")
            reveal(consent, inside: form)
            consent.tap()
        }
        tapPublish()
    }

    private func tapPublish() {
        let publish = element("draft_publish")
        reveal(publish, inside: element("draft_details"))
        let enabled = XCTNSPredicateExpectation(predicate: NSPredicate(format: "enabled == true"), object: publish)
        XCTAssertEqual(XCTWaiter.wait(for: [enabled], timeout: 10), .completed)
        publish.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: 0.5)).tap()
    }

    private func publicationMailCode(email: String) async throws -> String {
        struct MailSearch: Decodable {
            struct Message: Decodable { let ID: String }
            let messages: [Message]?
        }
        struct MailMessage: Decodable { let Text: String }
        var components = URLComponents()
        components.path = "/api/v1/search"
        components.queryItems = [URLQueryItem(name: "query", value: "to:\(email)")]
        let query = try XCTUnwrap(components.string)
        for _ in 0..<30 {
            let search = try await localResponse(port: 18025, path: query)
            let messages = try JSONDecoder().decode(MailSearch.self, from: search).messages ?? []
            if let message = messages.first {
                let response = try await localResponse(port: 18025, path: "/api/v1/message/\(message.ID)")
                let body = try JSONDecoder().decode(MailMessage.self, from: response).Text
                let range = try XCTUnwrap(body.range(of: #"\b[0-9]{6}\b"#, options: .regularExpression))
                return String(body[range])
            }
            try await Task.sleep(for: .milliseconds(500))
        }
        throw URLError(.timedOut)
    }

    private func localResponse(port: Int, path: String) async throws -> Data {
        let url = try XCTUnwrap(URL(string: "http://localhost:\(port)\(path)"))
        let (data, response) = try await URLSession.shared.data(from: url)
        guard (response as? HTTPURLResponse)?.statusCode == 200 else { throw URLError(.badServerResponse) }
        return data
    }

    private func enterReportDescription(_ text: String) {
        let field = element("draft_description")
        reveal(field, inside: element("draft_details"))
        field.coordinate(withNormalizedOffset: CGVector(dx: 0.3, dy: 0.25)).tap()
        dismissKeyboardIntroduction()
        if !app.keyboards.firstMatch.waitForExistence(timeout: 4) {
            field.coordinate(withNormalizedOffset: CGVector(dx: 0.3, dy: 0.25)).tap()
        }
        field.typeText(text)
    }

    private func launchFreshDraft() {
        app.launch()
        waitForSaved()
        resetDraft()
    }

    private func resetDraft() {
        element("draft_details_tab").tap()
        let delete = element("draft_delete")
        reveal(delete, inside: element("draft_details"))
        delete.tap()
        XCTAssertTrue(element("draft_delete_confirm").waitForExistence(timeout: 8))
        element("draft_delete_confirm").tap()
        waitForSaved()
        element("draft_location_tab").tap()
    }

    private func waitForSaved() {
        XCTAssertTrue(element("draft_saved").waitForExistence(timeout: 15))
    }

    private func revealMap(_ map: XCUIElement) {
        for _ in 0..<8 {
            if map.exists && map.isHittable && map.frame.minY > 140 &&
                map.frame.maxY < app.frame.maxY - 20 { return }
            let start = app.coordinate(withNormalizedOffset: CGVector(dx: 0.98, dy: 0.4))
            let end = app.coordinate(withNormalizedOffset: CGVector(dx: 0.98, dy: 0.85))
            start.press(forDuration: 0.1, thenDragTo: end)
        }
        XCTAssertTrue(map.isHittable)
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

    private func reveal(_ target: XCUIElement, inside viewport: XCUIElement? = nil) {
        func visible() -> Bool {
            guard target.exists && target.isHittable else { return false }
            guard let viewport else { return true }
            return viewport.frame.insetBy(dx: 0, dy: 8).contains(target.frame)
        }
        // Scroll outside the map, first towards the bottom and then back to the top.
        // Compose may omit an off-screen node from the accessibility tree.
        for direction in [true, false] {
            for _ in 0..<8 {
                if visible() { return }
                let panel = element("auth_panel")
                let scrolling = ["draft_details", "location_picker", "case_nearby_list"]
                    .lazy.map { self.element($0) }.first { $0.exists }
                let surface: XCUIElement = panel.exists ? panel : (scrolling ?? app)
                let x = panel.exists ? 0.5 : 0.96
                let fromY = direction ? 0.83 : 0.34
                let toY = direction ? 0.34 : 0.83
                let from = surface.coordinate(withNormalizedOffset: CGVector(dx: x, dy: fromY))
                let to = surface.coordinate(withNormalizedOffset: CGVector(dx: x, dy: toY))
                from.press(forDuration: 0.1, thenDragTo: to)
            }
        }
        attach("unreachable-control")
        XCTAssertTrue(visible(), "Element is not reachable: \(target)")
    }

    private func tap(_ id: String) {
        let target = element(id)
        reveal(target)
        target.tap()
    }

    private func waitForCoordinate(_ field: XCUIElement) {
        let valid = NSPredicate { [self] _, _ in Double(fieldValue(field)) != nil }
        let expected = XCTNSPredicateExpectation(predicate: valid, object: field)
        XCTAssertEqual(XCTWaiter.wait(for: [expected], timeout: 10), .completed)
    }

    private func fieldValue(_ field: XCUIElement) -> String {
        (field.value as? String) ?? ""
    }

    private func enter(_ text: String, in id: String) {
        let field = element(id)
        reveal(field)
        field.tap()
        dismissKeyboardIntroduction()
        let existing = fieldValue(field)
        if !existing.isEmpty {
            field.typeText(String(repeating: XCUIKeyboardKey.delete.rawValue, count: existing.count))
        }
        field.typeText(text)
        dismissKeyboardIntroduction()
        let done = app.keyboards.buttons["Done"]
        if done.waitForExistence(timeout: 2) && done.isHittable {
            done.tap()
        } else {
            field.typeText("\n")
        }
    }

    private func dismissKeyboardIntroduction() {
        let label = app.staticTexts.containing(
            NSPredicate(format: "label BEGINSWITH %@", "Speed up your typing")
        ).firstMatch
        let button = app.buttons["Continue"].firstMatch
        if label.exists && button.exists && button.isHittable { button.tap() }
    }

    private func attach(_ name: String) {
        let attachment = XCTAttachment(screenshot: XCUIScreen.main.screenshot())
        attachment.name = name
        attachment.lifetime = .keepAlways
        add(attachment)
    }
}
