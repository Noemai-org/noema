package store

// SYNTHETIC probe: one command of mock_ledger that every generic test uses.
const (
	probeCommand = "fin.cap.reverse_failed_debit"
	probeSubject = "ENT-1001"
	probeSlot    = "fin.debit:ENT-1001"
)

func probeParams(subject string) map[string]any {
	return map[string]any{"subject": subject, "amount_minor": 125000}
}
