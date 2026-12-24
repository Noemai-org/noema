package readseal_test

// RES-04 (REQ-RES-004, US-13; INV-11, INV-12, INV-17, INV-19): the read of a write's target at E7. The readers are the real ones over fake ports. SYNTHETIC.

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/evidence/entityread"
	"github.com/Noemai-org/noema/services/core/evidence/layer"
	"github.com/Noemai-org/noema/services/core/evidence/portread"
	"github.com/Noemai-org/noema/services/core/evidence/readseal"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/orchestrator"
	"github.com/Noemai-org/noema/services/core/platform/clock"
)

const (
	freshTarget = "sim.transaction:TX88213"
	freshHash   = "sha256:0000000000000000000000000000000000000000000000000000000000000001"
)

var freshNow = time.Date(2026, 12, 23, 9, 0, 0, 0, time.UTC)

// freshConnector answers one record at one version token; down makes it time out.
type freshConnector struct {
	token string
	down  bool
	asked []string
}

func (c *freshConnector) ReadEntity(_ context.Context, tenantID contracts.CommonV1TenantId, _, ref string) (entityread.Reading, error) {
	c.asked = append(c.asked, string(tenantID)+"|"+ref)
	if c.down {
		return entityread.Reading{}, context.DeadlineExceeded
	}
	return entityread.Reading{Rows: []map[string]any{{"status": "ACTIVE", "version_token": "a column of the row"}}, AsOf: freshNow.Format(time.RFC3339), RawHash: freshHash, Synthetic: true}, nil
}

func (c *freshConnector) VersionToken(context.Context, string, string) (string, error) {
	return c.token, nil
}

type freshRec struct {
	got  []layer.Observation
	fail bool
}

func (r *freshRec) Record(_ context.Context, o layer.Observation) (layer.Item, error) {
	if r.fail {
		return layer.Item{}, errors.New("synthetic: the Record refused")
	}
	r.got = append(r.got, o)
	return layer.Item{EvidenceID: "evd_" + o.Source, Source: o.Source, Status: layer.AssignStatus(o.Read, o.Src, freshNow)}, nil
}

func freshRig() (*rig, *freshConnector, *freshRec, *entityread.Reader) {
	r, c, rec := newRig(), &freshConnector{token: "7"}, &freshRec{}
	reader := &entityread.Reader{Connector: c, SubjectKind: "sim.transaction", Entities: []entityread.Entity{{Name: "thing", ScopePrefix: "sim.thing:", Source: portread.Source{ID: "sim.src.thing", Fact: "state",
		Authority: layer.AuthAuthoritative, Limit: time.Minute, Sensitivity: "S3_sim_pii", ResourceKind: "sim.transaction"}}},
		Rec: rec, Clock: clock.NewManual(freshNow), ReadBy: "TRUST", ReadTimeout: time.Second, DataSource: "synthetic", Versions: c}
	r.a.Transactions = readseal.EntityReads{Reader: reader}
	return r, c, rec, reader
}

// The target is read now as the grant's principal, recorded as read for a revalidation and reconciled. Nothing is sealed, no intent is read, and the adapter's own reader is as it was.
// The three-port reader takes the same path in cmd/core (res04_compensation_test.go).
func TestAFreshReadIsRecordedForTheRevalidationAndSealsNothing(t *testing.T) {
	r, c, rec, reader := freshRig()
	got, err := r.a.Fresh(deadline(t), session, corr, freshTarget)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Items) != 1 || got.Class.Classification != "SUCCESS_CONFIRMED" || len(r.cl.got) != 1 || got.Versions["sim.src.thing"] != "7" {
		t.Fatalf("read %+v; want the item, classified, at version 7", got)
	}
	for _, o := range rec.got {
		if o.ReadBy != "EXECUTION_REVALIDATION" || o.TenantID != tenant || o.PrincipalScope != user || o.CorrelationID != corr || o.SourceRecordID != "TX88213" {
			t.Errorf("observation %+v; want one read for the revalidation, as the session", o)
		}
	}
	if len(c.asked) != 1 || c.asked[0] != tenant+"|"+freshTarget {
		t.Errorf("asked %v; want the session's tenant and the grant's target", c.asked)
	}
	if len(r.se.calls) != 0 || r.sr.begun != 0 || len(r.in.calls) != 0 {
		t.Errorf("sealed %d, begun %d, intents read %d; want none", len(r.se.calls), r.sr.begun, len(r.in.calls))
	}
	if reader.ReadBy != "TRUST" || reader.Rec != portread.Recorder(rec) {
		t.Errorf("the adapter's own reader changed: read_by %q", reader.ReadBy)
	}
	// It is fresh each time: the target moved, and the next read says so.
	c.token = "8"
	if got, err = r.a.Fresh(deadline(t), session, corr, freshTarget); err != nil || got.Versions["sim.src.thing"] != "8" {
		t.Errorf("second read: versions %v, err %v; want 8", got.Versions, err)
	}
	// INV-19: no token (the row's own column of that name is not one: the read is not complete) or a source that timed out gives no version, and the item says so.
	c.token = ""
	if got, err = r.a.Fresh(deadline(t), session, corr, freshTarget); err != nil || len(got.Versions) != 0 {
		t.Errorf("no token: versions %v, err %v; want none", got.Versions, err)
	}
	c.token, c.down = "9", true
	if got, err = r.a.Fresh(deadline(t), session, corr, freshTarget); err != nil || len(got.Versions) != 0 || len(got.Items) != 1 || got.Items[0].Status != contracts.EnumsV1FactStatusUNAVAILABLE {
		t.Errorf("timed out: %+v, err %v; want UNAVAILABLE and no version", got, err)
	}
}

