package portread_test

// EVD-07 slice 2 (A1766, A1800, A1250, A1252, A1425; REQ-CTX-001, REQ-CTX-002; INV-12, INV-19, INV-23, AGENT-25): one subject read through the generic port. The source is a stub that says what a
// target can say, lies included; the status of each observation is the one layer.AssignStatus gives it. All data is SYNTHETIC.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/evidence/layer"
	"github.com/Noemai-org/noema/services/core/evidence/portread"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/crypto"
	"github.com/Noemai-org/noema/services/core/platform/sourceread"
)

const (
	gPrimary, gSwitch, gDest, gFinal = "acme.src.primary", "acme.src.switch", "acme.src.destination", "acme.src.finality"
	gRef                             = "acme.thing:T1"
)

var gScope = sourceread.Scope{TenantID: "ten_aa", PrincipalID: "usr_ab12"}

// gSource answers each target with a sound answer, changed by edit.
type gSource struct {
	edit   map[string]func(*sourceread.Answer)
	fail   map[string]error
	hang   map[string]bool
	reqs   []sourceread.Request
	scopes []sourceread.Scope
	bare   int // reads asked with no deadline
}

func (s *gSource) Read(ctx context.Context, scope sourceread.Scope, req sourceread.Request) (sourceread.Answer, error) {
	s.reqs, s.scopes = append(s.reqs, req), append(s.scopes, scope)
	if _, ok := ctx.Deadline(); !ok {
		s.bare++
	}
	if s.hang[req.Target.Source] {
		<-ctx.Done()
		return sourceread.Answer{}, &sourceread.ReadError{Failure: sourceread.FailureTimeout}
	}
	if err := s.fail[req.Target.Source]; err != nil {
		return sourceread.Answer{}, err
	}
	a := sourceread.Answer{Provenance: sourceread.Provenance{RawHash: hash, DataSource: "stand-in", Synthetic: true}}
	for _, f := range req.Fills {
		body := fmt.Sprintf(`{"of":%q,"size":9007199254740991}`, req.Target.Source)
		if req.Target.Source == gPrimary {
			body = `{"entries":[{"id":"e1","size":5000}],"complete":true,"version_token":"12"}`
		}
		a.Observations = append(a.Observations, sourceread.Observation{Source: f, RecordRef: req.SubjectRef, EffectiveAt: epoch.Add(-time.Hour), Final: true, Complete: true, Payload: json.RawMessage(body)})
	}
	if e := s.edit[req.Target.Source]; e != nil {
		e(&a)
	}
	return a, nil
}

func generic(s sourceread.Reader, rec portread.Recorder) *portread.TransactionReader {
	src := func(id, fact string) portread.Source {
		return portread.Source{ID: id, Fact: fact, Authority: layer.AuthAuthoritative, Limit: time.Minute, Sensitivity: "S2_operational", ResourceKind: "acme.thing"}
	}
	return &portread.TransactionReader{Source: s, Rec: rec, Clock: clock.NewManual(epoch), ReadBy: "TRUST", ReadTimeout: time.Second, DataSource: "configured", Synthetic: true,
		Sources: portread.Sources{Primary: src(gPrimary, "posted"), Switch: src(gSwitch, "sent"), Destination: src(gDest, "arrived"), Finality: src(gFinal, "final")}}
}

func gRead(t *testing.T, r *portread.TransactionReader) error {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	_, err := r.ReadTransaction(ctx, gScope, "corr_aa", "T1")
	return err
}

func gStatuses(rec *recorder) map[string]contracts.EnumsV1FactStatus {
	out := map[string]contracts.EnumsV1FactStatus{}
	for _, o := range rec.got {
		out[o.Source] = layer.AssignStatus(o.Read, o.Src, epoch)
	}
	return out
}

const known, unknown, unavailable = contracts.EnumsV1FactStatusKNOWN, contracts.EnumsV1FactStatusUNKNOWN, contracts.EnumsV1FactStatusUNAVAILABLE

