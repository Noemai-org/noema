package modegate_test

// EXE-18 (A2121 (a); REQ-TRU-017, REQ-AUD-001, REQ-SEC-004; INV-12; SoT §39 "No silent downgrade"): a stored GOVERNED that nobody can be handed a matter of is held at ASSISTED, and nothing is decided under it until
// the Record says so, once. A real PostgreSQL. All data is SYNTHETIC.

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/orchestrator/handoff/settings"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/modegate"
	"github.com/Noemai-org/noema/services/core/trust/modes"
	"github.com/Noemai-org/noema/services/core/trust/recorder"
)

func heldCaps(why modes.HoldReason, pack string) modes.Caps {
	return modes.Caps{Pack: modes.Assisted, Tier: modes.Governed, Policy: modes.Governed, Hold: why, PackVersion: pack}
}

func (w *world) alerts(tenant string) (out [][]byte) {
	w.t.Helper()
	rows, err := w.admin.Query(ctx(w.t), `SELECT payload FROM record_event WHERE tenant_id = $1 AND event_type = 'OPS_ALERT_RAISED' ORDER BY seq`, tenant)
	if err != nil {
		w.t.Fatal(err)
	}
	if out, err = pgx.CollectRows(rows, pgx.RowTo[[]byte]); err != nil {
		w.t.Fatal(err)
	}
	return out
}

func (w *world) record(tenant string, h modes.Held) {
	w.t.Helper()
	w.inTx(w.trust[tenant], func(tx pgx.Tx) error {
		return modegate.HoldRecorder{Appender: w.store.Appender}.RecordHold(ctx(w.t), tx, tenant, corr, h)
	})
}

func TestNothingIsDecidedUnderAHoldUntilTheRecordSaysIt(t *testing.T) {
	w := newWorld(t)
	w.set(tenantA, 0, true, modes.WriteGoverned)
	w.set(tenantB, 0, true, modes.WriteGoverned)
	w.caps.c = heldCaps(modes.HoldNoDestination, packRef)
	want := modes.Held{CapabilityID: capID, ConfigVersion: 1, Reason: modes.HoldNoDestination, PackVersion: packRef}
	unrecorded := func(when, tenant string, want modes.Held) {
		t.Helper()
		_, step := w.authorize(tenant, recorder.ModeStep{TenantID: tenant, CapabilityID: capID})
		_, about := w.inForce(tenant, capID)
		_, none := w.inForce(tenant, "")
		for who, err := range map[string]error{"a step": step, "a handoff about it": about, "a handoff about nothing": none} {
			var h *modes.UnrecordedHold
			if !errors.As(err, &h) || h.Held != want || errors.Is(err, modes.ErrRefused) {
				t.Errorf("%s, %s: %v; want the unrecorded hold %+v", when, who, err, want)
			}
		}
	}
	unrecorded("at first", tenantA, want)
	w.record(tenantA, want)
	if m, err := w.inForce(tenantA, capID); err != nil || m != modes.Assisted {
		t.Errorf("on the Record: %s, %v; want ASSISTED", m, err)
	}
	if _, err := w.authorize(tenantA, recorder.ModeStep{TenantID: tenantA, CapabilityID: capID}); !errors.Is(err, modes.ErrRefused) {
		t.Errorf("a write with no approver: %v; ASSISTED refuses it", err)
	}
	unrecorded("another tenant's Record does not count", tenantB, want)

	later := want
	later.PackVersion = "tst@1.1.0"
	w.caps.c = heldCaps(modes.HoldNoDestination, later.PackVersion)
	unrecorded("another pack version", tenantA, later)
	later = want
	later.Reason = modes.HoldNoHandoff
	w.caps.c = heldCaps(modes.HoldNoHandoff, packRef)
	unrecorded("another reason", tenantA, later)
	w.lower(tenantA, true, modes.WriteShadow)
	if m, err := w.inForce(tenantA, capID); err != nil || m != modes.Shadow {
		t.Errorf("SHADOW under the hold: %s, %v; nothing is held", m, err)
	}
	w.caps.c = modes.Caps{Pack: modes.Governed, Tier: modes.Governed, Policy: modes.Governed}
	w.set(tenantA, 2, true, modes.WriteGoverned)
	w.caps.c = heldCaps(modes.HoldNoDestination, packRef)
	later = want
	later.ConfigVersion = 3
	unrecorded("a later version of the setting", tenantA, later)
}

