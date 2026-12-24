package connector_test

// EXE-18 (A1880 as corrected by A1889, A1890, A1872; REQ-EXE-010, REQ-OPS-006; INV-03, INV-34; SYNTHETIC): a handoff dispatches without the tier rule only on the word of the signed record of
// its own connector and command. The record states two things: every safety check passed, and an independent verification is not among the missing guarantees.

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/execution/connector"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
)

const (
	noIndependent = contracts.ConnectorQualificationRecordV1MissingGuaranteesItemNOINDEPENDENTVERIFICATION
	noAbsence     = contracts.ConnectorQualificationRecordV1MissingGuaranteesItemNOAUTHORITATIVEABSENCE
)

func truth(b bool) *bool { return &b }

// handoffRec is the record of a target with no dedup window: tier C, which the tier rule never dispatches.
func handoffRec(passed *bool, missing ...g) *contracts.ConnectorQualificationRecordV1 {
	r := checkRec(contracts.ConnectorQualificationRecordV1TierC, append([]g{noDedup}, missing...)...)
	r.SchemaVersion, r.Command, r.SafetyChecksPassed = "1.2", connector.HandoffCommand, passed
	return r
}

func readRec(t *testing.T, r *contracts.ConnectorQualificationRecordV1) *connector.Qualification {
	t.Helper()
	q, err := connector.FromRecord(r, r.ConnectorId, r.Command)
	if err != nil {
		t.Fatalf("the record was refused: %v", err)
	}
	return q
}

func TestAHandoffDispatchesOnlyOnBothStatementsOfTheRecord(t *testing.T) { // A1889
	old := handoffRec(nil)
	old.SchemaVersion = "1.0"
	attested := handoffRec(truth(true))
	attested.Attestations = checkAttested("2026-12-05T10:00:00Z", "2026-12-05T08:30:00Z").Attestations
	work := connector.ActionWorkOrder
	for name, tc := range map[string]struct {
		r    *contracts.ConnectorQualificationRecordV1
		want connector.Verdict
	}{
		"every safety check passed, verified independently": {handoffRec(truth(true)), connector.Verdict{Action: connector.ActionDispatch}},
		"passed, and absence cannot be proven":              {handoffRec(truth(true), noAbsence), connector.Verdict{Action: connector.ActionDispatch}},
		"passed, with no independent verification":          {handoffRec(truth(true), noIndependent), connector.Verdict{Action: work, Reason: connector.ReasonHandoffUnqualified}},
		"a safety check failed":                             {handoffRec(truth(false)), connector.Verdict{Action: work, Reason: connector.ReasonHandoffUnqualified}},
		"a 1.2 record that does not say":                    {handoffRec(nil), connector.Verdict{Action: work, Reason: connector.ReasonHandoffUnqualified}},
		"a 1.0 record":                                      {old, connector.Verdict{Action: work, Reason: connector.ReasonHandoffUnqualified}},
		"passed, on an attestation that has lapsed (A1041)": {attested, connector.Verdict{Action: work, Reason: connector.ReasonExpired}},
	} {
		if v := connector.GateHandoff(readRec(t, tc.r), checkNow); v != tc.want {
			t.Errorf("%s: got %+v, want %+v", name, v, tc.want)
		}
	}
	if v := connector.GateHandoff(nil, checkNow); v != (connector.Verdict{Action: work, Reason: connector.ReasonMissing}) {
		t.Errorf("no record: got %+v", v)
	}
	if v := connector.GateHandoff(&connector.Qualification{Tier: connector.TierA, ExpiresAt: checkNow.Add(time.Hour)}, checkNow); v.Action != work {
		t.Errorf("a tier alone, A included, is not a handoff qualification: %+v", v)
	}
	q := readRec(t, handoffRec(truth(true)))
	if v := connector.GateHandoff(q, q.ExpiresAt); v != (connector.Verdict{Action: work, Reason: connector.ReasonExpired}) {
		t.Errorf("a record that ends this instant: got %+v", v)
	}
}

func TestTheSafetyStatementNeverChangesTheTierRule(t *testing.T) { // INV-34, A884: every other write keeps its tier
	q := readRec(t, handoffRec(truth(true)))
	for _, need := range []connector.Need{connector.NeedAutonomous, connector.NeedApproved} {
		if v := connector.Gate(need, q, checkNow); v != (connector.Verdict{Action: connector.ActionWorkOrder, Reason: connector.ReasonTierC}) {
			t.Errorf("%s: a tier C command with the statement: got %+v", need, v)
		}
	}
	failed := checkRec(contracts.ConnectorQualificationRecordV1TierA)
	failed.SchemaVersion, failed.SafetyChecksPassed = "1.2", truth(false)
	if q := readRec(t, failed); q.Tier != connector.TierC {
		t.Errorf("a record that says a safety check failed reads as tier %s, want C", q.Tier)
	}
}

