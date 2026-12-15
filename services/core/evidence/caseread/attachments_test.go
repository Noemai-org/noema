package caseread_test

// A1316 (REQ-VER-001; INV-04, INV-12, INV-14, AGENT-13): Outcome's reader of the evidence a case holds, and the case reader's handling of a case that holds two keys (its create and its latest route).
// Identifiers are SYNTHETIC.

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/adapters"
	"github.com/Noemai-org/noema/services/core/evidence/caseread"
	"github.com/Noemai-org/noema/services/core/outcome/verifier"
	"github.com/Noemai-org/noema/services/core/platform/crypto"
)

const (
	aTenant    = "ten_aa"
	aPrincipal = "usr_100"
	aCase      = "cas_1"
	payloadTxt = "synthetic evidence packet, one fixed payload"
)

// lists is the adapter's read side as a test double: FindEvidence and GetCase answer from fixed data and keep what was asked; the others are the reader's forbidden paths.
type lists struct {
	adapters.Case
	adapters.CaseRecords
	t         *testing.T
	evidence  adapters.EvidencePage
	findErr   error
	cases     map[string]adapters.CaseRecord
	getErr    error
	gotQuery  adapters.RecordQuery
	caseReads int
}

func (l *lists) FindEvidence(_ context.Context, q adapters.RecordQuery) (adapters.EvidencePage, error) {
	l.gotQuery = q
	return l.evidence, l.findErr
}

func (l *lists) GetCase(_ context.Context, tenant, id string) (adapters.CaseRecord, error) {
	l.caseReads++
	if l.getErr != nil {
		return adapters.CaseRecord{}, l.getErr
	}
	c, ok := l.cases[tenant+"/"+id]
	if !ok {
		return adapters.CaseRecord{}, &adapters.ReadError{Failure: adapters.ReadNotFound}
	}
	return c, nil
}

func aLists(t *testing.T, items ...adapters.EvidenceRecord) *lists {
	return &lists{t: t, evidence: adapters.EvidencePage{Items: items, Complete: true},
		cases: map[string]adapters.CaseRecord{aTenant + "/" + aCase: {CaseID: aCase, TenantID: aTenant, PrincipalID: aPrincipal}}}
}

func anEvidence() adapters.EvidenceRecord {
	return adapters.EvidenceRecord{AttachmentID: "att_1", CaseID: aCase, PayloadHash: "sha256:the-target-claim", IdempotencyKey: "idk_ev", TenantID: aTenant, Payload: payloadTxt}
}

func TestAnAttachmentIsAGenericRecordOfItsCaseWithTheHashOfThePayloadReceived(t *testing.T) {
	l := aLists(t, anEvidence())
	page, err := caseread.AttachmentReader{Records: l}.FindRecords(context.Background(), verifier.TargetQuery{TenantID: aTenant, IdempotencyKey: "idk_ev"})
	if err != nil || len(page.Items) != 1 || !page.Complete {
		t.Fatalf("%v %+v", err, page)
	}
	want := hashOf(t, payloadTxt)
	got := page.Items[0]
	if got.ID != "att_1" || got.SubjectRef != aCase || got.PrincipalID != aPrincipal || got.TenantID != aTenant || got.IdempotencyKey != "idk_ev" ||
		got.Attributes["case"] != aCase || got.Attributes["payload_hash"] != want {
		t.Fatalf("record %+v, want the canonical hash %s (the one a HASHED plan param is disclosed under), not the target's claim", got, want)
	}
	if l.gotQuery.IdempotencyKey != "idk_ev" || l.gotQuery.CaseID != "" || l.gotQuery.TenantID != aTenant {
		t.Fatalf("a read by key asks for the key: %+v", l.gotQuery)
	}
}

