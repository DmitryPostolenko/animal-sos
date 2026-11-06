package dev.animalsos.spike.support

import animalsos.support.SupportBilling
import animalsos.support.SupportBillingAvailability

internal class AndroidSupportBilling : SupportBilling {
    // Keep client creation and store access out of the disabled path.
    override fun availability(): SupportBillingAvailability = SupportBillingAvailability.Disabled
}