func TestAnOlderRecordCannotCarryTheStatement(t *testing.T) { // A1889: a 1.0 or 1.1 record is never read as true
	for _, version := range []string{"1.0", "1.1", "1.3", ""} {
		for _, value := range []bool{true, false} {
			r := handoffRec(truth(value))
			r.SchemaVersion = contracts.CommonV1SchemaVersion(version)
			if q, err := connector.FromRecord(r, r.ConnectorId, r.Command); q != nil || !errors.Is(err, connector.ErrRecord) {
				t.Errorf("version %q, %v: got %+v %v, want the record refused", version, value, q, err)
			}
			if err := connector.Check(r, checkNow); !errors.Is(err, connector.ErrInconsistent) {
				t.Errorf("version %q, %v: Check says %v, want it refused before signing", version, value, err)
			}
		}
	}
}

func TestCheckRefusesToSignAnInconsistentSafetyStatement(t *testing.T) { // INV-34, A1889
	for name, r := range map[string]*contracts.ConnectorQualificationRecordV1{
		"tier C, every safety check passed": handoffRec(truth(true)),
		"tier C, a safety check failed":     handoffRec(truth(false)),
		"tier C, 1.2, no statement":         handoffRec(nil),
	} {
		if err := connector.Check(r, checkNow); err != nil {
			t.Errorf("%s: refused: %v", name, err)
		}
	}
	for _, tier := range []contracts.ConnectorQualificationRecordV1Tier{contracts.ConnectorQualificationRecordV1TierA, contracts.ConnectorQualificationRecordV1TierB} {
		r := checkRec(tier)
		r.SchemaVersion, r.SafetyChecksPassed = "1.2", truth(true)
		if err := connector.Check(r, checkNow); err != nil {
			t.Errorf("tier %s with every safety check passed: refused: %v", tier, err)
		}
		r.SafetyChecksPassed = truth(false)
		if err := connector.Check(r, checkNow); !errors.Is(err, connector.ErrInconsistent) {
			t.Errorf("tier %s although a safety check failed: %v, want it refused", tier, err)
		}
	}
	attested := checkAttested("2026-12-05T10:00:00Z", "2026-12-05T09:30:00Z")
	attested.SchemaVersion, attested.SafetyChecksPassed = "1.2", truth(true)
	if err := connector.Check(attested, checkNow); err != nil {
		t.Errorf("an attested 1.2 record: refused: %v", err)
	}
}

func TestTheRecordSaysWhetherAbsenceCanBeProven(t *testing.T) { // A1872, A1900: where it cannot, "not found" is not proof
	provable := readRec(t, handoffRec(truth(true)))
	if !provable.ProvesAbsence(checkNow) {
		t.Error("a current record without NO_AUTHORITATIVE_ABSENCE can prove absence")
	}
	if provable.ProvesAbsence(provable.ExpiresAt) {
		t.Error("an expired record proves nothing")
	}
	if readRec(t, handoffRec(truth(true), noAbsence)).ProvesAbsence(checkNow) {
		t.Error("NO_AUTHORITATIVE_ABSENCE is missing, yet absence reads as proven")
	}
	if (*connector.Qualification)(nil).ProvesAbsence(checkNow) || (&connector.Qualification{Tier: connector.TierA, ExpiresAt: checkNow.Add(time.Hour)}).ProvesAbsence(checkNow) {
		t.Error("no record, or one that does not say, proves nothing")
	}
}

func TestTheStatementIsInsideTheSignature(t *testing.T) { // A1889, A1024: changing, removing or adding it breaks the signature
	s, v := signerAndVerifier(t)
	seal := func(passed *bool) string {
		raw, err := s.Seal(*handoffRec(passed))
		if err != nil {
			t.Fatal(err)
		}
		return string(raw)
	}
	yes, no, silent := seal(truth(true)), seal(truth(false)), seal(nil)
	q, err := connector.FromSigned(v, []byte(yes), "x-conn", connector.HandoffCommand)
	if err != nil || connector.GateHandoff(q, checkNow).Action != connector.ActionDispatch {
		t.Fatalf("the signed record: %+v %v", q, err)
	}
	edit := func(raw, from, to string) string {
		if !strings.Contains(raw, from) {
			t.Fatalf("the record has no %s", from)
		}
		return strings.Replace(raw, from, to, 1)
	}
	for name, raw := range map[string]string{
		"failed turned into passed":      edit(no, `"safety_checks_passed":false`, `"safety_checks_passed":true`),
		"passed turned into failed":      edit(yes, `"safety_checks_passed":true`, `"safety_checks_passed":false`),
		"the statement removed":          edit(yes, `"safety_checks_passed":true,`, ``),
		"the statement added":            edit(silent, `"schema_version"`, `"safety_checks_passed":true,"schema_version"`),
		"a missing guarantee taken away": edit(yes, `"NO_DEDUP_WINDOW"`, ``),
	} {
		if q, err := connector.FromSigned(v, []byte(raw), "x-conn", connector.HandoffCommand); q != nil || !errors.Is(err, connector.ErrUnsigned) {
			t.Errorf("%s: got %+v %v, want the signature to fail", name, q, err)
		}
	}
	if q, err := connector.FromSigned(v, []byte(yes), "x-conn", "x.other"); q != nil || err == nil {
		t.Errorf("the statement of one command served another: %+v", q)
	}
}
