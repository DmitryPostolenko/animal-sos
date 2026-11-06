@testable import AnimalSOS
import ComposeApp
import StoreKit
import StoreKitTest
import UIKit
import XCTest

final class BillingFoundationTests: XCTestCase {
    private let fixtureName = "DEMOSupport"

    @MainActor
    func testSupportIsDisabledAndAppDoesNotBundleDemoCatalog() async throws {
        XCTAssertNil(Bundle.main.url(forResource: fixtureName, withExtension: "storekit"))

        let delegate = try XCTUnwrap(UIApplication.shared.delegate as? AppDelegate)
        XCTAssertEqual(delegate.supportBilling.availability(), .disabled)
    }

    func testLocalDemoCatalogAndUnfinishedTransaction() async throws {
        guard ProcessInfo.processInfo.environment["ANIMAL_SOS_STOREKIT_PROBE"] == "1" else {
            throw XCTSkip("Run the AnimalSOSStoreKit scheme to opt into the local StoreKit probe.")
        }
        guard #available(iOS 17, *) else {
            XCTFail("The StoreKitTest purchase API requires iOS 17 or later.")
            return
        }

        let configuration = try XCTUnwrap(
            Bundle(for: Self.self).url(forResource: fixtureName, withExtension: "storekit")
        )
        let session = try SKTestSession(contentsOf: configuration)
        session.resetToDefaultState()
        session.clearTransactions()
        session.disableDialogs = true
        defer {
            session.clearTransactions()
            session.resetToDefaultState()
        }

        guard session.disableDialogs else {
            XCTFail("StoreKitTest did not activate the local session.")
            return
        }

        let productID = "dev.animalsos.demo.support.local"
        let purchase = try await session.buyProduct(identifier: productID)
        guard purchase.environment == .xcode else {
            XCTFail("StoreKitTest did not return a local Xcode transaction.")
            return
        }

        let products = try await Product.products(for: [productID])
        XCTAssertEqual(products.map(\.id), [productID])
        let product = try XCTUnwrap(products.first)
        XCTAssertEqual(product.type, .consumable)
        XCTAssertEqual(product.price, Decimal(99) / 100)

        for await result in Transaction.unfinished {
            guard case .verified(let transaction) = result, transaction.id == purchase.id else {
                continue
            }

            XCTAssertEqual(transaction.productID, productID)
            XCTAssertEqual(transaction.productType, .consumable)
            XCTAssertEqual(transaction.environment, .xcode)
            await transaction.finish()
            return
        }
        XCTFail("The local DEMO purchase was missing from verified unfinished transactions.")
    }
}
