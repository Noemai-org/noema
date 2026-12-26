package portread_test

// EVD-07 slice 4 (A1399, A1766): the record lists and the epoch through the generic port. REQ-CTX-001, REQ-CTX-007; INV-12, INV-14, INV-19, INV-21, AGENT-09. A fake source and a fake recorder;
// the kinds and ids are of an invented vertical, because the core knows none. All data is SYNTHETIC.

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/evidence/layer"
	"github.com/Noemai-org/noema/services/core/evidence/portread"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/sourceread"
)

const (
	lsSource  = "acme.src.desk"
	lsRecords = "acme.job"
	lsNotes   = "acme.note"
)

var (
	lsScope = sourceread.Scope{TenantID: "ten_aa", PrincipalID: "usr_ab12"}
	lsAt    = time.Date(2026, 11, 11, 8, 0, 0, 0, time.UTC)
)

type lister struct {
	answer    func(sourceread.ListRequest) (sourceread.List, error)
	asked     []sourceread.ListRequest
	scopes    []sourceread.Scope
	deadlines int
}

func (l *lister) List(ctx context.Context, s sourceread.Scope, q sourceread.ListRequest) (sourceread.List, error) {
	l.asked, l.scopes = append(l.asked, q), append(l.scopes, s)
	if _, ok := ctx.Deadline(); ok {
		l.deadlines++
	}
	return l.answer(q)
}

func lsPage(complete bool, records ...sourceread.Listed) sourceread.List {
	p := sourceread.List{Provenance: sourceread.Provenance{RawHash: hash, DataSource: "desk", Synthetic: true}, Complete: complete, Records: records}
	if !complete {
		p.NextCursor = "cur_2"
	}
	return p
}

func lsRecord(id string) sourceread.Listed {
	return sourceread.Listed{ID: id, SubjectRef: "acme.order:TX1", TenantID: "ten_aa", PrincipalID: "usr_ab12", Status: "OPEN", Epoch: 1, At: lsAt, Row: json.RawMessage(`{"job":"` + id + `","n":3}`)}
}

func lsNote(id, of string) sourceread.Listed {
	return sourceread.Listed{ID: id, SubjectRef: of, TenantID: "ten_aa", At: lsAt.Add(time.Minute), Row: json.RawMessage(`{"note":"` + id + `"}`)}
}

type lsRig struct {
	src     *lister
	rec     *recorder
	r       *portread.ListReader
	records func() (sourceread.List, error)
	notesOf func(id string) (sourceread.List, error)
}

// lsNew gives a rig whose source holds one record (j1) and one note on it, unless the test changes them.
func lsNew() *lsRig {
	g := &lsRig{rec: &recorder{}}
	g.records = func() (sourceread.List, error) { return lsPage(true, lsRecord("j1")), nil }
	g.notesOf = func(id string) (sourceread.List, error) { return lsPage(true, lsNote("n1", id)), nil }
	g.src = &lister{answer: func(q sourceread.ListRequest) (sourceread.List, error) {
		if q.Target.ResourceKind == lsRecords {
			return g.records()
		}
		return g.notesOf(q.SubjectRef)
	}}
	mk := func(kind, fact string) portread.Source {
		return portread.Source{ID: lsSource, Fact: fact, Authority: layer.AuthAuthoritative, Limit: time.Minute, Sensitivity: "S3_financial_pii", ResourceKind: kind}
	}
	g.r = &portread.ListReader{Source: g.src, Sources: portread.ListSources{Subject: mk(lsRecords, "job_status"), Attached: mk(lsNotes, "note_ref")}, Rec: g.rec, Clock: clock.NewManual(epoch),
		ReadBy: "TRUST", ReadTimeout: 5 * time.Second, MaxPayloadBytes: 1 << 20, DataSource: "configured", SubjectKind: "acme.order"}
	return g
}

func (g *lsRig) run(t *testing.T) ([]layer.Item, error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	return g.r.ReadLists(ctx, lsScope, "corr_synthetic", "TX1")
}

// want runs the rig and asserts the statuses of the two items.
func (g *lsRig) want(t *testing.T, name string, first, second contracts.EnumsV1FactStatus) (a, b layer.Observation) {
	t.Helper()
	items, err := g.run(t)
	if err != nil || len(items) != 2 || len(g.rec.got) != 2 {
		t.Fatalf("%s: items %d, observations %d, err %v; want 2, 2, nil", name, len(items), len(g.rec.got), err)
	}
	a, b = g.rec.got[0], g.rec.got[1]
	if status(a) != first || status(b) != second {
		t.Errorf("%s: %s and %s; want %s and %s", name, status(a), status(b), first, second)
	}
	return a, b
}

