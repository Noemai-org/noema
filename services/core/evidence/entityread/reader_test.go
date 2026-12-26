package entityread_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/evidence/entityread"
	"github.com/Noemai-org/noema/services/core/evidence/layer"
	"github.com/Noemai-org/noema/services/core/evidence/portread"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
)

// REQ-CTX-001, REQ-CTX-004, INV-12, INV-19: the evidence read of a pack whose subject is one record of one connector entity. SYNTHETIC. Nothing here names an industry.

type fakeConn struct {
	reading entityread.Reading
	err     error
	asked   []string
	after   func() // when set: runs once the row has been read
}

func (f *fakeConn) ReadEntity(_ context.Context, tenant contracts.CommonV1TenantId, entity, ref string) (entityread.Reading, error) {
	if f.after != nil {
		defer f.after()
	}
	f.asked = append(f.asked, string(tenant)+"|"+entity+"|"+ref)
	return f.reading, f.err
}

type fakeRec struct{ got []layer.Observation }

func (r *fakeRec) Record(_ context.Context, o layer.Observation) (layer.Item, error) {
	r.got = append(r.got, o)
	return layer.Item{EvidenceID: "evd_x"}, nil
}

type fixedClock struct{ at time.Time }

func (c fixedClock) Now() time.Time { return c.at }

func (c fixedClock) After(time.Duration) <-chan time.Time { return nil }

var now = time.Date(2026, 12, 17, 9, 0, 0, 0, time.UTC)

const goodHash = "sha256:0000000000000000000000000000000000000000000000000000000000000001"

func reader(c *fakeConn, rec *fakeRec) *entityread.Reader {
	return &entityread.Reader{
		Connector: c, SubjectKind: "vert.subject",
		Entities: []entityread.Entity{{Name: "thing", ScopePrefix: "vert.thing:", Source: portread.Source{ID: "vert.src.thing", Fact: "thing_state", Authority: layer.AuthAuthoritative,
			Limit: 10 * time.Minute, Sensitivity: "S3_x_pii", ResourceKind: "vert.subject"}}},
		Rec: rec, Clock: fixedClock{now}, ReadBy: "TRUST", ReadTimeout: time.Second, DataSource: "synthetic-target",
	}
}

func ctx(t *testing.T) context.Context {
	c, cancel := context.WithTimeout(context.Background(), time.Minute)
	t.Cleanup(cancel)
	return c
}

var scope = entityread.Scope{TenantID: "ten_a", PrincipalID: "usr_ab"}

func oneRow() entityread.Reading {
	return entityread.Reading{Rows: []map[string]any{{"id": "vert.subject:S1", "status": "ACTIVE"}}, AsOf: now.Format(time.RFC3339), RawHash: goodHash, Synthetic: true}
}

func TestOneRowIsRecordedAsOneDeterminateItemUnderThePackScopeAndTheSubjectKind(t *testing.T) { // REQ-CTX-001
	c, rec := &fakeConn{reading: oneRow()}, &fakeRec{}
	items, err := reader(c, rec).ReadTransaction(ctx(t), scope, "cor_1", "S1")
	if err != nil || len(items) != 1 || len(rec.got) != 1 {
		t.Fatalf("items %v err %v observations %d", items, err, len(rec.got))
	}
	o := rec.got[0]
	if o.Source != "vert.src.thing" || o.ResourceScope != "vert.thing:S1" || o.AuthorityClass != "AUTHORITATIVE_FOR:thing_state" || o.PrincipalScope != "usr_ab" || o.TenantID != "ten_a" {
		t.Fatalf("observation %+v", o)
	}
	if o.Read.Class != layer.ReadOK || !o.Read.Determinate || o.RawHash != goodHash || !o.Synthetic || o.DataSource != "synthetic-target" {
		t.Fatalf("read %+v", o)
	}
	if got := o.Payload.(map[string]any)["status"]; got != "ACTIVE" {
		t.Fatalf("payload %v", o.Payload)
	}
	if len(c.asked) != 1 || c.asked[0] != "ten_a|thing|vert.subject:S1" {
		t.Fatalf("asked %v: the connector is asked for the subject's own kind and the session's tenant", c.asked)
	}
}

