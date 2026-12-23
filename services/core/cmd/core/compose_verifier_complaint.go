package main

// The Outcome verifier's reader of complaint references (EXE-05; REQ-VER-001, REQ-VER-002; INV-04, INV-14): which capability's bound outcome reads that entity is a setting, as for the case and
// the evidence readers, and the entity itself comes from the pack. The core names neither.

import (
	"github.com/Noemai-org/noema/services/core/evidence/caseread"
	outcomeverifier "github.com/Noemai-org/noema/services/core/outcome/verifier"
)

// EnvVerifierComplaintCapability names the capability whose bound outcome reads the complaint entity. It has no default. Unlike the other two capability settings a stack may leave it out: the
// entity then has no reader, the start says so, and a verification of that outcome is refused, never guessed.
const EnvVerifierComplaintCapability = "NOEMA_VERIFIER_COMPLAINT_CAPABILITY"

// withComplaints is not built yet: no reader is added.
func (o *packOutcomes) withComplaints(targets map[string]outcomeverifier.TargetReader, _ string, _ caseread.Lists) (map[string]outcomeverifier.TargetReader, error) {
	return targets, nil
}