const (
	lsKnown       = contracts.EnumsV1FactStatusKNOWN
	lsUnknown     = contracts.EnumsV1FactStatusUNKNOWN
	lsUnavailable = contracts.EnumsV1FactStatusUNAVAILABLE
)

func TestTheListsAreAskedByTheSettingsKindsAndRecordedAsTheConnectorGaveThem(t *testing.T) {
	g := lsNew()
	a, b := g.want(t, "one record, one note", lsKnown, lsKnown)
	want := []sourceread.ListRequest{{Target: sourceread.Target{Source: lsSource, ResourceKind: lsRecords}, SubjectRef: "acme.order:TX1"}, {Target: sourceread.Target{Source: lsSource, ResourceKind: lsNotes}, SubjectRef: "j1"}}
	if len(g.src.asked) != 2 || g.src.asked[0] != want[0] || g.src.asked[1] != want[1] || g.src.scopes[0] != lsScope || g.src.scopes[1] != lsScope || g.src.deadlines != 2 {
		t.Errorf("asked %+v as %+v, %d with a deadline; want %+v in the session's scope", g.src.asked, g.src.scopes, g.src.deadlines, want)
	}
	for i, c := range []struct {
		o          layer.Observation
		body, kind string
		at         time.Time
	}{{a, `{"complete":true,"items":[{"job":"j1","n":3}]}`, lsRecords, lsAt}, {b, `{"complete":true,"items":[{"note":"n1"}]}`, lsNotes, lsAt.Add(time.Minute)}} {
		body, err := json.Marshal(c.o.Payload)
		if err != nil || string(body) != c.body {
			t.Errorf("item %d: payload %s, want %s", i, body, c.body)
		}
		if c.o.ResourceScope != c.kind+":TX1" || c.o.PrincipalScope != "usr_ab12" || c.o.TenantID != "ten_aa" || c.o.SourceRecordID != "TX1" || c.o.RawHash != hash || c.o.NoBytes ||
			c.o.DataSource != "desk" || !c.o.Synthetic || !c.o.EffectiveAt.Equal(c.at) {
			t.Errorf("item %d: %+v", i, c.o)
		}
	}
}

func TestARecordThatIsNotTheSubjectsOwnMakesTheListUnusable(t *testing.T) { // INV-12, INV-19
	for name, bad := range map[string]func(*sourceread.Listed){
		"another tenant":        func(l *sourceread.Listed) { l.TenantID = "ten_bb" },
		"another principal":     func(l *sourceread.Listed) { l.PrincipalID = "usr_zz99" },
		"no principal":          func(l *sourceread.Listed) { l.PrincipalID = "" },
		"another subject":       func(l *sourceread.Listed) { l.SubjectRef = "acme.order:TX2" },
		"the id alone":          func(l *sourceread.Listed) { l.SubjectRef = "TX1" },
		"no id":                 func(l *sourceread.Listed) { l.ID = "" },
		"an id off its shape":   func(l *sourceread.Listed) { l.ID = "j 1" },
		"no status":             func(l *sourceread.Listed) { l.Status = "" },
		"no time":               func(l *sourceread.Listed) { l.At = time.Time{} },
		"no row":                func(l *sourceread.Listed) { l.Row = nil },
		"a null row":            func(l *sourceread.Listed) { l.Row = json.RawMessage(`null`) },
		"a row that is a list":  func(l *sourceread.Listed) { l.Row = json.RawMessage(`[]`) },
		"two rows in one":       func(l *sourceread.Listed) { l.Row = json.RawMessage(`{} {}`) },
		"a row with a fraction": func(l *sourceread.Listed) { l.Row = json.RawMessage(`{"n":1.5}`) },
	} {
		g := lsNew()
		r := lsRecord("j1")
		bad(&r)
		g.records = func() (sourceread.List, error) { return lsPage(true, r), nil }
		a, b := g.want(t, name, lsUnknown, lsUnknown)
		if a.Payload != nil || a.Read.Class != layer.ReadMalformed || a.RawHash != hash || b.Payload != nil || !b.NoBytes || b.RawHash != "" || len(g.src.asked) != 1 {
			t.Errorf("%s: first %+v, second %+v, %d reads; want no payload in either and no read of the second list", name, a, b, len(g.src.asked))
		}
	}
	for name, bad := range map[string]func(*sourceread.Listed){
		"another tenant":    func(l *sourceread.Listed) { l.TenantID = "ten_bb" },
		"another principal": func(l *sourceread.Listed) { l.PrincipalID = "usr_zz99" },
		"another record":    func(l *sourceread.Listed) { l.SubjectRef = "j9" },
		"no id":             func(l *sourceread.Listed) { l.ID = "" },
		"no time":           func(l *sourceread.Listed) { l.At = time.Time{} },
		"no row":            func(l *sourceread.Listed) { l.Row = nil },
	} {
		g := lsNew()
		g.notesOf = func(id string) (sourceread.List, error) {
			n := lsNote("n1", id)
			bad(&n)
			return lsPage(true, n), nil
		}
		if _, b := g.want(t, "a note: "+name, lsKnown, lsUnknown); b.Payload != nil || b.Read.Class != layer.ReadMalformed {
			t.Errorf("a note: %s: %+v", name, b)
		}
	}
}

