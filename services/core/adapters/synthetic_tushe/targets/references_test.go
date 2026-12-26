package targets_test

// EXE-05, A1949 (REQ-VER-001, REQ-EXE-003; INV-04, INV-12, INV-14, INV-19): Outcome's reader of logged references. A reference names its target only; its principal, subject and epoch are the
// target's. The adapter's own type and method names are its source's. Identifiers are SYNTHETIC.

import (
	"context"
	"errors"
	"testing"

	"github.com/Noemai-org/noema/services/core/adapters"
	"github.com/Noemai-org/noema/services/core/adapters/synthetic_tushe/targets"
	"github.com/Noemai-org/noema/services/core/outcome/verifier"
)

const aSubject = "sim.transaction:TX1"

// references is the adapter's read side as a test double. A method the reader must not use panics on the nil interface.
type references struct {
	adapters.Case
	adapters.CaseRecords
	byKey    adapters.ComplaintPage
	byCase   map[string]adapters.ComplaintPage
	findErr  error
	cases    adapters.CasePage
	casesErr error
	getErr   error
	gotCases []adapters.CaseQuery
	gotFinds []adapters.RecordQuery
}

func (c *references) FindComplaints(_ context.Context, q adapters.RecordQuery) (adapters.ComplaintPage, error) {
	c.gotFinds = append(c.gotFinds, q)
	if c.findErr != nil {
		return adapters.ComplaintPage{}, c.findErr
	}
	if q.IdempotencyKey != "" {
		return c.byKey, nil
	}
	return c.byCase[q.CaseID], nil
}

func (c *references) FindCases(_ context.Context, q adapters.CaseQuery) (adapters.CasePage, error) {
	c.gotCases = append(c.gotCases, q)
	return c.cases, c.casesErr
}

func (c *references) GetCase(_ context.Context, _, id string) (adapters.CaseRecord, error) {
	if c.getErr != nil {
		return adapters.CaseRecord{}, c.getErr
	}
	for _, k := range c.cases.Items {
		if k.CaseID == id {
			return k, nil
		}
	}
	return adapters.CaseRecord{}, &adapters.ReadError{Failure: adapters.ReadNotFound}
}

func caseOf(id string, epoch int64) adapters.CaseRecord {
	return adapters.CaseRecord{CaseID: id, TenantID: aTenant, PrincipalID: aPrincipal, TransactionRef: aSubject, Epoch: epoch, Status: "OPEN", CreatedByIntent: "int_1", IdempotencyKey: "idk_create"}
}

func loggedOn(ref, caseID, key string) adapters.ComplaintRecord {
	return adapters.ComplaintRecord{ComplaintRef: ref, CaseID: caseID, IdempotencyKey: key, LoggedAt: "2026-12-01T09:00:00Z", ClockStartedAt: "2026-12-01T09:00:00Z", TenantID: aTenant}
}

func listOf(items ...adapters.ComplaintRecord) adapters.ComplaintPage {
	return adapters.ComplaintPage{Items: items, Complete: true}
}

// twoEpochs is one subject with a case of epoch 1 and a case of epoch 2, a reference on each.
func twoEpochs() *references {
	one, two := loggedOn("ref_1", "cas_1", "idk_1"), loggedOn("ref_2", "cas_2", "idk_2")
	return &references{byKey: listOf(one), byCase: map[string]adapters.ComplaintPage{"cas_1": listOf(one), "cas_2": listOf(two)},
		cases: adapters.CasePage{Items: []adapters.CaseRecord{caseOf("cas_1", 1), caseOf("cas_2", 2)}, Complete: true}}
}

var (
	keyQuery     = verifier.TargetQuery{TenantID: aTenant, IdempotencyKey: "idk_1"}
	subjectQuery = verifier.TargetQuery{TenantID: aTenant, PrincipalID: aPrincipal, SubjectRef: aSubject, KeyHint: "idk_1"}
)

func find(c *references, q verifier.TargetQuery) (verifier.TargetPage, error) {
	return targets.References{Records: c}.FindRecords(context.Background(), q)
}

