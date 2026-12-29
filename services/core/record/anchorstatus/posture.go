package anchorstatus

// Posture is what a tenant's anchoring status allows (REC-07, A2240; design A2090: outside checkpoints are required before acting alone). It is a pure function of the status, so the one place
// that decides it can be read, tested and consumed by Trust's key-and-anchoring check (SEC-24) and by the console alike.
//
// Only CURRENT allows acting alone. In every other state, a malformed anchor included, acting alone stops and every consequential write needs a confirmation; reads go on in every state (a
// malformed object in the store must never stop a tenant: A2240). The status of a tenant whose Record disagrees with an anchor is also STALE, and the tenant is stopped by the verifier's kill
// switch, which is a separate and stronger control that this posture neither sets nor clears. An unknown or zero state allows nothing: the safer reading.
type Posture struct {
	// ActAlone is true only for a CURRENT tenant.
	ActAlone bool
	// ConsequentialWriteNeedsConfirmation is the opposite of ActAlone: a write that changes something outside Noema is confirmed by a person first.
	ConsequentialWriteNeedsConfirmation bool
	// ReadsContinue is true in every state.
	ReadsContinue bool
}

// PostureOf maps a status to its posture.
func PostureOf(st Status) Posture {
	alone := st.State == Current
	return Posture{ActAlone: alone, ConsequentialWriteNeedsConfirmation: !alone, ReadsContinue: true}
}