func TestAPageWhoseMarkerOrProvenanceDoesNotHoldIsUnusable(t *testing.T) { // INV-19
	cursor, noCursor, badHash, noLabel := lsPage(true, lsRecord("j1")), lsPage(false, lsRecord("j1")), lsPage(true, lsRecord("j1")), lsPage(true, lsRecord("j1"))
	cursor.NextCursor, noCursor.NextCursor, badHash.Provenance.RawHash, noLabel.Provenance.DataSource = "x", "", "nope", ""
	for name, p := range map[string]sourceread.List{"complete with a cursor": cursor, "cut with no cursor": noCursor, "a hash off its shape": badHash, "no data source": noLabel,
		"a repeated id": lsPage(true, lsRecord("j1"), lsRecord("j1"))} {
		g := lsNew()
		g.records = func() (sourceread.List, error) { return p, nil }
		if a, _ := g.want(t, name, lsUnknown, lsUnknown); a.Payload != nil || a.Read.Class != layer.ReadMalformed || (a.RawHash == "") != a.NoBytes {
			t.Errorf("%s: %+v", name, a)
		}
	}
	// The second list is read once for each record: one page with no provenance spoils the whole of it, and so does one that is not of the same source as the others.
	for name, bad := range map[string]func(*sourceread.List){"no hash": func(l *sourceread.List) { l.Provenance.RawHash = "" }, "another source": func(l *sourceread.List) { l.Provenance.DataSource = "elsewhere" },
		"not synthetic": func(l *sourceread.List) { l.Provenance.Synthetic = false }} {
		g := lsNew()
		g.records = func() (sourceread.List, error) { return lsPage(true, lsRecord("j1"), lsRecord("j2")), nil }
		g.notesOf = func(id string) (sourceread.List, error) {
			p := lsPage(true, lsNote("n"+id, id))
			if id == "j2" {
				bad(&p)
			}
			return p, nil
		}
		if _, b := g.want(t, "two pages, one with "+name, lsKnown, lsUnknown); b.Payload != nil {
			t.Errorf("two pages, one with %s: payload %v", name, b.Payload)
		}
	}
}

func TestACutListAnEmptyOneAndAFailedOneAreToldApart(t *testing.T) { // INV-19, A473, A1254
	g := lsNew()
	g.records = func() (sourceread.List, error) { return lsPage(false, lsRecord("j1")), nil }
	if a, _ := g.want(t, "cut", lsUnknown, lsUnknown); a.Payload == nil || len(g.src.asked) != 1 {
		t.Errorf("a cut list keeps what arrived, marked: %v; %d reads", a.Payload, len(g.src.asked))
	}
	g = lsNew()
	g.records = func() (sourceread.List, error) { return lsPage(true), nil }
	a, b := g.want(t, "empty", lsKnown, lsKnown)
	if body, _ := json.Marshal(b.Payload); string(body) != `{"complete":true,"items":[]}` || b.RawHash != a.RawHash || b.DataSource != "desk" || !b.EffectiveAt.Equal(epoch) || len(g.src.asked) != 1 {
		t.Errorf("no record, so no note: %s, %+v, %d reads", body, b, len(g.src.asked))
	}
	g = lsNew()
	g.records = func() (sourceread.List, error) {
		return sourceread.List{}, &sourceread.ReadError{Failure: sourceread.FailureUnavailable, RawCode: "503", RawHash: hash}
	}
	if a, _ := g.want(t, "failed", lsUnavailable, lsUnknown); a.Payload != nil || a.RawHash != hash || a.DataSource != "configured" || a.Synthetic {
		t.Errorf("a failed read keeps the bytes' hash and the configured label: %+v", a)
	}
	g = lsNew()
	g.notesOf = func(string) (sourceread.List, error) {
		return sourceread.List{}, &sourceread.ReadError{Failure: sourceread.FailureTimeout}
	}
	if _, b := g.want(t, "the notes time out", lsKnown, lsUnavailable); !b.NoBytes || b.Payload != nil {
		t.Errorf("a timed out second list: %+v", b)
	}
}

