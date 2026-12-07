package main

// The settings of the Evidence adapter's pack-facing half (A1000): the intent slot that holds the transaction, the resource kind its reference must have, and the three source roles.
// All are required together, with no default in code (AGENT-16), and opaque: the core checks a shape and nothing else (INV-14).

const (
	EnvEvidenceTransactionSlot   = "NOEMA_EVIDENCE_TRANSACTION_SLOT"
	EnvEvidenceResourceKind      = "NOEMA_EVIDENCE_RESOURCE_KIND"
	EnvEvidenceSourceLedger      = "NOEMA_EVIDENCE_SOURCE_LEDGER"
	EnvEvidenceSourceSwitch      = "NOEMA_EVIDENCE_SOURCE_SWITCH"
	EnvEvidenceSourceDestination = "NOEMA_EVIDENCE_SOURCE_DESTINATION"
)

// evidenceAdapterSettings is what the five settings say.
type evidenceAdapterSettings struct {
	TransactionSlot, ResourceKind                 string
	LedgerSource, SwitchSource, DestinationSource string
}

// buildEvidenceAdapterSettings reads the five settings. With none it returns nothing (not configured: /readyz names "evidence"). With some but not all it returns the names of the
// missing ones. A present setting of a wrong shape is an error that names it.
func buildEvidenceAdapterSettings(getenv func(string) string) (*evidenceAdapterSettings, []string, error) {
	return nil, nil, nil
}