func TestNoRowIsARecordedAbsenceNeverAFact(t *testing.T) { // INV-19
	c, rec := &fakeConn{reading: entityread.Reading{Rows: nil, AsOf: now.Format(time.RFC3339), RawHash: goodHash, Synthetic: true}}, &fakeRec{}
	if _, err := reader(c, rec).ReadTransaction(ctx(t), scope, "cor_1", "S1"); err != nil {
		t.Fatal(err)
	}
	if o := rec.got[0]; o.Read.Determinate || o.Read.Class != layer.ReadOK {
		t.Fatalf("an absent row is not determinate: %+v", o.Read)
	}
}

func TestTwoRowsOrAnUnlabelledAnswerAreMalformedWithNoPayload(t *testing.T) { // INV-19
	two := oneRow()
	two.Rows = append(two.Rows, map[string]any{"id": "x"})
	unlabelled := oneRow()
	unlabelled.Synthetic = false
	noHash := oneRow()
	noHash.RawHash = "not-a-hash"
	for name, r := range map[string]entityread.Reading{"two rows": two, "unlabelled": unlabelled, "no hash": noHash} {
		rec := &fakeRec{}
		if _, err := reader(&fakeConn{reading: r}, rec).ReadTransaction(ctx(t), scope, "cor_1", "S1"); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if o := rec.got[0]; o.Read.Class != layer.ReadMalformed || o.Payload != nil || !o.NoBytes {
			t.Fatalf("%s: %+v", name, o)
		}
	}
}

func TestAConnectorFailureIsAnItemThatSaysSoNotAnError(t *testing.T) { // INV-19
	rec := &fakeRec{}
	items, err := reader(&fakeConn{err: context.DeadlineExceeded}, rec).ReadTransaction(ctx(t), scope, "cor_1", "S1")
	if err != nil || len(items) != 1 {
		t.Fatalf("items %v err %v", items, err)
	}
	if o := rec.got[0]; o.Read.Class != layer.ReadTimeout || o.Payload != nil || !o.NoBytes {
		t.Fatalf("%+v", o)
	}
}

func TestARequestTheReaderCannotTrustIsRefusedBeforeAnyRead(t *testing.T) { // INV-12
	for name, f := range map[string]func(r *entityread.Reader) (entityread.Scope, string, string){
		"a reference with a path": func(*entityread.Reader) (entityread.Scope, string, string) { return scope, "cor_1", "S1/../x" },
		"a principal that is not a session principal": func(*entityread.Reader) (entityread.Scope, string, string) {
			return entityread.Scope{TenantID: "ten_a", PrincipalID: "someone"}, "cor_1", "S1"
		},
		"no correlation": func(*entityread.Reader) (entityread.Scope, string, string) { return scope, "", "S1" },
	} {
		c, rec := &fakeConn{reading: oneRow()}, &fakeRec{}
		r := reader(c, rec)
		s, cor, id := f(r)
		if _, err := r.ReadTransaction(ctx(t), s, cor, id); err == nil || len(c.asked) != 0 || len(rec.got) != 0 {
			t.Fatalf("%s: err %v asked %v recorded %d", name, err, c.asked, len(rec.got))
		}
	}
}

func TestAReaderMissingAPartOrADeadlineReadsNothing(t *testing.T) { // AGENT-16
	c, rec := &fakeConn{reading: oneRow()}, &fakeRec{}
	r := reader(c, rec)
	r.ReadTimeout = 0
	if _, err := r.ReadTransaction(ctx(t), scope, "cor_1", "S1"); err == nil {
		t.Fatal("a reader with no read timeout read")
	}
	r = reader(c, rec)
	r.Entities = nil
	if _, err := r.ReadTransaction(ctx(t), scope, "cor_1", "S1"); err == nil {
		t.Fatal("a reader with no entity read")
	}
	if _, err := reader(c, rec).ReadTransaction(context.Background(), scope, "cor_1", "S1"); err == nil || !strings.Contains(err.Error(), "deadline") {
		t.Fatalf("no deadline: %v", err)
	}
	if len(c.asked) != 0 {
		t.Fatalf("asked %v", c.asked)
	}
}