func wantStatuses(t *testing.T, name string, rec *recorder, primary, sw, dest, final contracts.EnumsV1FactStatus) {
	t.Helper()
	want := map[string]contracts.EnumsV1FactStatus{gPrimary: primary, gSwitch: sw, gDest: dest, gFinal: final}
	if got := gStatuses(rec); len(rec.got) != 4 || !reflect.DeepEqual(got, want) {
		t.Errorf("%s: %d items %v, want %v", name, len(rec.got), got, want)
	}
}

// Three targets, four items: the third read fills two sources from one answer (A1250), and each payload is stored as the target gave it.
func TestOneSubjectIsReadThroughThreeTargetsAndTheThirdFillsTwoSources(t *testing.T) {
	src, rec := &gSource{}, &recorder{}
	if err := gRead(t, generic(src, rec)); err != nil {
		t.Fatal(err)
	}
	var want []sourceread.Request
	for _, f := range [][]string{{gPrimary}, {gSwitch}, {gDest, gFinal}} {
		want = append(want, sourceread.Request{Target: sourceread.Target{Source: f[0], ResourceKind: "acme.thing"}, SubjectRef: gRef, Fills: f})
	}
	if !reflect.DeepEqual(src.reqs, want) || src.bare != 0 {
		t.Fatalf("asked %+v (%d with no deadline), want %+v", src.reqs, src.bare, want)
	}
	if !slices.Equal(src.scopes, []sourceread.Scope{gScope, gScope, gScope}) {
		t.Errorf("scopes %v, want the session's each time (INV-12)", src.scopes)
	}
	wantStatuses(t, "sound", rec, known, known, known, known)
	for i, id := range []string{gPrimary, gSwitch, gDest, gFinal} {
		o := rec.got[i]
		if o.Source != id || o.TenantID != "ten_aa" || o.PrincipalScope != "usr_ab12" || o.SourceRecordID != "T1" || o.ResourceScope != gRef || o.RawHash != hash || o.NoBytes ||
			o.DataSource != "stand-in" || !o.Synthetic || !o.EffectiveAt.Equal(epoch.Add(-time.Hour)) {
			t.Errorf("item %d: %+v", i, o)
		}
	}
	got, err := crypto.CanonicalJSON(rec.got[2].Payload)
	if err != nil || string(got) != `{"of":"acme.src.destination","size":9007199254740991}` {
		t.Errorf("payload %s, %v", got, err)
	}
	if m, ok := rec.got[0].Payload.(map[string]any); !ok || m["version_token"] != "12" || m["complete"] != true {
		t.Errorf("primary payload %v", rec.got[0].Payload)
	}
}

func TestWithoutAFinalitySourceTheThirdReadFillsOne(t *testing.T) {
	src, rec := &gSource{}, &recorder{}
	r := generic(src, rec)
	r.Sources.Finality = portread.Source{}
	if err := gRead(t, r); err != nil || len(rec.got) != 3 || !slices.Equal(src.reqs[2].Fills, []string{gDest}) {
		t.Fatalf("err %v, %d items, asked %+v", err, len(rec.got), src.reqs)
	}
}

// Final and Complete: each of them missing means UNKNOWN for that item and no other, whatever the payload says of itself (A1252, A1254, INV-19).
func TestAnItemThatIsNotFinalOrNotCompleteIsNeverKnown(t *testing.T) {
	for name, edit := range map[string]func(*sourceread.Observation){
		"not final":    func(o *sourceread.Observation) { o.Final = false },
		"not complete": func(o *sourceread.Observation) { o.Complete = false },
		"neither":      func(o *sourceread.Observation) { o.Final, o.Complete = false, false },
		"final but with no time of its own": func(o *sourceread.Observation) {
			o.EffectiveAt = time.Time{}
		},
	} {
		rec := &recorder{}
		if err := gRead(t, generic(&gSource{edit: map[string]func(*sourceread.Answer){gDest: func(a *sourceread.Answer) { edit(&a.Observations[0]) }}}, rec)); err != nil {
			t.Fatal(err)
		}
		wantStatuses(t, name, rec, known, known, unknown, known)
		if rec.got[2].EffectiveAt.IsZero() {
			t.Errorf("%s: the item has no effective time", name)
		}
	}
}