func TestNothingIsReadForAReaderOrARequestThatIsNotWhole(t *testing.T) { // AGENT-16, INV-12
	for name, bad := range map[string]func(*portread.ListReader){
		"no source":           func(r *portread.ListReader) { r.Source = nil },
		"no recorder":         func(r *portread.ListReader) { r.Rec = nil },
		"no clock":            func(r *portread.ListReader) { r.Clock = nil },
		"no timeout":          func(r *portread.ListReader) { r.ReadTimeout = 0 },
		"no size limit":       func(r *portread.ListReader) { r.MaxPayloadBytes = 0 },
		"a reader not listed": func(r *portread.ListReader) { r.ReadBy = "MODEL" },
		"a bad first source":  func(r *portread.ListReader) { r.Sources.Subject.Limit = 0 },
		"a bad second source": func(r *portread.ListReader) { r.Sources.Attached.ResourceKind = "A Note" },
	} {
		g := lsNew()
		bad(g.r)
		if items, err := g.run(t); err == nil || len(items) != 0 || len(g.src.asked) != 0 {
			t.Errorf("%s: items %d, err %v, reads %d; want a refusal and nothing read", name, len(items), err, len(g.src.asked))
		}
	}
	g := lsNew()
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	for name, call := range map[string]func() error{
		"no deadline": func() error { _, err := g.r.ReadLists(context.Background(), lsScope, "corr", "TX1"); return err },
		"no tenant": func() error {
			_, err := g.r.ReadLists(ctx, sourceread.Scope{PrincipalID: "usr_ab12"}, "corr", "TX1")
			return err
		},
		"a bad principal": func() error {
			_, err := g.r.ReadLists(ctx, sourceread.Scope{TenantID: "ten_aa", PrincipalID: "x"}, "corr", "TX1")
			return err
		},
		"a bad reference":    func() error { _, err := g.r.ReadLists(ctx, lsScope, "corr", "TX 1"); return err },
		"no correlation":     func() error { _, err := g.r.ReadLists(ctx, lsScope, "", "TX1"); return err },
		"epoch, no deadline": func() error { _, err := g.r.NextEpoch(context.Background(), lsScope, "TX1"); return err },
		"epoch, bad scope":   func() error { _, err := g.r.NextEpoch(ctx, sourceread.Scope{}, "TX1"); return err },
	} {
		if err := call(); err == nil || errors.Is(err, portread.ErrEpochUnknown) || len(g.src.asked) != 0 || len(g.rec.got) != 0 {
			t.Errorf("%s: %v, reads %d; want a refusal and nothing read", name, err, len(g.src.asked))
		}
	}
}

func TestTheEpochNeedsOnlyTheSourceItIsReadFrom(t *testing.T) { // PERD 28.2, A520: the read is not recorded, so it needs no recorder, no clock and no size limit
	src := &lister{answer: func(sourceread.ListRequest) (sourceread.List, error) {
		done, open := lsRecord("j1"), lsRecord("j2")
		done.Status, done.Epoch, open.Epoch = "Done", 4, 9
		return lsPage(true, done, open), nil
	}}
	r := (&portread.ListReader{Source: src, Sources: portread.ListSources{Subject: portread.Source{ID: lsSource, ResourceKind: lsRecords}}, ReadTimeout: time.Second, SubjectKind: "acme.order"}).WithTerminalStatuses([]string{"Done"})
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	if e, err := r.NextEpoch(ctx, lsScope, "TX1"); err != nil || e != 5 {
		t.Errorf("epoch %d, %v; want 5", e, err)
	}
	want := sourceread.ListRequest{Target: sourceread.Target{Source: lsSource, ResourceKind: lsRecords}, SubjectRef: "acme.order:TX1"}
	if len(src.asked) != 1 || src.asked[0] != want || src.scopes[0] != lsScope || src.deadlines != 1 {
		t.Errorf("asked %+v as %+v", src.asked, src.scopes)
	}
	r.Sources.Subject.ID = ""
	if _, err := r.NextEpoch(ctx, lsScope, "TX1"); err == nil || errors.Is(err, portread.ErrEpochUnknown) {
		t.Errorf("a reader with no source id: %v; want a refusal", err)
	}
}

