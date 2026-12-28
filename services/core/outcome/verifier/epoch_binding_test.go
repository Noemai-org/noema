package verifier_test

import (
	"encoding/json"
	"os"
	"regexp"
	"testing"

	"github.com/Noemai-org/noema/services/core/outcome/verifier"
)

// EXE-05 (REQ-VER-001, REQ-VER-002; A740; INV-04, INV-19, INV-21): an outcome whose predicate compares the resolution epoch is decided. The binding carries the epoch as text and the pack types
// it Integer, so the verifier must read the text as a number, in its canonical form only. The records are scripted; the real target is in adapters/outcome_e2e. SYNTHETIC data only.

// loggedReference is the outcome the pack binds to its LOG_REFERENCE capability and the entity that outcome reads, both read from the pack (A1949): this file names neither.
func loggedReference(t *testing.T) (outcomeID, entity string) {
	t.Helper()
	raw, err := os.ReadFile("../../../../packs/fixtures/workitems/fintech_v1.json")
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Archetypes []struct {
			Capability string `json:"capability_id"`
			Archetype  string `json:"archetype"`
		} `json:"archetype_bindings"`
		Bindings []struct {
			Capability string `json:"capability_id"`
			Outcome    string `json:"outcome_id"`
		} `json:"outcome_bindings"`
		Outcomes []struct {
			ID        string `json:"outcome_id"`
			Predicate string `json:"success_predicate"`
		} `json:"outcome_definitions"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	for _, a := range doc.Archetypes {
		for _, b := range doc.Bindings {
			for _, o := range doc.Outcomes {
				if a.Archetype == "LOG_REFERENCE" && b.Capability == a.Capability && o.ID == b.Outcome {
					if m := regexp.MustCompile(`\b([a-z_]+) where\b`).FindStringSubmatch(o.Predicate); m != nil {
						return o.ID, m[1]
					}
				}
			}
		}
	}
	t.Fatal("the pack binds no LOG_REFERENCE capability to an outcome that reads an entity")
	return "", ""
}

func aReference(mutate ...func(*verifier.TargetRecord)) verifier.TargetRecord {
	c := verifier.TargetRecord{ID: "ref_1", TenantID: tenant, PrincipalID: princ, IdempotencyKey: key, SubjectRef: subject, Epoch: 1}
	for _, m := range mutate {
		m(&c)
	}
	return c
}

func referenceWorld(t *testing.T, epoch string, byKey, bySubject step) *world {
	t.Helper()
	w := newWorld(t)
	outcomeID, entity := loggedReference(t)
	def := w.pack.Definitions[outcomeID]
	w.req = verifier.Request{TenantID: tenant, ReceiptID: rcpt, VerificationID: "vrf_rf", TransactionRef: subject, QueryableByKey: true,
		Bindings:   map[string]string{"subject_resource": subject, "logical_resolution_epoch": epoch},
		Definition: verifier.Definition{OutcomeID: def.OutcomeID, SuccessPredicate: def.SuccessPredicate, SettleWindowSeconds: def.SettleWindowSecs}}
	cfg := w.config()
	cfg.Targets = map[string]verifier.TargetReader{targetEntity: w.read, entity: &reader{byKey: []step{byKey}, byTx: []step{bySubject}}}
	v, err := verifier.New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	w.v = v
	return w
}

func TestAnOutcomeThatComparesTheEpochIsDecided(t *testing.T) {
	second := aReference(func(c *verifier.TargetRecord) { c.ID, c.IdempotencyKey = "ref_2", "idk_other" })
	epoch2 := func(c *verifier.TargetRecord) { c.Epoch = 2 }
	otherEpoch := aReference(func(c *verifier.TargetRecord) { c.ID, c.IdempotencyKey, c.Epoch = "ref_2", "idk_other", 2 })
	for name, tc := range map[string]struct {
		byKey, bySubject step
		verdict          verifier.Verdict
		reason           verifier.Reason
	}{
		"one reference of this epoch":              {complete(aReference()), complete(aReference()), verifier.Achieved, verifier.ReasonPredicateTrue},
		"another epoch's reference does not count": {complete(aReference()), complete(aReference(), otherEpoch), verifier.Achieved, verifier.ReasonPredicateTrue},
		"none":                             {complete(), complete(), verifier.NotAchieved, verifier.ReasonVerifiedAbsent},
		"only another epoch's":             {complete(), complete(otherEpoch), verifier.NotAchieved, verifier.ReasonVerifiedAbsent},
		"ours is of another epoch":         {complete(aReference(epoch2)), complete(aReference(epoch2)), verifier.NotAchieved, verifier.ReasonPredicateFalse},
		"two of this epoch":                {complete(aReference()), complete(aReference(), second), verifier.NotAchieved, verifier.ReasonPredicateFalse},
		"one, but not through our own key": {complete(), complete(second), verifier.Unknown, verifier.ReasonInconsistent},
	} {
		t.Run(name, func(t *testing.T) {
			res, _ := referenceWorld(t, "1", tc.byKey, tc.bySubject).decided(t)
			want(t, res, tc.verdict, tc.reason)
		})
	}
}

// INV-19: text that is not a number's canonical form is never read as one, nor as zero: the verdict is UNKNOWN whatever the records say.
func TestAnEpochThatIsNotACanonicalNumberIsNeverGuessed(t *testing.T) {
	for _, epoch := range []string{"", "01", "+1", "-1", " 1", "1 ", "1.0", "1e0", "one", "0x1", "9007199254740992", "18446744073709551617"} {
		t.Run("epoch "+epoch, func(t *testing.T) {
			zero := func(c *verifier.TargetRecord) { c.Epoch = 0 }
			for _, rec := range []verifier.TargetRecord{aReference(), aReference(zero)} {
				res, _ := referenceWorld(t, epoch, complete(rec), complete(rec)).decided(t)
				want(t, res, verifier.Unknown, verifier.ReasonInconsistent)
			}
		})
	}
}