// A payload that carries its own marker must say what the answer says of itself: two flags that disagree are no answer.
func TestAMarkerThatContradictsTheAnswerIsMalformed(t *testing.T) {
	body := func(complete bool, b string) func(*sourceread.Answer) {
		return func(a *sourceread.Answer) {
			a.Observations[0].Complete, a.Observations[0].Payload = complete, json.RawMessage(b)
		}
	}
	for name, edit := range map[string]func(*sourceread.Answer){
		"the payload says cut, the answer whole": body(true, `{"entries":[],"complete":false}`),
		"the payload says whole, the answer cut": body(false, `{"entries":[],"complete":true}`),
		"a marker that is not a boolean":         body(true, `{"entries":[],"complete":"true"}`),
		"a null marker":                          body(true, `{"entries":[],"complete":null}`),
	} {
		rec := &recorder{}
		if err := gRead(t, generic(&gSource{edit: map[string]func(*sourceread.Answer){gPrimary: edit}}, rec)); err != nil {
			t.Fatal(err)
		}
		wantStatuses(t, name, rec, unknown, known, known, known)
		if o := rec.got[0]; o.Read.Class != layer.ReadMalformed || o.Payload != nil || o.RawHash != hash {
			t.Errorf("%s: %+v, want MALFORMED with the hash and no payload", name, o)
		}
	}
}

// An answer that does not fit its request fails every source it was to fill, in the same way.
func TestAnAnswerThatDoesNotFitTheRequestFailsEveryItemItFills(t *testing.T) {
	for name, edit := range map[string]func(*sourceread.Answer){
		"empty":                     func(a *sourceread.Answer) { a.Observations = nil },
		"one of two missing":        func(a *sourceread.Answer) { a.Observations = a.Observations[:1] },
		"one twice":                 func(a *sourceread.Answer) { a.Observations[1] = a.Observations[0] },
		"one more":                  func(a *sourceread.Answer) { a.Observations = append(a.Observations, a.Observations[0]) },
		"another subject":           func(a *sourceread.Answer) { a.Observations[1].RecordRef = "acme.thing:T2" },
		"no wire hash":              func(a *sourceread.Answer) { a.Provenance.RawHash = "" },
		"not labelled synthetic":    func(a *sourceread.Answer) { a.Provenance.Synthetic = false },
		"a payload that is a list":  func(a *sourceread.Answer) { a.Observations[0].Payload = json.RawMessage(`[]`) },
		"a payload with a fraction": func(a *sourceread.Answer) { a.Observations[0].Payload = json.RawMessage(`{"size":0.5}`) },
		"a size past exact integers": func(a *sourceread.Answer) {
			a.Observations[1].Payload = json.RawMessage(`{"size":9007199254740993}`)
		},
	} {
		rec := &recorder{}
		if err := gRead(t, generic(&gSource{edit: map[string]func(*sourceread.Answer){gDest: edit}}, rec)); err != nil {
			t.Fatal(err)
		}
		wantStatuses(t, name, rec, known, known, unknown, unknown)
		for _, o := range rec.got[min(2, len(rec.got)):] {
			if o.Read.Class != layer.ReadMalformed || o.Payload != nil || o.NoBytes == (o.RawHash != "") {
				t.Errorf("%s: %+v", name, o)
			}
		}
	}
}

