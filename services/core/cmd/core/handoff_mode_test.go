package main

// EXE-18 (REQ-TRU-010, REQ-TRU-017, REQ-STM-001; INV-04, INV-12; A1855, A1869, A1891; SR's finding on noema#1699; SYNTHETIC): a matter about no capability, from Trust's decision to the end of its investigation, with
// the recorder's composed configuration and the tenant's own mode settings. A tenant in SHADOW: the list says "would have handed off", nobody opens it, the investigation does not move. A live tenant: it is
// opened and the investigation is ESCALATED.

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/internal/testpg"
	"github.com/Noemai-org/noema/services/core/orchestrator/handoff/list"
	"github.com/Noemai-org/noema/services/core/orchestrator/handoff/openstore"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/modegate"
	trustport "github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trust"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/trust/decide"
	"github.com/Noemai-org/noema/services/core/trust/intake"
)

// trustTx begins on the one tenant's trust login.
type trustTx struct{ pool *pgxpool.Pool }

func (b trustTx) Begin(ctx context.Context, tenant string) (pgx.Tx, error) {
	if tenant != endTenant {
		return nil, errors.New("synthetic: no login for this tenant")
	}
	return b.pool.Begin(ctx)
}

// escalatedAboutNothing is Trust's early ESCALATE of a turn that names no capability, through the composed recorder.
func (w *endWorld) escalatedAboutNothing(t *testing.T) (handoffRef string) {
	t.Helper()
	return w.escalatedAbout(t, "", &unopenableHandoffs{log: redactedLog(nil)})
}

// escalatedAbout is the same for a turn that names a capability.
func (w *endWorld) escalatedAbout(t *testing.T, capability string, u *unopenableHandoffs) (handoffRef string) {
	t.Helper()
	in := decInputs(t, nil)
	in.Unopenable = u
	if w.trust == nil {
		w.trust = testpg.TenantLogin(t, w.admin, w.dsn, "trust_rw", endTenant)
	}
	in.Clock, in.Begin = clock.System{}, trustTx{w.trust}
	in.Custody = heldCustody(t, w.admin, endTenant).Facts // A2017: a real tenant's GOVERNED stands only on a held key custody; this test is about the handoff
	cfg, missing, err := decisionRecorderConfig(in)
	if err != nil || len(missing) > 0 {
		t.Fatalf("config: %v, %v", missing, err)
	}
	cfg.Appender, cfg.Holds = w.rec, modegate.HoldRecorder{Appender: w.rec} // the keys this world registered
	rec, err := trustport.NewRecorderAdapter(cfg)
	if err != nil {
		t.Fatal(err)
	}
	basis, err := decide.NewBasisBuilder("synthetic@1.0", in.Clock.Now().Unix())
	if err != nil {
		t.Fatal(err)
	}
	reason, err := decide.Core("NOT_AUTHORIZED")
	if err != nil {
		t.Fatal(err)
	}
	unresolved, ok := decide.Admit(decide.IntentView{Version: 1, MaterialFlags: []string{"X"}}).Unresolved()
	if !ok {
		t.Fatal("the intent is resolved")
	}
	d, err := unresolved.Escalate(reason)
	if err != nil {
		t.Fatal(err)
	}
	if d, err = basis.Attach(d); err != nil {
		t.Fatal(err)
	}
	digest, err := basis.Digest()
	if err != nil {
		t.Fatal(err)
	}
	w.turns++
	res, err := rec.Record(endCtx(t), intake.RecordRequest{TenantID: endTenant, CorrelationID: endCorrelation, PrincipalID: "usr_01", HandoffCapabilityID: capability, IntentID: "int_ESC0001", IntentHash: rcvHash(1), IntentVersion: 1, Decision: d,
		Evaluated: basis, BasisDigest: digest, TurnID: fmt.Sprintf("0b8f3c1e-5d2a-4e7b-9c41-6a1d2f3e4b%02d", w.turns)})
	if err != nil {
		t.Fatalf("record: %v", err)
	}
	return "hof_" + res.DecisionID[len("dec_"):]
}

func TestA1891AMatterAboutNoCapabilityFollowsTheTenantsMode(t *testing.T) {
	for write, c := range map[string]struct {
		mode    string
		status  list.Status
		waiting int
		state   string
		moves   int
	}{
		"SHADOW":   {"SHADOW", list.NotSentShadow, 0, "ESCALATING", 0},
		"ASSISTED": {"ASSISTED", list.WaitingToOpen, 1, "ESCALATED", 1},
		"GOVERNED": {"ASSISTED", list.WaitingToOpen, 1, "ESCALATED", 1},
	} {
		t.Run(write, func(t *testing.T) {
			w := newEndWorld(t)
			setHandoff(t, w.adm, w.rec, endTenant, endCorrelation, 0, toConsole)
			tierA(t, w.adm, r4Governed(t))
			if _, err := w.adm.Exec(endCtx(t), `SELECT capability_mode_apply_t($1, '', 0, true, $2, NULL, NULL, 'operator:op_synthetic_1', now())`, r4Governed(t), write); err != nil {
				t.Fatal(err)
			}
			w.seed(t, "inv_esc0001", endCorrelation, "ESCALATING")
			ref := w.escalatedAboutNothing(t)
			p, err := list.Read(endCtx(t), w.adm, clock.System{}, true, 0, 10)
			if err != nil || len(p.Rows) != 1 || p.Rows[0].Ref != ref || p.Rows[0].Mode != c.mode || p.Rows[0].Status != c.status || p.Rows[0].TargetConfirmed {
				t.Fatalf("the list: %+v, %v; want %s in %s as %s", p.Rows, err, ref, c.mode, c.status)
			}
			if n, err := list.Waiting(endCtx(t), w.adm); err != nil || n != c.waiting {
				t.Errorf("%d waiting, %v; want %d", n, err, c.waiting)
			}
			tx, err := w.adm.BeginTx(endCtx(t), pgx.TxOptions{})
			if err != nil {
				t.Fatal(err)
			}
			_, first, err := (&openstore.Store{Appender: w.rec}).Open(endCtx(t), tx, endTenant, endOperator, ref)
			if c.waiting == 0 {
				if !errors.Is(err, openstore.ErrShadow) {
					t.Errorf("opening it: %v; want ErrShadow", err)
				}
				err = tx.Rollback(endCtx(t))
			} else if err == nil && first {
				err = tx.Commit(endCtx(t))
			}
			if err != nil {
				t.Fatalf("opening it: first %v, %v", first, err)
			}
			w.sweep(t, 10)
			w.mustBe(t, "inv_esc0001", c.state, c.moves)
		})
	}
}
