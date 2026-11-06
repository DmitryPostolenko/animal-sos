package animalsos.support

// Support stays disabled until the catalog, backend ledger and store gates exist.
enum class SupportBillingAvailability {
    Disabled,
}

interface SupportBilling {
    fun availability(): SupportBillingAvailability
}
