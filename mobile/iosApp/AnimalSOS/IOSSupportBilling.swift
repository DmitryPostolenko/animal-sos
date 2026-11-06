import ComposeApp
import Foundation
import StoreKit

final class IOSSupportBilling: NSObject, SupportBilling {
    func availability() -> SupportBillingAvailability {
        .disabled
    }
}
