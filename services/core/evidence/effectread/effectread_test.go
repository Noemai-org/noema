package effectread_test

// SYNTHETIC. GW1 (A1326 gap 8; REQ-VER-001, REQ-CAP-007; INV-19, INV-37, INV-38): the verdict of a governed write is read from the target's find_effect, by key, and an answer that is not
// known yet is never an absence.

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/Noemai-org/noema/services/core/evidence/effectread"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	outcomeverifier "github.com/Noemai-org/noema/services/core/outcome/verifier"
)

type effect struct {
	class string
	rows  []map[string]any
}

type fakeEffects struct {
	got   effect
	err   error
	asked [][3]string
}

func (f *fakeEffects) EffectRows(_ context.Context, _ contracts.CommonV1TenantId, entity, ref, key string) (string, string, []map[string]any, error) {
	f.asked = append(f.asked, [3]string{entity, ref, key})
	return f.got.class, "id", f.got.rows, f.err
}

func effectQuery(byKey bool) outcomeverifier.TargetQuery {
	q := outcomeverifier.TargetQuery{TenantID: "ten_aa", Of: outcomeverifier.Verification{PrincipalID: "usr_100", SubjectRef: "x.thing:T1"}}
	if byKey {
		q.IdempotencyKey = "idk_1"
	} else {
		q.PrincipalID, q.SubjectRef, q.KeyHint = "usr_100", "x.thing:T1", "idk_1"
	}
	return q
}

func found() effect {
	return effect{class: effectread.Found, rows: []map[string]any{{"id": "eff_1", "of": "x.thing:T1", "state": "DONE", "status": "ACTIVE"}}}
}

func TestEffectReaderAFoundEffectIsOneRecordUnderTheKeyOfTheReceiptInBothReads(t *testing.T) {
	src := &fakeEffects{got: found()}
	r := effectread.Reader{Entity: "made", Src: src}
	var pages [2]outcomeverifier.TargetPage
	for i, byKey := range []bool{true, false} {
		pg, err := r.FindRecords(t.Context(), effectQuery(byKey))
		if err != nil || !pg.Complete || len(pg.Items) != 1 {
			t.Fatalf("by key %v: %+v, %v", byKey, pg, err)
		}
		pages[i] = pg
	}
	want := outcomeverifier.TargetRecord{ID: "eff_1", TenantID: "ten_aa", PrincipalID: "usr_100", IdempotencyKey: "idk_1", SubjectRef: "x.thing:T1", Status: "ACTIVE",
		Attributes: map[string]string{"of": "x.thing:T1", "state": "DONE"}}
	if !pages[0].Items[0].Equal(want) || !pages[0].Items[0].Equal(pages[1].Items[0]) {
		t.Fatalf("records differ:\n%+v\n%+v", pages[0].Items[0], pages[1].Items[0])
	}
	if !reflect.DeepEqual(src.asked, [][3]string{{"made", "x.thing:T1", "idk_1"}, {"made", "x.thing:T1", "idk_1"}}) {
		t.Fatalf("asked %v", src.asked)
	}
}

func TestEffectReaderAnAuthoritativeAbsenceIsACompleteEmptyPage(t *testing.T) {
	pg, err := effectread.Reader{Entity: "made", Src: &fakeEffects{got: effect{class: effectread.Absent}}}.FindRecords(t.Context(), effectQuery(true))
	if err != nil || !pg.Complete || len(pg.Items) != 0 {
		t.Fatalf("%+v, %v", pg, err)
	}
}

func TestEffectReaderWhatIsNotKnownYetIsAnUnavailableReadAndNeverAnAbsence(t *testing.T) {
	_, err := effectread.Reader{Entity: "made", Src: &fakeEffects{got: effect{class: effectread.NotYet}}}.FindRecords(t.Context(), effectQuery(true))
	var re *outcomeverifier.ReadError
	if !errors.As(err, &re) || re.Kind != outcomeverifier.ReadUnavailable {
		t.Fatalf("got %v", err)
	}
}

func TestEffectReaderAnAnswerThatDoesNotFitTheEntityIsMalformedAndAnIncompleteAskIsRefused(t *testing.T) {
	var re *outcomeverifier.ReadError
	if _, err := (effectread.Reader{Entity: "made", Src: &fakeEffects{err: errors.New("no")}}).FindRecords(t.Context(), effectQuery(true)); !errors.As(err, &re) || re.Kind != outcomeverifier.ReadMalformed {
		t.Errorf("an error of the source: %v", err)
	}
	bad := found()
	bad.rows[0]["state"] = 3
	if _, err := (effectread.Reader{Entity: "made", Src: &fakeEffects{got: bad}}).FindRecords(t.Context(), effectQuery(true)); !errors.As(err, &re) || re.Kind != outcomeverifier.ReadMalformed {
		t.Errorf("a row with a value that is not text: %v", err)
	}
	for name, q := range map[string]outcomeverifier.TargetQuery{
		"no verification": {TenantID: "ten_aa", IdempotencyKey: "idk_1"},
		"no key":          {TenantID: "ten_aa", Of: outcomeverifier.Verification{PrincipalID: "usr_100", SubjectRef: "x.thing:T1"}},
	} {
		src := &fakeEffects{got: found()}
		if _, err := (effectread.Reader{Entity: "made", Src: src}).FindRecords(t.Context(), q); !errors.As(err, &re) || re.Kind != outcomeverifier.ReadRefused || len(src.asked) != 0 {
			t.Errorf("%s: %v (asked %v)", name, err, src.asked)
		}
	}
}