func TestTheTextOfAPayloadNeverLeavesTheReader(t *testing.T) {
	page, err := caseread.AttachmentReader{Records: aLists(t, anEvidence())}.FindRecords(context.Background(), verifier.TargetQuery{TenantID: aTenant, IdempotencyKey: "idk_ev"})
	if err != nil {
		t.Fatal(err)
	}
	r := page.Items[0]
	if strings.Contains(strings.Join([]string{r.ID, r.TenantID, r.PrincipalID, r.IdempotencyKey, r.SubjectRef, r.Status, r.CreatedByIntent}, "|"), payloadTxt) {
		t.Fatal("the payload text is in a core field")
	}
	for k, v := range r.Attributes {
		if strings.Contains(v, payloadTxt) || strings.Contains(k, payloadTxt) {
			t.Fatalf("the payload text is in attribute %s", k)
		}
	}
}

func TestAReadBySubjectAsksForTheCaseAndIgnoresTheKeyHint(t *testing.T) {
	l := aLists(t, anEvidence())
	_, err := caseread.AttachmentReader{Records: l}.FindRecords(context.Background(), verifier.TargetQuery{TenantID: aTenant, PrincipalID: aPrincipal, SubjectRef: aCase, KeyHint: "idk_ev"})
	if err != nil || l.gotQuery.CaseID != aCase || l.gotQuery.IdempotencyKey != "" {
		t.Fatalf("%v %+v", err, l.gotQuery)
	}
}

// INV-12: a case of another principal gives no records on a read by subject; a case of another tenant, or one the target will not give, is refused, never an empty page.
func TestThePrincipalScopeOfTheCaseDecidesWhatIsReturned(t *testing.T) {
	l := aLists(t, anEvidence())
	page, err := caseread.AttachmentReader{Records: l}.FindRecords(context.Background(), verifier.TargetQuery{TenantID: aTenant, PrincipalID: "usr_other", SubjectRef: aCase})
	if err != nil || len(page.Items) != 0 || !page.Complete {
		t.Fatalf("another principal's case gives no records: %v %+v", err, page)
	}
	l.cases[aTenant+"/"+aCase] = adapters.CaseRecord{CaseID: aCase, TenantID: "ten_zz", PrincipalID: aPrincipal}
	_, err = caseread.AttachmentReader{Records: l}.FindRecords(context.Background(), verifier.TargetQuery{TenantID: aTenant, IdempotencyKey: "idk_ev"})
	var re *verifier.ReadError
	if !errors.As(err, &re) || re.Kind != verifier.ReadRefused {
		t.Fatalf("a case of another tenant is refused: %v", err)
	}
	l.cases[aTenant+"/"+aCase] = adapters.CaseRecord{CaseID: aCase, TenantID: aTenant}
	if _, err = (caseread.AttachmentReader{Records: l}).FindRecords(context.Background(), verifier.TargetQuery{TenantID: aTenant, IdempotencyKey: "idk_ev"}); !errors.As(err, &re) || re.Kind != verifier.ReadRefused {
		t.Fatalf("a case that names no principal is refused: %v", err)
	}
}

func TestAnIncompletePageAndAFailedReadAreNeverAbsence(t *testing.T) {
	l := aLists(t, anEvidence())
	l.evidence.Complete, l.evidence.NextCursor = false, "cur_2"
	page, err := caseread.AttachmentReader{Records: l}.FindRecords(context.Background(), verifier.TargetQuery{TenantID: aTenant, IdempotencyKey: "idk_ev"})
	if err != nil || page.Complete || page.NextCursor != "cur_2" {
		t.Fatalf("the marker and cursor are the adapter's: %v %+v", err, page)
	}
	for failure, kind := range map[adapters.ReadFailure]verifier.ReadKind{adapters.ReadMalformed: verifier.ReadMalformed, adapters.ReadUnauthorized: verifier.ReadRefused, adapters.ReadUnavailable: verifier.ReadUnavailable} {
		l := aLists(t, anEvidence())
		l.findErr = &adapters.ReadError{Failure: failure}
		_, err := caseread.AttachmentReader{Records: l}.FindRecords(context.Background(), verifier.TargetQuery{TenantID: aTenant, IdempotencyKey: "idk_ev"})
		var re *verifier.ReadError
		if !errors.As(err, &re) || re.Kind != kind {
			t.Errorf("%v: %v, want kind %v", failure, err, kind)
		}
	}
	l = aLists(t, anEvidence())
	l.getErr = errors.New("reset")
	if _, err := (caseread.AttachmentReader{Records: l}).FindRecords(context.Background(), verifier.TargetQuery{TenantID: aTenant, IdempotencyKey: "idk_ev"}); err == nil {
		t.Fatal("a case that cannot be read is no page")
	}
	if _, err := (caseread.AttachmentReader{}).FindRecords(context.Background(), verifier.TargetQuery{TenantID: aTenant, IdempotencyKey: "k"}); err == nil {
		t.Fatal("a reader with no adapter is refused")
	}
	if _, err := (caseread.AttachmentReader{Records: l}).FindRecords(context.Background(), verifier.TargetQuery{TenantID: aTenant}); err == nil {
		t.Fatal("a query with neither a key nor a subject is refused")
	}
}

