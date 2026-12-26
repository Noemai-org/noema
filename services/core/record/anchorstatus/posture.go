package anchorstatus

// Posture is what a tenant's anchoring status allows (REC-07, A2240; design A2090).
type Posture struct {
	ActAlone                            bool
	ConsequentialWriteNeedsConfirmation bool
	ReadsContinue                       bool
}

// PostureOf maps a status to its posture.
func PostureOf(st Status) Posture { return Posture{} }
