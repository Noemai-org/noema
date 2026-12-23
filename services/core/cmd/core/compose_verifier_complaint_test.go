package main

// EXE-05 (REQ-VER-001, REQ-VER-002; INV-04, INV-14, AGENT-13): the composition serves the entity the complaint capability's bound outcome reads with the complaint reader. The capability is a
// setting and the entity is the pack's; the core names neither. Identifiers are SYNTHETIC.

import (
	"bytes"
	"errors"
	"log/slog"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/evidence/caseread"
	outcomeverifier "github.com/Noemai-org/noema/services/core/outcome/verifier"
)

func TestTheComplaintCapabilitysEntityIsServedByTheComplaintReaderAndNoOtherIsReplaced(t *testing.T) {
	o, err := newPackOutcomes(wpPackBytes(t))
	if err != nil {
		t.Fatal(err)
	}
	complaint := firstPackID("cap.log_complaint_reference")
	entity, err := o.targetEntityOf(complaint)
	if err != nil {
		t.Fatal(err)
	}
	given := map[string]outcomeverifier.TargetReader{"case": stubTarget{}}
	got, err := o.withComplaints(given, complaint, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := got[entity].(caseread.ComplaintReader); !ok || len(got) != 2 {
		t.Fatalf("readers %v; want the complaint reader for %q beside the given one", got, entity)
	}
	if _, kept := got["case"].(stubTarget); !kept || len(given) != 1 {
		t.Fatalf("the given readers were changed: got %v, given %v", got, given)
	}
	// Unset, or bound by another pack: the targets stay as they are.
	for _, c := range []string{"", firstPackID("cap.not_bound")} {
		if same, err := o.withComplaints(given, c, nil); err != nil || len(same) != 1 {
			t.Errorf("capability %q: %v, %v; want the given readers", c, same, err)
		}
	}
	// An entity that has a reader keeps it, and an outcome that reads several entities names none.
	if _, err := o.withComplaints(got, complaint, nil); !errors.Is(err, ErrTargetEntity) {
		t.Errorf("a second reader for %q gave %v; want ErrTargetEntity", entity, err)
	}
	o.entities[complaint] = []string{entity, "case"}
	if _, err := o.withComplaints(nil, complaint, nil); !errors.Is(err, ErrTargetEntity) {
		t.Errorf("an outcome that reads two entities gave %v; want ErrTargetEntity", err)
	}
}

// The whole composition: with the setting the verifier is built; a capability no served pack binds, or one whose entity the case reader already serves, builds nothing; without it the start says
// in fixed text which entity setting is missing, and the verifier is built as before.
func TestTheComplaintSettingIsAppliedByTheComposedVerifierOrRefused(t *testing.T) {
	build := func(capability string) (string, bool, error) {
		var log bytes.Buffer
		in := vIn(t, "ten_aa")
		in.Log = slog.New(slog.NewTextHandler(&log, nil))
		s, gaps, err := completeVerifierSeam(vOver(vEnv(t, nil), EnvVerifierComplaintCapability, capability), in, writePathSeams{})
		if len(gaps) != 0 {
			t.Fatalf("gaps %v", gaps)
		}
		return log.String(), s.Verifier != nil, err
	}
	if log, built, err := build(firstPackID("cap.log_complaint_reference")); err != nil || !built || strings.Contains(log, EnvVerifierComplaintCapability) {
		t.Errorf("the bound capability: built %v, err %v, log %q", built, err, log)
	}
	for _, c := range []string{firstPackID("cap.not_bound"), firstPackID("cap.create_escalation_case"), firstPackID("cap.record_investigation_evidence")} {
		if _, built, err := build(c); !errors.Is(err, ErrTargetEntity) || built {
			t.Errorf("capability %q: built %v, err %v; want ErrTargetEntity and nothing built", c, built, err)
		}
	}
	if log, built, err := build(""); err != nil || !built || strings.Count(log, EnvVerifierComplaintCapability) != 1 {
		t.Errorf("unset: built %v, err %v, log %q; want the verifier and one line that names the setting", built, err, log)
	}
}
