package verifier_test

import (
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/outcome/verifier"
)

// EXE-05 (REQ-VER-001, REQ-VER-002; A740; INV-04, INV-19, INV-21): an outcome whose predicate compares the resolution epoch is decided. The binding carries the epoch as text and the pack types
// it Integer, so the verifier must read the text as a number, in its canonical form only. The records are scripted; the real target is in adapters/outcome_e2e. SYNTHETIC data only.

var complaintOutcome = strings.TrimSuffix(caseOK, "case_opened") + "complaint_logged"

func aComplaint(mutate ...func(*verifier.TargetRecord)) verifier.TargetRecord {
	c := verifier.TargetRecord{ID: "cmp_1", TenantID: tenant, PrincipalID: princ, IdempotencyKey: key, SubjectRef: subject, Epoch: 1}
	for _, m := range mutate {
		m(&c)
	}
	return c
}

func complaintWorld(t *testing.T, epoch string, byKey, bySubject step) *world {
	t.Helper()
	w := newWorld(t)
	def := w.pack.Definitions[complaintOutcome]
	w.req = verifier.Request{TenantID: tenant, ReceiptID: rcpt, VerificationID: "vrf_cm", TransactionRef: subject, QueryableByKey: true,
		Bindings:   map[string]string{"subject_resource": subject, "logical_resolution_epoch": epoch},
		Definition: verifier.Definition{OutcomeID: def.OutcomeID, SuccessPredicate: def.SuccessPredicate, SettleWindowSeconds: def.SettleWindowSecs}}
	cfg := w.config()
	cfg.Targets = map[string]verifier.TargetReader{targetEntity: w.read, "complaint_ref": &reader{byKey: []step{byKey}, byTx: []step{bySubject}}}
	v, err := verifier.New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	w.v = v
	return w
}

func TestAnOutcomeThatComparesTheEpochIsDecided(t *testing.T) {
	second := aComplaint(func(c *verifier.TargetRecord) { c.ID, c.IdempotencyKey = "cmp_2", "idk_other" })
	epoch2 := func(c *verifier.TargetRecord) { c.Epoch = 2 }
	otherEpoch := aComplaint(func(c *verifier.TargetRecord) { c.ID, c.IdempotencyKey, c.Epoch = "cmp_2", "idk_other", 2 })
	for name, tc := range map[string]struct {
		byKey, bySubject step
		verdict          verifier.Verdict
		reason           verifier.Reason
	}{
		"one complaint of this epoch":              {complete(aComplaint()), complete(aComplaint()), verifier.Achieved, verifier.ReasonPredicateTrue},
		"another epoch's complaint does not count": {complete(aComplaint()), complete(aComplaint(), otherEpoch), verifier.Achieved, verifier.ReasonPredicateTrue},
		"none":                             {complete(), complete(), verifier.NotAchieved, verifier.ReasonVerifiedAbsent},
		"only another epoch's":             {complete(), complete(otherEpoch), verifier.NotAchieved, verifier.ReasonVerifiedAbsent},
		"ours is of another epoch":         {complete(aComplaint(epoch2)), complete(aComplaint(epoch2)), verifier.NotAchieved, verifier.ReasonPredicateFalse},
		"two of this epoch":                {complete(aComplaint()), complete(aComplaint(), second), verifier.NotAchieved, verifier.ReasonPredicateFalse},
		"one, but not through our own key": {complete(), complete(second), verifier.Unknown, verifier.ReasonInconsistent},
	} {
		t.Run(name, func(t *testing.T) {
			res, _ := complaintWorld(t, "1", tc.byKey, tc.bySubject).decided(t)
			want(t, res, tc.verdict, tc.reason)
		})
	}
}

// INV-19: text that is not a number's canonical form is never read as one, nor as zero: the verdict is UNKNOWN whatever the records say.
func TestAnEpochThatIsNotACanonicalNumberIsNeverGuessed(t *testing.T) {
	for _, epoch := range []string{"", "01", "+1", "-1", " 1", "1 ", "1.0", "1e0", "one", "0x1", "9007199254740992", "18446744073709551617"} {
		t.Run("epoch "+epoch, func(t *testing.T) {
			zero := func(c *verifier.TargetRecord) { c.Epoch = 0 }
			for _, rec := range []verifier.TargetRecord{aComplaint(), aComplaint(zero)} {
				res, _ := complaintWorld(t, epoch, complete(rec), complete(rec)).decided(t)
				want(t, res, verifier.Unknown, verifier.ReasonInconsistent)
			}
		})
	}
}