// INV-11, INV-12: nothing is read for another tenant, for no principal, for a target of another kind or for a malformed one.
func TestAFreshReadIsRefusedBeforeAnyReadForWhatIsNotTheTenantsTarget(t *testing.T) {
	for name, tc := range map[string]struct {
		s      orchestrator.Session
		target string
		want   error
	}{
		"another tenant":        {orchestrator.Session{TenantID: other, PrincipalID: user}, freshTarget, readseal.ErrTenant},
		"no tenant":             {orchestrator.Session{PrincipalID: user}, freshTarget, orchestrator.ErrNoSession},
		"no principal":          {orchestrator.Session{TenantID: tenant}, freshTarget, orchestrator.ErrNoSession},
		"another kind":          {session, "sim.account:TX88213", readseal.ErrNoTransaction},
		"no id":                 {session, "sim.transaction:", readseal.ErrNoTransaction},
		"a path in the id":      {session, "sim.transaction:a/../b", readseal.ErrNoTransaction},
		"dots":                  {session, "sim.transaction:..", readseal.ErrNoTransaction},
		"an id that is too big": {session, "sim.transaction:" + freshHash, readseal.ErrNoTransaction},
	} {
		r, c, rec, _ := freshRig()
		if _, err := r.a.Fresh(deadline(t), tc.s, corr, tc.target); !errors.Is(err, tc.want) {
			t.Errorf("%s: err %v; want %v", name, err, tc.want)
		}
		if len(c.asked) != 0 || len(rec.got) != 0 || r.cl.calls != 0 {
			t.Errorf("%s: something was read", name)
		}
	}
	r, _, rec, _ := freshRig()
	if _, err := r.a.Fresh(context.Background(), session, corr, freshTarget); !errors.Is(err, readseal.ErrNoDeadline) || len(rec.got) != 0 {
		t.Errorf("no deadline: err %v", err)
	}
	var none *readseal.Adapter
	if _, err := none.Fresh(deadline(t), session, corr, freshTarget); !errors.Is(err, readseal.ErrNotWired) {
		t.Errorf("no adapter: err %v", err)
	}
}

// EC-E16, INV-19: a read that cannot be recorded or classified, and a reader that cannot be labelled, are errors with no answer.
func TestAFreshReadThatCannotBeRecordedOrClassifiedIsAnError(t *testing.T) {
	r, _, rec, _ := freshRig()
	rec.fail = true
	if got, err := r.a.Fresh(deadline(t), session, corr, freshTarget); err == nil || got.Items != nil || r.cl.calls != 0 {
		t.Errorf("not recorded: %+v, %v; want an error and nothing classified", got, err)
	}
	r, _, _, _ = freshRig()
	r.cl.err = errors.New("synthetic")
	if got, err := r.a.Fresh(deadline(t), session, corr, freshTarget); err == nil || got.Items != nil {
		t.Errorf("not classified: %+v, %v; want an error", got, err)
	}
	for name, tr := range map[string]readseal.Transactions{"another reader": &reads{items: known()}, "a nil port reader": portread.PortScoped{}, "an empty entity reader": readseal.EntityReads{}} {
		r = newRig()
		r.a.Transactions = tr
		if _, err := r.a.Fresh(deadline(t), session, corr, freshTarget); !errors.Is(err, readseal.ErrNotFreshReader) {
			t.Errorf("%s: err %v; want ErrNotFreshReader", name, err)
		}
	}
}

// The three-port reader is copied too: a read for a revalidation, here one that cannot run because no port is given, leaves the label of the adapter's own reader as it was.
func TestAFreshReadDoesNotChangeTheAdaptersPortReader(t *testing.T) {
	r, rec := newRig(), &freshRec{}
	reader := &portread.Reader{Rec: rec, ReadBy: "TRUST"}
	r.a.Transactions = portread.PortScoped{Reader: reader}
	if got, err := r.a.Fresh(deadline(t), session, corr, freshTarget); err == nil || got.Items != nil {
		t.Errorf("no port: %+v, %v; want an error", got, err)
	}
	if reader.ReadBy != "TRUST" || reader.Rec != portread.Recorder(rec) {
		t.Errorf("the adapter's own reader changed: read_by %q", reader.ReadBy)
	}
}