func TestTheSecondListIsReadInIdOrderAndIsWholeOnlyIfEveryPageWas(t *testing.T) { // INV-19, INV-21
	for cut, want := range map[string]contracts.EnumsV1FactStatus{"": lsKnown, "j1": lsUnknown, "j2": lsUnknown} {
		g := lsNew()
		g.records = func() (sourceread.List, error) { return lsPage(true, lsRecord("j2"), lsRecord("j1")), nil }
		g.notesOf = func(id string) (sourceread.List, error) { return lsPage(id != cut, lsNote("n"+id, id)), nil }
		_, b := g.want(t, "cut at "+cut, lsKnown, want)
		if len(g.src.asked) != 3 || g.src.asked[1].SubjectRef != "j1" || g.src.asked[2].SubjectRef != "j2" {
			t.Errorf("asked %+v; want j1, then j2", g.src.asked)
		}
		if body, _ := json.Marshal(b.Payload.(map[string]any)["items"]); string(body) != `[{"note":"nj1"},{"note":"nj2"}]` || b.RawHash == hash {
			t.Errorf("rows %s under the hash of one page (%v)", body, b.RawHash == hash)
		}
	}
}

func TestAListOfExactlyTheLimitIsReadAndOneByteMoreIsNot(t *testing.T) { // AGENT-16: refused whole, never cut
	const size = len(`{"complete":true,"items":[{"job":"j1","n":3}]}`)
	for limit, want := range map[int]contracts.EnumsV1FactStatus{size: lsKnown, size - 1: lsUnknown} {
		g := lsNew()
		g.r.MaxPayloadBytes = limit
		if a, _ := g.want(t, "a limit", want, want); (a.Payload == nil) != (want == lsUnknown) {
			t.Errorf("limit %d: payload %v", limit, a.Payload)
		}
	}
}

func TestARefusedRecordStopsTheReadAndReturnsWhatWasRecorded(t *testing.T) { // EC-E16
	for fail, reads := range map[int]int{1: 1, 2: 2} {
		g := lsNew()
		g.rec.fail = fail
		if items, err := g.run(t); err == nil || len(items) != fail-1 || len(g.src.asked) != reads {
			t.Errorf("refused at %d: %d items, %d reads, %v", fail, len(items), len(g.src.asked), err)
		}
	}
}

func TestTheEpochIsNeverGuessed(t *testing.T) { // INV-19: a guessed epoch would reuse an earlier key
	done := func(id string, change func(*sourceread.Listed)) sourceread.Listed {
		l := lsRecord(id)
		l.Status = "Done"
		change(&l)
		return l
	}
	same := func(*sourceread.Listed) {}
	epochOf := func(change func(*portread.ListReader), p sourceread.List) (int, error) {
		g := lsNew()
		g.records = func() (sourceread.List, error) { return p, nil }
		statuses := []string{"Done"}
		r := g.r.WithTerminalStatuses(statuses)
		statuses[0] = "OPEN" // the reader keeps its own copy
		change(r)
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		return r.NextEpoch(ctx, lsScope, "TX1")
	}
	whole := func(*portread.ListReader) {}
	if e, err := epochOf(whole, lsPage(true, done("j1", same))); err != nil || e != 2 {
		t.Errorf("one finished record: epoch %d, %v; want 2", e, err)
	}
	for name, p := range map[string]sourceread.List{
		"a repeated id": lsPage(true, done("j1", same), done("j1", same)), "cut": lsPage(false, done("j1", same)),
		"epoch 0": lsPage(true, done("j1", func(l *sourceread.Listed) { l.Epoch = 0 })), "the last epoch": lsPage(true, done("j1", func(l *sourceread.Listed) { l.Epoch = 1<<31 - 1 })),
		"another principal": lsPage(true, done("j1", func(l *sourceread.Listed) { l.PrincipalID = "usr_zz99" })),
	} {
		if e, err := epochOf(whole, p); !errors.Is(err, portread.ErrEpochUnknown) || e != 0 {
			t.Errorf("%s: epoch %d, %v; want ErrEpochUnknown", name, e, err)
		}
	}
	for name, change := range map[string]func(*portread.ListReader){"no kind": func(r *portread.ListReader) { r.Sources.Subject.ResourceKind = "" }, "no source": func(r *portread.ListReader) { r.Source = nil },
		"no timeout": func(r *portread.ListReader) { r.ReadTimeout = 0 }} {
		if _, err := epochOf(change, lsPage(true)); err == nil || errors.Is(err, portread.ErrEpochUnknown) {
			t.Errorf("%s: %v; want a refusal", name, err)
		}
	}
}