func TestAFailedReadIsSaidByEveryItemItFillsAndTheOthersAreStillRead(t *testing.T) {
	for _, c := range []struct {
		failure sourceread.ReadFailure
		status  contracts.EnumsV1FactStatus
	}{{sourceread.FailureUnavailable, unavailable}, {sourceread.FailureTimeout, unavailable}, {sourceread.FailureRateLimited, unavailable}, {sourceread.FailureNotFound, unknown},
		{sourceread.FailureUnauthorized, contracts.EnumsV1FactStatusUNAUTHORIZED}, {sourceread.FailureMalformed, unknown}, {"NOT_IN_THE_SET", unknown}} {
		rec := &recorder{}
		if err := gRead(t, generic(&gSource{fail: map[string]error{gDest: &sourceread.ReadError{Failure: c.failure, RawHash: hash}}}, rec)); err != nil {
			t.Fatal(err)
		}
		wantStatuses(t, string(c.failure), rec, known, known, c.status, c.status)
		for _, o := range rec.got[min(2, len(rec.got)):] {
			if o.RawHash != hash || o.NoBytes || o.DataSource != "configured" || !o.Synthetic || o.Payload != nil {
				t.Errorf("%s: %+v", c.failure, o)
			}
		}
	}
}

// A target that stops answering costs its own deadline: its items are UNAVAILABLE and the ones read before it stand.
func TestATargetThatStopsAnsweringMidReadIsUnavailable(t *testing.T) {
	rec := &recorder{}
	r := generic(&gSource{hang: map[string]bool{gDest: true}}, rec)
	r.ReadTimeout = 20 * time.Millisecond
	if err := gRead(t, r); err != nil {
		t.Fatal(err)
	}
	wantStatuses(t, "timeout", rec, known, known, unavailable, unavailable)
}

type gVersions struct {
	tok  string
	err  error
	hang bool
	got  []string
}

func (v *gVersions) VersionToken(ctx context.Context, s sourceread.Scope, tg sourceread.Target, ref string) (string, error) {
	v.got = append(v.got, strings.Join([]string{s.TenantID, s.PrincipalID, tg.Source, tg.ResourceKind, ref}, " "))
	if v.hang {
		<-ctx.Done()
		return "", ctx.Err()
	}
	return v.tok, v.err
}

// A1425: the target's own token replaces the connector's; no usable token leaves the payload not complete and with none, and the status is as it was.
func TestTheVersionIsTheTargetsOwnAndNoVersionIsNotComplete(t *testing.T) {
	for name, c := range map[string]struct {
		v    *gVersions
		want any
	}{
		"a token":             {&gVersions{tok: "v-77"}, "v-77"},
		"a failure":           {&gVersions{tok: "v-77", err: errors.New("synthetic")}, nil},
		"an empty token":      {&gVersions{}, nil},
		"a control character": {&gVersions{tok: "v\n7"}, nil},
		"no answer in time":   {&gVersions{hang: true}, nil},
	} {
		rec := &recorder{}
		r := generic(&gSource{}, rec)
		r.Versions, r.SubjectKind, r.ReadTimeout = c.v, "acme.subject", 200*time.Millisecond
		if err := gRead(t, r); err != nil {
			t.Fatal(err)
		}
		wantStatuses(t, name, rec, known, known, known, known)
		m, _ := rec.got[0].Payload.(map[string]any)
		if m["version_token"] != c.want || m["complete"] != (c.want != nil) {
			t.Errorf("%s: %v", name, m)
		}
		if !slices.Equal(c.v.got, []string{"ten_aa usr_ab12 acme.src.primary acme.subject acme.subject:T1"}) {
			t.Errorf("%s: asked %q", name, c.v.got)
		}
	}
}

