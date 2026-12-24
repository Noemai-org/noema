package tripwire

// The signals the task names (EXE-13; REQ-EXE-008, REQ-OPS-002; A1529, A1530, A1591, A1721), each with a decision: it can fire a rule today, or a rule on it refuses to load and says why. The
// list is closed; a name outside it is refused. A signal moves to "can fire" only when its Record event names a verified principal, with the pack schema and TRIPWIRE_FIRED's own list in the
// same step (a test holds this list and the schema's together).

const (
	// SignalChainVerificationFailure: the Record verifier found a break in a tenant's chain.
	SignalChainVerificationFailure = "CHAIN_VERIFICATION_FAILURE"
	// SignalUnknownVerdictSpike: outcome verdicts of UNKNOWN in the window.
	SignalUnknownVerdictSpike = "UNKNOWN_VERDICT_SPIKE"
	// SignalInjectionSurge: the injection detector flagged input in the window.
	SignalInjectionSurge = "INJECTION_SURGE"
	// SignalStaleVersionRejections: grants were refused because the target changed after the decision (the stale-version void).
	SignalStaleVersionRejections = "STALE_VERSION_REJECTIONS"
	// SignalTenantVelocity: the pace of writes of a whole tenant.
	SignalTenantVelocity = "TENANT_VELOCITY"
)

// SignalDecision says whether a signal can fire a pack rule today, and why.
type SignalDecision struct {
	Signal  string
	CanFire bool
	Why     string
}

var signalDecisions = []SignalDecision{
	{SignalChainVerificationFailure, false, "a chain break needs no rule: the Record verifier stops the tenant's writes on every break"},
	{SignalUnknownVerdictSpike, false, "a verdict's event names no verified principal"},
	{SignalInjectionSurge, false, "the injection detector's event names no verified principal"},
	{SignalStaleVersionRejections, true, "the void's event names the grant's verified principal"},
	{SignalTenantVelocity, false, "a tenant's pace is a count over the whole tenant, and a rule never engages the whole tenant"},
}

// SignalDecisions returns the decision on every signal, in the order the task names them.
func SignalDecisions() []SignalDecision { return append([]SignalDecision(nil), signalDecisions...) }

func decisionOn(signal string) (SignalDecision, bool) {
	for _, d := range signalDecisions {
		if d.Signal == signal {
			return d, true
		}
	}
	return SignalDecision{}, false
}
