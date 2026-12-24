package main

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/outcome/effectfinding"
	"github.com/Noemai-org/noema/services/core/outcome/effectverify"
	"github.com/Noemai-org/noema/services/core/trust/intake"
)

// SYNTHETIC. A1338 (REQ-VER-001, REQ-OUT-006; INV-04, INV-07, INV-14, INV-38): the post-remedy watch of a remedy opens with the first read of its original, whose key, correlation, capability and target
// reference are the plan facts stored with the decision; a remedy with none is an error, never a watch with a guessed original.

type fakeOriginals struct {
	o   originalWrite
	ok  bool
	err error
}

func (f fakeOriginals) Original(context.Context, string, string) (originalWrite, bool, error) {
	return f.o, f.ok, f.err
}

type fakeEffectReader struct {
	ans effectfinding.Answer
	err error
	q   []effectfinding.Query
}

func (f *fakeEffectReader) FindEffect(_ context.Context, q effectfinding.Query) (effectfinding.Answer, error) {
	f.q = append(f.q, q)
	return f.ans, f.err
}

type fixedClock struct{ t time.Time }

func (c fixedClock) Now() time.Time { return c.t }

func remedyWrapper(rd *fakeEffectReader, o fakeOriginals, rec *fakeFindings) governedOutcome {
	w := govWrapper(fakeGovInner{verdict: contracts.EnumsV1VerdictACHIEVED}, fakeGovFacts{f: govFacts()}, rec, &fakeSlotSettle{}, fakeHorizons{secs: 30})
	w.Caps = map[string]governedCap{govOutCap: {ConnectorRef: "conn.x", Command: "do_it", SettleWindowSeconds: 5, Remedy: true, Unit: "ZZZ", WatchWindowSeconds: 3600}}
	t := w.Tenants["ten_a"]
	t.Originals = o
	w.Tenants["ten_a"] = t
	w.Reader, w.Clock = rd, fixedClock{time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC)}
	return w
}

var someOriginal = originalWrite{Key: "idk_v1_" + "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef", CorrelationID: "corr_01ORIG", Capability: "x.cap.orig", TargetRef: "t.kind:orig", Magnitude: 250000}

func TestARemedysFindingAsksForTheWatchWithTheFirstReadOfItsOriginal(t *testing.T) {
	rec, rd := &fakeFindings{}, &fakeEffectReader{ans: effectfinding.Answer{Kind: effectverify.AbsentAuthoritative, AsOf: time.Date(2026, 12, 15, 9, 59, 0, 0, time.UTC)}}
	w := remedyWrapper(rd, fakeOriginals{o: someOriginal, ok: true}, rec)
	if _, err := w.Verify(context.Background(), govSession, "dec_01A", "grt_01ABC"); err != nil {
		t.Fatal(err)
	}
	if len(rd.q) != 1 || rd.q[0].IdempotencyKey != someOriginal.Key || rd.q[0].SubjectRef != someOriginal.TargetRef || rd.q[0].TenantID != "ten_a" {
		t.Fatalf("the first read asked %+v", rd.q)
	}
	rw := rec.got[0].RemedyWatch
	if rw == nil || rw.DecisionID != "dec_01A" || rw.SlotKey != "slot_a" || rw.SlotEpoch != 1 || rw.GrantID != "grt_01ABC" || rw.WindowMS == nil || *rw.WindowMS != 3600000 {
		t.Fatalf("watch %+v", rw)
	}
	fr := rw.FirstRead
	if fr == nil || fr.CorrelationID != "corr_01ORIG" || fr.Answer != "ABSENT_AUTHORITATIVE" || fr.Capability != "x.cap.orig" || fr.TargetRef != "t.kind:orig" || fr.Unit != "" || fr.Magnitude != 0 ||
		fr.InFlightHorizonSeconds == nil || *fr.InFlightHorizonSeconds != 30 || fr.AsOf.After(w.Clock.Now()) {
		t.Fatalf("first read %+v", fr)
	}
}