// A cut primary list keeps no token at all: a revalidation could not tell what it did not see.
func TestACutPrimaryListHoldsNoToken(t *testing.T) {
	rec, v := &recorder{}, &gVersions{tok: "v-77"}
	r := generic(&gSource{edit: map[string]func(*sourceread.Answer){gPrimary: func(a *sourceread.Answer) {
		a.Observations[0].Complete, a.Observations[0].Payload = false, json.RawMessage(`{"entries":[],"complete":false,"version_token":"12"}`)
	}}}, rec)
	r.Versions = v
	if err := gRead(t, r); err != nil {
		t.Fatal(err)
	}
	wantStatuses(t, "cut", rec, unknown, known, known, known)
	if m, _ := rec.got[0].Payload.(map[string]any); m == nil || m["complete"] != false || m["version_token"] != nil {
		t.Errorf("payload %v", rec.got[0].Payload)
	}
}

// A clock that jumps back between the read and the record leaves nothing KNOWN: an item read in the future proves nothing now.
func TestAClockThatJumpsBackLeavesNothingKnown(t *testing.T) {
	rec := &recorder{}
	r := generic(&gSource{}, rec)
	r.Clock = clock.NewManual(epoch.Add(time.Hour))
	if err := gRead(t, r); err != nil {
		t.Fatal(err)
	}
	wantStatuses(t, "jump", rec, unknown, unknown, unknown, unknown)
}

// EC-E16: the Record comes first. Nothing further is read after a refused record, and what was recorded is returned.
func TestNothingIsReadAfterARecordThatWasRefused(t *testing.T) {
	src, rec := &gSource{}, &recorder{fail: 2}
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	items, err := generic(src, rec).ReadTransaction(ctx, gScope, "corr_aa", "T1")
	if err == nil || len(items) != 1 || len(src.reqs) != 2 {
		t.Fatalf("items %d, err %v, reads %d", len(items), err, len(src.reqs))
	}
}

func TestAReaderOrARequestThatIsNotWholeReadsNothing(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	type call struct {
		ctx       context.Context
		scope     sourceread.Scope
		corr, ref string
	}
	for name, edit := range map[string]func(*portread.TransactionReader, *call){
		"no source":                func(r *portread.TransactionReader, _ *call) { r.Source = nil },
		"no recorder":              func(r *portread.TransactionReader, _ *call) { r.Rec = nil },
		"no clock":                 func(r *portread.TransactionReader, _ *call) { r.Clock = nil },
		"no timeout":               func(r *portread.TransactionReader, _ *call) { r.ReadTimeout = 0 },
		"another reader":           func(r *portread.TransactionReader, _ *call) { r.ReadBy = "SOMEONE" },
		"a source with no window":  func(r *portread.TransactionReader, _ *call) { r.Sources.Switch.Limit = 0 },
		"a finality with no kind":  func(r *portread.TransactionReader, _ *call) { r.Sources.Finality.ResourceKind = "" },
		"one source filled twice":  func(r *portread.TransactionReader, _ *call) { r.Sources.Finality.ID = gDest },
		"no deadline":              func(_ *portread.TransactionReader, c *call) { c.ctx = context.Background() },
		"no tenant":                func(_ *portread.TransactionReader, c *call) { c.scope.TenantID = "" },
		"a principal out of shape": func(_ *portread.TransactionReader, c *call) { c.scope.PrincipalID = "someone" },
		"no correlation":           func(_ *portread.TransactionReader, c *call) { c.corr = "" },
		"a reference with a kind":  func(_ *portread.TransactionReader, c *call) { c.ref = gRef },
		"an empty reference":       func(_ *portread.TransactionReader, c *call) { c.ref = "" },
	} {
		src, rec := &gSource{}, &recorder{}
		r, c := generic(src, rec), call{ctx: ctx, scope: gScope, corr: "corr_aa", ref: "T1"}
		edit(r, &c)
		if _, err := r.ReadTransaction(c.ctx, c.scope, c.corr, c.ref); err == nil || len(src.reqs) != 0 || len(rec.got) != 0 {
			t.Errorf("%s: err %v, %d reads, %d items", name, err, len(src.reqs), len(rec.got))
		}
	}
}