func refused(t *testing.T, name string, page verifier.TargetPage, err error, kind verifier.ReadKind) {
	t.Helper()
	var re *verifier.ReadError
	if !errors.As(err, &re) || re.Kind != kind || page.Complete || len(page.Items) != 0 {
		t.Errorf("%s: page %+v, err %v; want no page and kind %v", name, page, err, kind)
	}
}

func TestALoggedReferenceIsTheSameGenericRecordInBothReadsWithTheEpochOfItsTarget(t *testing.T) {
	c := twoEpochs()
	want := verifier.TargetRecord{ID: "ref_1", TenantID: aTenant, PrincipalID: aPrincipal, IdempotencyKey: "idk_1", SubjectRef: aSubject, Epoch: 1}
	byKey, err := find(c, keyQuery)
	if err != nil || !byKey.Complete || len(byKey.Items) != 1 || !byKey.Items[0].Equal(want) {
		t.Fatalf("by key: %v %+v, want %+v", err, byKey, want)
	}
	bySubject, err := find(c, subjectQuery)
	if err != nil || !bySubject.Complete || len(bySubject.Items) != 2 || !bySubject.Items[0].Equal(want) || bySubject.Items[1].Epoch != 2 || bySubject.Items[1].IdempotencyKey != "idk_2" {
		t.Fatalf("by subject: %v %+v, want both epochs, each its own", err, bySubject)
	}
	if q := c.gotCases[0]; q.PrincipalID != aPrincipal || q.TransactionRef != aSubject || q.TenantID != aTenant || q.IdempotencyKey != "" {
		t.Errorf("the cases are read within the principal and subject, never by the hint: %+v", q)
	}
	if q := c.gotFinds[0]; q.IdempotencyKey != "idk_1" || q.CaseID != "" || q.TenantID != aTenant {
		t.Errorf("a read by key asks for the key: %+v", q)
	}
}

// INV-19: an incomplete list, of cases or of one target's references, is never a complete page, and the second gives no cursor that could complete the read without the missing references.
func TestAnIncompleteListIsNeverAbsence(t *testing.T) {
	c := twoEpochs()
	c.byKey.Complete, c.byKey.NextCursor = false, "cur_k"
	if page, err := find(c, keyQuery); err != nil || page.Complete || page.NextCursor != "cur_k" {
		t.Errorf("by key: %v %+v", err, page)
	}
	nextKey := keyQuery
	nextKey.Cursor = "cur_k"
	if _, err := find(c, nextKey); err != nil || c.gotFinds[len(c.gotFinds)-1].Cursor != "cur_k" {
		t.Errorf("the next page by key asks for the cursor: %v %+v", err, c.gotFinds)
	}
	c.cases.Complete, c.cases.NextCursor = false, "cur_c"
	if page, err := find(c, subjectQuery); err != nil || page.Complete || page.NextCursor != "cur_c" {
		t.Errorf("the case list's marker and cursor: %v %+v", err, page)
	}
	next := subjectQuery
	next.Cursor = "cur_c"
	if _, err := find(c, next); err != nil || c.gotCases[len(c.gotCases)-1].Cursor != "cur_c" {
		t.Errorf("the next page asks for the cursor: %v %+v", err, c.gotCases)
	}
	for _, casesComplete := range []bool{true, false} {
		c = twoEpochs()
		if !casesComplete {
			c.cases.Complete, c.cases.NextCursor = false, "cur_c"
		}
		c.byCase["cas_1"] = adapters.ComplaintPage{NextCursor: "cur_1"}
		if page, err := find(c, subjectQuery); err != nil || page.Complete || page.NextCursor != "" {
			t.Errorf("one case's list is incomplete (cases complete %v): %v %+v; want an incomplete page with no cursor", casesComplete, err, page)
		}
	}
}