func TestAFoundOriginalCarriesItsMagnitudeAndAnAnswerAfterNowIsClampedToNow(t *testing.T) {
	rec := &fakeFindings{}
	rd := &fakeEffectReader{ans: effectfinding.Answer{Kind: effectverify.Found, AsOf: time.Date(2026, 12, 15, 11, 0, 0, 0, time.UTC)}}
	w := remedyWrapper(rd, fakeOriginals{o: someOriginal, ok: true}, rec)
	if _, err := w.Verify(context.Background(), govSession, "dec_01A", "grt_01ABC"); err != nil {
		t.Fatal(err)
	}
	fr := rec.got[0].RemedyWatch.FirstRead
	if fr.Answer != "FOUND" || fr.Unit != "ZZZ" || fr.Magnitude != 250000 || !fr.AsOf.Equal(w.Clock.Now()) {
		t.Fatalf("first read %+v", fr)
	}
}

func TestARemedyWithNoOriginalOrNoReadIsAnErrorAndNothingIsRecorded(t *testing.T) {
	for _, c := range []struct {
		name string
		rd   *fakeEffectReader
		o    fakeOriginals
	}{
		{"no original write is stored", &fakeEffectReader{}, fakeOriginals{}},
		{"the stored facts cannot be read", &fakeEffectReader{}, fakeOriginals{err: errors.New("down")}},
		{"the first read fails", &fakeEffectReader{err: errors.New("down")}, fakeOriginals{o: someOriginal, ok: true}},
	} {
		rec := &fakeFindings{}
		if _, err := remedyWrapper(c.rd, c.o, rec).Verify(context.Background(), govSession, "dec_01A", "grt_01ABC"); err == nil || len(rec.got) != 0 {
			t.Errorf("%s: err %v, findings %d", c.name, err, len(rec.got))
		}
	}
}

func TestAWriteThatIsNotARemedyAsksForNoWatch(t *testing.T) {
	rec := &fakeFindings{}
	w := govWrapper(fakeGovInner{verdict: contracts.EnumsV1VerdictACHIEVED}, fakeGovFacts{f: govFacts()}, rec, &fakeSlotSettle{}, fakeHorizons{secs: 30})
	if _, err := w.Verify(context.Background(), govSession, "dec_01A", "grt_01ABC"); err != nil || rec.got[0].RemedyWatch != nil {
		t.Fatalf("err %v watch %+v", err, rec.got[0].RemedyWatch)
	}
}

func TestThePlanFactsNameTheOriginalWriteWholeOrNotAtAll(t *testing.T) {
	good := `{"original_key":"k","original_correlation":"c","original_capability":"p","original_target_ref":"t","original_magnitude":"250000"}`
	if o, ok, err := parseOriginalWrite([]byte(good)); err != nil || !ok || o.Key != "k" || o.CorrelationID != "c" || o.Capability != "p" || o.TargetRef != "t" || o.Magnitude != 250000 {
		t.Fatalf("%+v %v %v", o, ok, err)
	}
	for _, bad := range []string{`{}`, `{"original_key":"k","original_correlation":"c","original_capability":"p","original_target_ref":"t"}`, `{"original_key":"k","original_correlation":"c","original_capability":"p","original_target_ref":"t","original_magnitude":"0"}`,
		`{"original_correlation":"c","original_capability":"p","original_target_ref":"t","original_magnitude":"5"}`} {
		if _, ok, err := parseOriginalWrite([]byte(bad)); ok || err != nil {
			t.Errorf("%s: ok %v err %v", bad, ok, err)
		}
	}
	if _, _, err := parseOriginalWrite([]byte(`[1]`)); err == nil {
		t.Error("an array is not plan facts")
	}
}

func TestTheOriginalWriteIsAPlanFactOfTheSealedOriginalAndOfNothingElse(t *testing.T) {
	m := &intake.PlanMagnitude{Value: 7, Unit: "ZZZ", Ref: &intake.OriginalRef{Key: "k", CorrelationID: "c", Capability: "p", TargetRef: "t"}}
	f := intake.WithOriginalMagnitude(map[string]string{intake.OriginalKeyFact: "forged"}, m)
	if f[intake.OriginalKeyFact] != "k" || f[intake.OriginalCorrelationFact] != "c" || f[intake.OriginalCapabilityFact] != "p" || f[intake.OriginalTargetRefFact] != "t" || f[intake.OriginalMagnitudeFact] != "7" {
		t.Fatalf("facts %v", f)
	}
	f = intake.WithOriginalMagnitude(map[string]string{intake.OriginalKeyFact: "forged"}, &intake.PlanMagnitude{Value: 7, Unit: "ZZZ"})
	if _, has := f[intake.OriginalKeyFact]; has {
		t.Fatalf("a value from elsewhere stayed: %v", f)
	}
}
