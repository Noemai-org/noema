package verifier_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/outcome/verifier"
)

// A1316 (REQ-VER-001, REQ-VER-002; INV-04, INV-14, AGENT-21): a verification reads the one entity its success predicate reads, through the reader of that entity, and decides by key like a create.
// The three writes of the escalation (a create, an evidence write, a route) are each verified by their own reads. SYNTHETIC data only.

// The outcome ids are the pack's, derived from the one id the helpers hold (caseOK), so this file names no pack.
var (
	evidenceOutcome = strings.TrimSuffix(caseOK, "case_opened") + "evidence_recorded"
	routeOutcome    = strings.TrimSuffix(caseOK, "case_opened") + "case_routed"
)

const (
	routeKey       = "idk_route_1"
	attachmentRef  = "att_1"
	caseRef        = "case_1"
	payloadHash    = "sha256:aa11"
	attachmentKind = "attachment"
)

func anAttachment(mutate ...func(*verifier.TargetRecord)) verifier.TargetRecord {
	a := verifier.TargetRecord{ID: attachmentRef, TenantID: tenant, PrincipalID: princ, IdempotencyKey: key, SubjectRef: caseRef,
		Attributes: map[string]string{"case": caseRef, "payload_hash": payloadHash}}
	for _, m := range mutate {
		m(&a)
	}
	return a
}

// evidenceWorld verifies the evidence write: the subject is the case the attachment belongs to.
func evidenceWorld(t *testing.T, attachmentsByKey, attachmentsByCase step) (*world, *reader) {
	t.Helper()
	w := newWorld(t)
	att := &reader{byKey: []step{attachmentsByKey}, byTx: []step{attachmentsByCase}}
	def := w.pack.Definitions[evidenceOutcome]
	w.req = verifier.Request{TenantID: tenant, ReceiptID: rcpt, VerificationID: "vrf_ev", TransactionRef: caseRef, QueryableByKey: true,
		Bindings:   map[string]string{"case_id": caseRef, "planned_payload_hash": payloadHash},
		Definition: verifier.Definition{OutcomeID: def.OutcomeID, SuccessPredicate: def.SuccessPredicate, SettleWindowSeconds: def.SettleWindowSecs}}
	cfg := w.config()
	cfg.Targets = map[string]verifier.TargetReader{targetEntity: w.read, attachmentKind: att}
	v, err := verifier.New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	w.v = v
	return w, att
}

// routeWorld verifies the route: the case, under the key of its route, in the queue the plan named.
func routeWorld(t *testing.T, byKey, bySubject step) *world {
	t.Helper()
	w := newWorld(t)
	w.read = &reader{byKey: []step{byKey}, byTx: []step{bySubject}}
	def := w.pack.Definitions[routeOutcome]
	w.req = verifier.Request{TenantID: tenant, ReceiptID: rcpt, VerificationID: "vrf_rt", TransactionRef: subject, QueryableByKey: true,
		Bindings:   map[string]string{"subject_resource": subject, "case_id": caseRef, "planned_queue": "QUEUE_B"},
		Definition: verifier.Definition{OutcomeID: def.OutcomeID, SuccessPredicate: def.SuccessPredicate, SettleWindowSeconds: def.SettleWindowSecs}}
	w.req.FollowUp = true // the route updates the case its create made (A1317)
	w.store.receipt.IdempotencyKey = routeKey
	w.build(t, w.pack)
	return w
}

func routedCase(mutate ...func(*verifier.TargetRecord)) verifier.TargetRecord {
	c := theCase()
	c.ID, c.IdempotencyKey, c.Status = caseRef, routeKey, "ROUTED"
	c.Attributes = map[string]string{"owner_queue": "QUEUE_B"}
	for _, m := range mutate {
		m(&c)
	}
	return c
}

func TestAnEvidenceWriteIsAchievedFromTheAttachmentsOfItsCase(t *testing.T) {
	w, att := evidenceWorld(t, complete(anAttachment()), complete(anAttachment()))
	res, _ := w.decided(t)
	want(t, res, verifier.Achieved, verifier.ReasonPredicateTrue)
	if att.reads() != 2 || w.read.reads() != 0 {
		t.Fatalf("the attachment reader answers an attachment predicate: attachments %d, cases %d", att.reads(), w.read.reads())
	}
	if q, ok := att.transactionQuery(); !ok || q.SubjectRef != caseRef || q.KeyHint != key {
		t.Fatalf("the by-subject read asks for the receipt's case and hints the receipt's key: %+v", q)
	}
}

func TestAnEvidenceWriteThatIsNotOurEffectIsNeverAchieved(t *testing.T) {
	other := anAttachment(func(a *verifier.TargetRecord) { a.ID, a.IdempotencyKey = "att_other", "idk_someone_else" })
	for name, tc := range map[string]struct {
		byKey, byCase step
		reason        verifier.Reason
		verdict       verifier.Verdict
	}{
		"the same hash is there, under another key": {complete(), complete(other), verifier.ReasonInconsistent, verifier.Unknown},
		"nothing landed": {complete(), complete(), verifier.ReasonVerifiedAbsent, verifier.NotAchieved},
		"our attachment holds another payload": {complete(anAttachment(func(a *verifier.TargetRecord) { a.Attributes["payload_hash"] = "sha256:bb22" })),
			complete(anAttachment(func(a *verifier.TargetRecord) { a.Attributes["payload_hash"] = "sha256:bb22" })), verifier.ReasonPredicateFalse, verifier.NotAchieved},
		"our key holds an attachment of another case": {complete(anAttachment(func(a *verifier.TargetRecord) { a.SubjectRef = "case_9" })), complete(anAttachment()), verifier.ReasonInconsistent, verifier.Unknown},
	} {
		t.Run(name, func(t *testing.T) {
			w, _ := evidenceWorld(t, tc.byKey, tc.byCase)
			res, _ := w.decided(t)
			want(t, res, tc.verdict, tc.reason)
		})
	}
}