func TestAFailedReadIsATypedFailureAndNeverAnEmptyPage(t *testing.T) {
	for failure, kind := range map[adapters.ReadFailure]verifier.ReadKind{adapters.ReadMalformed: verifier.ReadMalformed, adapters.ReadUnauthorized: verifier.ReadRefused,
		adapters.ReadNotFound: verifier.ReadRefused, adapters.ReadUnavailable: verifier.ReadUnavailable} {
		cause := &adapters.ReadError{Failure: failure}
		for name, c := range map[string]struct {
			set func(*references)
			q   verifier.TargetQuery
		}{
			"references by key": {func(c *references) { c.findErr = cause }, keyQuery}, "the target of a reference": {func(c *references) { c.getErr = cause }, keyQuery},
			"cases": {func(c *references) { c.casesErr = cause }, subjectQuery}, "references of a target": {func(c *references) { c.findErr = cause }, subjectQuery},
		} {
			w := twoEpochs()
			c.set(w)
			page, err := find(w, c.q)
			refused(t, name+" "+string(failure), page, err, kind)
		}
	}
}

// INV-12: another tenant's record, another case's, a case that names nobody, and another principal's or subject's case in the answer are refused, never returned and never filled in.
func TestARecordOutsideTheScopeIsRefused(t *testing.T) {
	for name, set := range map[string]func(*references){
		"a case of another tenant":      func(c *references) { c.cases.Items[0].TenantID = "ten_zz" },
		"a case that names nobody":      func(c *references) { c.cases.Items[0].PrincipalID = "" },
		"a case that names no thing":    func(c *references) { c.cases.Items[0].TransactionRef = "" },
		"a reference of another target": func(c *references) { c.byCase["cas_1"].Items[0].CaseID = "cas_2" },
		"a reference of another tenant": func(c *references) {
			c.byCase["cas_1"].Items[0].TenantID = "ten_zz"
			c.byKey.Items[0].TenantID = "ten_zz"
		},
		"a case of another principal": func(c *references) { c.cases.Items[0].PrincipalID = "usr_other" },
		"a case of another subject":   func(c *references) { c.cases.Items[0].TransactionRef = "sim.transaction:TX9" },
	} {
		c := twoEpochs()
		set(c)
		page, err := find(c, subjectQuery)
		refused(t, name, page, err, verifier.ReadRefused)
	}
	for name, set := range map[string]func(*references){
		"by key, a case of another tenant":      func(c *references) { c.cases.Items[0].TenantID = "ten_zz" },
		"by key, a reference of another tenant": func(c *references) { c.byKey.Items[0].TenantID = "ten_zz" },
		"by key, a case that names nobody":      func(c *references) { c.cases.Items[0].PrincipalID = "" },
		"by key, a case that names no thing":    func(c *references) { c.cases.Items[0].TransactionRef = "" },
	} {
		c := twoEpochs()
		set(c)
		page, err := find(c, keyQuery)
		refused(t, name, page, err, verifier.ReadRefused)
	}
}

func TestAReadThatNamesNoScopeIsRefusedBeforeAnythingIsRead(t *testing.T) {
	for name, q := range map[string]verifier.TargetQuery{"nothing": {TenantID: aTenant}, "a subject and no principal": {TenantID: aTenant, SubjectRef: aSubject}, "a principal and no subject": {TenantID: aTenant, PrincipalID: aPrincipal}} {
		c := twoEpochs()
		page, err := find(c, q)
		refused(t, name, page, err, verifier.ReadRefused)
		if len(c.gotCases)+len(c.gotFinds) != 0 {
			t.Errorf("%s: something was read", name)
		}
	}
	page, err := targets.References{}.FindRecords(context.Background(), keyQuery)
	refused(t, "no adapter", page, err, verifier.ReadRefused)
}

// A subject with no case, and a target with no reference, are complete answers with nothing in them.
func TestNoTargetAndNoReferenceAreCompleteEmptyAnswers(t *testing.T) {
	c := &references{byKey: listOf(), cases: adapters.CasePage{Complete: true}}
	for _, q := range []verifier.TargetQuery{keyQuery, subjectQuery} {
		if page, err := find(c, q); err != nil || !page.Complete || len(page.Items) != 0 {
			t.Errorf("%+v: %v %+v", q, err, page)
		}
	}
	c.cases.Items, c.byCase = []adapters.CaseRecord{caseOf("cas_1", 1)}, map[string]adapters.ComplaintPage{"cas_1": listOf()}
	if page, err := find(c, subjectQuery); err != nil || !page.Complete || len(page.Items) != 0 {
		t.Errorf("a target with no reference: %v %+v", err, page)
	}
}
