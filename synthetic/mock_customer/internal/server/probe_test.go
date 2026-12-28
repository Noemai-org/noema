package server

// SYNTHETIC probe: one command of mock_customer that every generic test uses.
const (
	probeCommand      = "acct.cap.update_contact_channel"
	probeSubject      = "CUS-2001"
	probeSlot         = "acct.contact:CUS-2001:email"
	probeRef          = "acct.customer:CUS-2001"
	probeCommandCount = 1
)

func probeParams(subject string) map[string]any {
	return map[string]any{"subject": subject, "channel": "email", "value": "verified.one@example.invalid"}
}
