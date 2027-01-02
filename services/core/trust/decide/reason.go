package decide

import (
	"errors"
	"regexp"
)

// ReasonCode is a core code from the closed enum, or a pack code in the pack's namespace (PERD §23.3). The zero value is
// invalid, and the only constructors check the code.
type ReasonCode struct{ code string }

// ReasonModeNotSet is the core code of a write whose capability has no mode setting (A2285; REQ-TRU-017: a capability is inactive until it is explicitly enabled). The contract lists it since enums.v5. It is
// not MODE_NOT_ENABLED, which is about the deployment mode of a proposal (REQ-TRU-011).
const ReasonModeNotSet = "CAPABILITY_MODE_NOT_SET"

// ReasonCapabilityNotEnabled is the HANDOFF reason of a write whose capability the tenant has not enabled, read from the tenant's capability-mode record (A2410, ruling 14 of 31 Dec 2026). SecuritySignal
// is the reason of a proven attack on the principal, session, agent, channel, authority or evidence (A2381): REFUSE when proven, HOLD when unclear. Both exist from enums.v7, so a record that names
// one is a decision-record.v5.
const (
	ReasonCapabilityNotEnabled = "CAPABILITY_NOT_ENABLED"
	ReasonSecuritySignal       = "SECURITY_SIGNAL"
)

var coreCodes = map[string]bool{
	"PROHIBITED_CAPABILITY": true, "AMBIGUOUS_COUNTERPARTY": true, "DECLINED_BY_APPROVER": true, "POLICY_VERSION_MISMATCH": true,
	"INSUFFICIENT_EVIDENCE": true, "STALE_EVIDENCE": true, "INTENT_INVALID": true, "UNAUTHENTICATED": true, "WRITES_DISABLED": true,
	"OUT_OF_SCOPE": true, "NOT_AUTHORIZED": true, "NOT_FOUND_OR_NOT_AUTHORIZED": true, "PLAN_INVALID": true, "NO_PERMITTING_RULE": true,
	"RATE_LIMITED": true, "INTERNAL_ERROR": true, "MODE_NOT_ENABLED": true, "TARGET_FROZEN": true, "CLOCK_BREACHED_UNROUTED": true,
	"DISPATCH_BUDGET_EXHAUSTED": true, "NO_RUNNABLE_CAPABILITY": true, "MISSING_SLOT": true, "ROUNDS_EXHAUSTED": true, ReasonModeNotSet: true,
	"EVALUATION_FAILED": true, ReasonCapabilityNotEnabled: true, ReasonSecuritySignal: true,
}

var (
	packName   = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)
	packVertex = regexp.MustCompile(`^[a-z][a-z0-9]*$`)
	errReason  = errors.New("decide: invalid reason code")
)

// Core returns a core reason code, or an error when the code is not in the closed enum.
func Core(code string) (ReasonCode, error) {
	if !coreCodes[code] {
		return ReasonCode{}, errReason
	}
	return ReasonCode{code: code}, nil
}

// Pack returns a pack reason code "<vertical>.reason.<name>". The catalogue check (that the pack declares it) is made by
// packcheck when the pack loads; here the form and the namespace are enforced.
func Pack(vertical, code string) (ReasonCode, error) {
	prefix := vertical + ".reason."
	if !packVertex.MatchString(vertical) || len(code) <= len(prefix) || code[:len(prefix)] != prefix || !packName.MatchString(code[len(prefix):]) {
		return ReasonCode{}, errReason
	}
	return ReasonCode{code: code}, nil
}

// String is the code as written in a Decision Record.
func (r ReasonCode) String() string { return r.code }

// IsZero reports whether the code was never constructed.
func (r ReasonCode) IsZero() bool { return r.code == "" }

func checkReasons(rs []ReasonCode) error {
	for _, r := range rs {
		if r.IsZero() {
			return errReason
		}
	}
	return nil
}