func TestAHoldIsOnTheRecordOnceWhoeverWritesIt(t *testing.T) {
	w := newWorld(t)
	h := modes.Held{CapabilityID: capID, ConfigVersion: 4, Reason: modes.HoldNoHandoff, PackVersion: packRef}
	rec := modegate.HoldRecorder{Appender: w.store.Appender}
	var wg sync.WaitGroup
	errs := make(chan error, 8)
	for range cap(errs) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			errs <- pgx.BeginFunc(ctx(t), w.trust[tenantA], func(tx pgx.Tx) error { return rec.RecordHold(ctx(t), tx, tenantA, corr, h) })
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Error(err)
		}
	}
	got := w.alerts(tenantA)
	if len(got) != 1 || len(w.alerts(tenantB)) != 0 {
		t.Fatalf("%d events, want one, and none for another tenant", len(got))
	}
	var p contracts.ModeHeldPayloadV1
	if err := json.Unmarshal(got[0], &p); err != nil {
		t.Fatalf("the payload is not the contract's: %v\n%s", err, got[0])
	}
	if string(p.CapabilityId) != capID || int64(p.ConfigVersion) != 4 || string(p.PackVersion) != packRef || string(p.Reason) != "NO_HANDOFF_DECLARED" {
		t.Errorf("the payload: %s", got[0])
	}
}

func TestOnlyALoginOfTrustAsksWhetherAHoldIsOnTheRecord(t *testing.T) {
	w := newWorld(t)
	h := modes.Held{CapabilityID: capID, ConfigVersion: 1, Reason: modes.HoldNoHandoff, PackVersion: packRef}
	w.record(tenantA, h)
	var said bool
	for tenant, want := range map[string]bool{tenantA: true, tenantB: false} {
		if err := w.trust[tenant].QueryRow(ctx(t), `SELECT capability_mode_hold_recorded_t($1)`, h.Ref()).Scan(&said); err != nil || said != want {
			t.Errorf("%s: %v, %v; want %v", tenant, said, err, want)
		}
	}
	for who, q := range map[string]interface {
		QueryRow(context.Context, string, ...any) pgx.Row
	}{"Execution": w.exec[tenantA], "the admin login": w.admins[tenantA]} {
		if err := q.QueryRow(ctx(t), `SELECT capability_mode_hold_recorded_t($1)`, h.Ref()).Scan(&said); err == nil {
			t.Errorf("%s was answered", who)
		}
	}
}

// A destination that cannot be read is an error, never a hold and never GOVERNED.
func TestADestinationThatCannotBeReadIsAnError(t *testing.T) {
	w := newWorld(t)
	p, err := modegate.NewPackCaps(packRef, registry{capID: false}, govern(""), console, modes.Governed, w.clk)
	if err != nil {
		t.Fatal(err)
	}
	broken := errors.New("synthetic: unreadable")
	tier := func(context.Context, string, string) (string, time.Time, bool, error) {
		return "A", w.clk.Now().Add(time.Hour), true, nil
	}
	c, err := p.CapsWith(ctx(t), capID, tier, func(context.Context, string) (settings.Destination, error) { return settings.ConsoleOnly, broken })
	if !errors.Is(err, broken) || c != (modes.Caps{}) {
		t.Errorf("%+v, %v; want the error and no caps", c, err)
	}
}

func TestAHoldWithNoAppenderIsAnError(t *testing.T) {
	if err := (modegate.HoldRecorder{}).RecordHold(ctx(t), nil, tenantA, corr, modes.Held{}); !errors.Is(err, modegate.ErrConfig) {
		t.Error(err)
	}
}