// One case read per case of a page, however many attachments it holds.
func TestACaseIsReadOncePerPage(t *testing.T) {
	second := anEvidence()
	second.AttachmentID, second.IdempotencyKey = "att_2", "idk_ev2"
	l := aLists(t, anEvidence(), second)
	page, err := caseread.AttachmentReader{Records: l}.FindRecords(context.Background(), verifier.TargetQuery{TenantID: aTenant, PrincipalID: aPrincipal, SubjectRef: aCase})
	if err != nil || len(page.Items) != 2 || l.caseReads != 1 {
		t.Fatalf("%v items %d case reads %d", err, len(page.Items), l.caseReads)
	}
}

// A1316: a case holds the key of its create and the key of its latest route; each is found under its own key, in both reads, and the verifier sees one record under each.
func TestACaseCreatedAndRoutedIsFoundOnceUnderEachOfItsKeys(t *testing.T) {
	c := adapters.CaseRecord{CaseID: aCase, TenantID: aTenant, PrincipalID: aPrincipal, TransactionRef: "sim.transaction:TX1", IdempotencyKey: "idk_create", RouteIdempotencyKey: "idk_route", Status: "ROUTED", OwnerQueue: "QUEUE_B"}
	s := &stubCase{t: t, page: adapters.CasePage{Items: []adapters.CaseRecord{c}, Complete: true}}
	r := caseread.Reader{Cases: s}
	for _, k := range []string{"idk_create", "idk_route"} {
		byKey, err := r.FindRecords(context.Background(), verifier.TargetQuery{TenantID: aTenant, IdempotencyKey: k})
		if err != nil || len(byKey.Items) != 1 || byKey.Items[0].IdempotencyKey != k {
			t.Fatalf("by key %s: %v %+v", k, err, byKey)
		}
		bySubject, err := r.FindRecords(context.Background(), verifier.TargetQuery{TenantID: aTenant, PrincipalID: aPrincipal, SubjectRef: "sim.transaction:TX1", KeyHint: k})
		if err != nil || len(bySubject.Items) != 1 || !bySubject.Items[0].Equal(byKey.Items[0]) {
			t.Fatalf("by subject with hint %s: %v %+v, want the record of the read by key", k, err, bySubject)
		}
	}
	noHint, _ := r.FindRecords(context.Background(), verifier.TargetQuery{TenantID: aTenant, PrincipalID: aPrincipal, SubjectRef: "sim.transaction:TX1"})
	if noHint.Items[0].IdempotencyKey != "idk_create" {
		t.Fatalf("with no hint the record holds its create key: %+v", noHint.Items[0])
	}
	stranger, _ := r.FindRecords(context.Background(), verifier.TargetQuery{TenantID: aTenant, PrincipalID: aPrincipal, SubjectRef: "sim.transaction:TX1", KeyHint: "idk_other"})
	if stranger.Items[0].IdempotencyKey != "idk_create" {
		t.Fatalf("a hint that is neither key is no filter and no key: %+v", stranger.Items[0])
	}
}

func hashOf(t *testing.T, v any) string {
	t.Helper()
	h, err := crypto.HashOf(v)
	if err != nil {
		t.Fatal(err)
	}
	return h
}