func TestARecordFailureStopsTheReadWithTheItemsSoFar(t *testing.T) { // EC-E16
	r := reader(&fakeConn{reading: oneRow()}, nil)
	r.Rec = failingRec{}
	if _, err := r.ReadTransaction(ctx(t), scope, "cor_1", "S1"); err == nil || !errors.Is(err, errRecord) {
		t.Fatalf("err %v", err)
	}
}

var errRecord = errors.New("record failed")

type failingRec struct{}

func (failingRec) Record(context.Context, layer.Observation) (layer.Item, error) {
	return layer.Item{}, errRecord
}

type fakeVersions struct {
	token string
	err   error
	asked []string
}

func (f *fakeVersions) VersionToken(_ context.Context, tenant, subjectRef string) (string, error) {
	f.asked = append(f.asked, tenant+"|"+subjectRef)
	return f.token, f.err
}

// gw1-run-29 (A1425, INV-19): a pack whose mapping reads the target's version token and the answered marker from the payload gets both, from the target's own state read. The token is opaque; no
// answer, an empty token or a control character is no token and the read is not complete, so no grant can be issued from it.
func TestWithAVersionPortThePayloadCarriesTheTargetsTokenAndTheAnsweredMarker(t *testing.T) {
	c, rec, v := &fakeConn{reading: oneRow()}, &fakeRec{}, &fakeVersions{token: "v-7"}
	r := reader(c, rec)
	r.Versions = v
	if _, err := r.ReadTransaction(ctx(t), scope, "cor_1", "S1"); err != nil {
		t.Fatal(err)
	}
	p := rec.got[0].Payload.(map[string]any)
	if p["version_token"] != "v-7" || p["complete"] != true || p["status"] != "ACTIVE" {
		t.Fatalf("payload %v", p)
	}
	if len(v.asked) != 1 || v.asked[0] != "ten_a|vert.subject:S1" {
		t.Fatalf("asked %v", v.asked)
	}
}

func TestAVersionTheTargetDoesNotGiveMakesTheReadNotComplete(t *testing.T) {
	for name, v := range map[string]*fakeVersions{"error": {err: errors.New("x")}, "empty": {token: ""}, "control": {token: "a\nb"}} {
		c, rec := &fakeConn{reading: oneRow()}, &fakeRec{}
		r := reader(c, rec)
		r.Versions = v
		if _, err := r.ReadTransaction(ctx(t), scope, "cor_1", "S1"); err != nil {
			t.Fatal(err)
		}
		p := rec.got[0].Payload.(map[string]any)
		if _, has := p["version_token"]; has || p["complete"] != false {
			t.Errorf("%s: payload %v", name, p)
		}
	}
}

func TestWithNoVersionPortThePayloadIsTheRowAlone(t *testing.T) {
	c, rec := &fakeConn{reading: oneRow()}, &fakeRec{}
	if _, err := reader(c, rec).ReadTransaction(ctx(t), scope, "cor_1", "S1"); err != nil {
		t.Fatal(err)
	}
	p := rec.got[0].Payload.(map[string]any)
	if _, has := p["complete"]; has || len(p) != 2 {
		t.Fatalf("payload %v", p)
	}
}

// INV-17, REQ-EXE-004: the target changes while it is read. The item must never carry a version newer than its facts, or the version check before the spend would pass on facts that are no longer true.
func TestATargetThatChangesDuringTheReadNeverGivesANewerVersionThanItsRow(t *testing.T) {
	v, rec := &fakeVersions{token: "v-1"}, &fakeRec{}
	c := &fakeConn{reading: oneRow(), after: func() { v.token = "v-2" }}
	r := reader(c, rec)
	r.Versions = v
	if _, err := r.ReadTransaction(ctx(t), scope, "cor_1", "S1"); err != nil {
		t.Fatal(err)
	}
	if p := rec.got[0].Payload.(map[string]any); p["version_token"] != "v-1" || p["complete"] != true {
		t.Fatalf("payload %v, want version v-1", p)
	}
}
