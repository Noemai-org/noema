package main

// The Outcome verifier's reader of complaint references (EXE-05; REQ-VER-001, REQ-VER-002; INV-04, INV-14): which capability's bound outcome reads that entity is a setting, as for the case and
// the evidence readers, and the entity itself comes from the pack. The core names neither.

import (
	"log/slog"

	"github.com/Noemai-org/noema/services/core/evidence/caseread"
	outcomeverifier "github.com/Noemai-org/noema/services/core/outcome/verifier"
)

// EnvVerifierComplaintCapability names the capability whose bound outcome reads the complaint entity. It has no default. Unlike the other two capability settings a stack may leave it out: the
// entity then has no reader, the start says so, and a verification of that outcome is refused, never guessed.
const EnvVerifierComplaintCapability = "NOEMA_VERIFIER_COMPLAINT_CAPABILITY"

// complaintSetting checks the setting against every served pack: one that names a capability no served pack binds is ErrTargetEntity. An unset one is a warning at start.
func (s *servedOutcomes) complaintSetting(capability string, log *slog.Logger) error {
	if capability == "" {
		if log != nil {
			log.Warn("outcome verifier: no reader for complaint references, so a write of one cannot be verified", "setting", EnvVerifierComplaintCapability)
		}
		return nil
	}
	for _, o := range s.packs {
		if _, bound := o.bindings[capability]; bound {
			return nil
		}
	}
	return ErrTargetEntity
}

// withComplaints is targets with the complaint reader added for the one entity the capability's bound outcome reads. A pack that does not bind the capability keeps its targets; an outcome that
// reads no single entity, or an entity that already has a reader, is refused: a reader is never replaced (INV-14).
func (o *packOutcomes) withComplaints(targets map[string]outcomeverifier.TargetReader, capability string, records caseread.Lists) (map[string]outcomeverifier.TargetReader, error) {
	if _, bound := o.bindings[capability]; !bound {
		return targets, nil
	}
	entity, err := o.targetEntityOf(capability)
	if err != nil {
		return nil, err
	}
	if _, taken := targets[entity]; taken {
		return nil, ErrTargetEntity
	}
	out := make(map[string]outcomeverifier.TargetReader, len(targets)+1)
	for e, r := range targets {
		out[e] = r
	}
	out[entity] = caseread.ComplaintReader{Records: records}
	return out, nil
}