func TestARouteIsAchievedFromTheCaseUnderItsOwnKey(t *testing.T) {
	w := routeWorld(t, complete(routedCase()), complete(routedCase()))
	res, _ := w.decided(t)
	want(t, res, verifier.Achieved, verifier.ReasonPredicateTrue)
	if q, ok := w.read.transactionQuery(); !ok || q.SubjectRef != subject || q.KeyHint != routeKey || q.IdempotencyKey != "" || !q.FollowUp {
		t.Fatalf("the by-subject read carries the route's key as a hint and never as a filter, and says it is a follow-up: %+v", q)
	}
	for _, q := range w.read.queriesSeen() {
		if !q.FollowUp {
			t.Fatalf("a read of a follow-up write did not say so (A1317): %+v", q)
		}
	}
}

func TestARouteThatIsNotOurEffectIsNeverAchieved(t *testing.T) {
	create := routedCase(func(c *verifier.TargetRecord) { c.IdempotencyKey = "idk_create_only" })
	for name, tc := range map[string]struct {
		byKey, bySubject step
		verdict          verifier.Verdict
		reason           verifier.Reason
	}{
		"the case is in the queue, but not through our key": {complete(), complete(create), verifier.Unknown, verifier.ReasonInconsistent},
		"nothing landed":                  {complete(), complete(theCase()), verifier.NotAchieved, verifier.ReasonVerifiedAbsent},
		"our key routed to another queue": {complete(routedCase(func(c *verifier.TargetRecord) { c.Attributes["owner_queue"] = "QUEUE_C" })), complete(routedCase(func(c *verifier.TargetRecord) { c.Attributes["owner_queue"] = "QUEUE_C" })), verifier.NotAchieved, verifier.ReasonPredicateFalse},
		"a case of another transaction":   {complete(routedCase(func(c *verifier.TargetRecord) { c.SubjectRef = "TX9" })), complete(routedCase()), verifier.Unknown, verifier.ReasonInconsistent},
		// A1317: the key is verdict code. A wrong hint makes the record of the read by subject differ from the record of the read by key; a record held under the create key, asked as the route's,
		// is another capability's key, and neither ever verifies.
		"a wrong hint: the two reads differ":              {complete(routedCase()), complete(routedCase(func(c *verifier.TargetRecord) { c.IdempotencyKey = "idk_wrong_hint" })), verifier.Unknown, verifier.ReasonInconsistent},
		"the create key asked as the route's, by key":     {complete(create), complete(create), verifier.Unknown, verifier.ReasonInconsistent},
		"the create key asked as the route's, by subject": {complete(), complete(create), verifier.Unknown, verifier.ReasonInconsistent},
	} {
		t.Run(name, func(t *testing.T) {
			w := routeWorld(t, tc.byKey, tc.bySubject)
			res, _ := w.decided(t)
			want(t, res, tc.verdict, tc.reason)
		})
	}
}

// A verification whose predicate reads an entity with no reader is a definition defect, never a verdict and never another entity's reader.
func TestAnEntityWithNoReaderIsADefinitionDefect(t *testing.T) {
	w, _ := evidenceWorld(t, complete(anAttachment()), complete(anAttachment()))
	cfg := w.config() // the case reader only
	v, err := verifier.New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	// With the attachment entity out of the scope its predicate does not compile: a defect before any read.
	if _, err := v.Verify(ctx(t), w.req); !errors.Is(err, verifier.ErrDefinition) {
		t.Fatalf("err %v, want ErrDefinition", err)
	}
	if len(w.store.writes) != 0 || w.read.reads() != 0 {
		t.Fatalf("nothing is read or stored for a definition that cannot be served: %d writes, %d reads", len(w.store.writes), w.read.reads())
	}
}

// A predicate that reads two entities is refused: a verification reads exactly one.
func TestAPredicateThatReadsTwoEntitiesIsADefinitionDefect(t *testing.T) {
	w, _ := evidenceWorld(t, complete(anAttachment()), complete(anAttachment()))
	w.req.Definition.SuccessPredicate = "exists(attachment where attachment.case == case_id) and exists(case where case.id == case_id)"
	if _, err := w.v.Verify(ctx(t), w.req); !errors.Is(err, verifier.ErrDefinition) {
		t.Fatalf("err %v, want ErrDefinition", err)
	}
}

// A declared field the record does not give is null, and the language reads a comparison with null as false: never ACHIEVED. An undeclared attribute is dropped, not compared.
func TestARecordWithoutADeclaredFieldIsNeverAchievedAndAnUndeclaredAttributeIsDropped(t *testing.T) {
	lacking := anAttachment(func(a *verifier.TargetRecord) { delete(a.Attributes, "payload_hash") })
	w, _ := evidenceWorld(t, complete(lacking), complete(lacking))
	res, _ := w.decided(t)
	want(t, res, verifier.NotAchieved, verifier.ReasonPredicateFalse)

	extra := anAttachment(func(a *verifier.TargetRecord) { a.Attributes["note"] = "not a field of the pack's entity" })
	w, _ = evidenceWorld(t, complete(extra), complete(extra))
	res, _ = w.decided(t)
	want(t, res, verifier.Achieved, verifier.ReasonPredicateTrue)
}
