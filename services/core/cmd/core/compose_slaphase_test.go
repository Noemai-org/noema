package main

// STM-01, A1009 (A918, A660; REQ-TRU-006, REQ-TRU-010, REQ-DATA-001; INV-12, INV-16): the production reader of the SLA phase of an escalation's decision. The phase is the one trust/clocks
// computed at the decision and Trust's login stored in the decision's plan-inputs row (migration 0058, `sla_phase`); the reader reads it, as the tenant's own login, for the tenant and decision
// it is given, and never computes a phase from the clock. A phase that is not one of the four, a row that is not there and any read failure are errors, never a phase. Every name starts with
// slp; every value is SYNTHETIC.

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Noemai-org/noema/services/core/orchestrator"
	"github.com/Noemai-org/noema/services/core/trust/clocks"
)

// slpRow is the one column of the reader's statement.
type slpRow struct {
	phase *string
	err   error
}

func (r slpRow) Scan(dest ...any) error {
	if r.err != nil {
		return r.err
	}
	*(dest[0].(**string)) = r.phase
	return nil
}

type slpPool struct {
	row  slpRow
	sql  string
	args []any
	n    int
}

func (p *slpPool) QueryRow(_ context.Context, sql string, args ...any) pgx.Row {
	p.n++
	p.sql, p.args = sql, args
	return p.row
}

func slpStr(s string) *string { return &s }

func slpCtx(t *testing.T) context.Context {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	t.Cleanup(cancel)
	return ctx
}

// A1009: the reader reads the phase the decision's row holds, for the tenant's own pool, the tenant and the decision it is given; the statement is of that row and names the tenant.
func TestTheSLAPhaseIsReadFromTheDecisionsPlanInputsRowAsTheTenantsOwnLogin(t *testing.T) {
	a, b := &slpPool{row: slpRow{phase: slpStr("AT_RISK")}}, &slpPool{row: slpRow{phase: slpStr("BREACHED")}}
	r := storeSLAPhase{pools: map[string]phaseQuerier{"ten_a": a, "ten_b": b}}
	got, err := r.SLAPhase(slpCtx(t), "ten_a", "dec_1")
	if err != nil || got != "AT_RISK" {
		t.Fatalf("SLAPhase = %q, %v; want AT_RISK", got, err)
	}
	if b.n != 0 || a.n != 1 || len(a.args) != 2 || a.args[0] != "ten_a" || a.args[1] != "dec_1" {
		t.Errorf("the tenant's own pool is read once with (tenant, decision): a=%d b=%d args=%v", a.n, b.n, a.args)
	}
	if !strings.Contains(a.sql, "decision_plan_inputs") || !strings.Contains(a.sql, "sla_phase") || !strings.Contains(a.sql, "tenant_id = $1") || !strings.Contains(a.sql, "decision_id = $2") {
		t.Errorf("the statement does not read the phase of the tenant's decision from the plan-inputs row: %s", a.sql)
	}
	for _, p := range []clocks.Phase{clocks.NotStarted, clocks.Running, clocks.AtRisk, clocks.Breached} {
		a.row = slpRow{phase: slpStr(string(p))}
		if got, err := r.SLAPhase(slpCtx(t), "ten_a", "dec_1"); err != nil || got != string(p) {
			t.Errorf("phase %s: %q, %v", p, got, err)
		}
	}
}

// A1009: no phase is read, and nothing is returned, when the call is not safe or the database does not hold a phase of the four.
func TestASLAPhaseThatCannotBeTrustedIsAnErrorAndNeverAPhase(t *testing.T) {
	good := func() (*slpPool, storeSLAPhase) {
		p := &slpPool{row: slpRow{phase: slpStr("RUNNING")}}
		return p, storeSLAPhase{pools: map[string]phaseQuerier{"ten_a": p}}
	}
	for name, c := range map[string]struct {
		ctx            func(*testing.T) context.Context
		tenant, decide string
		edit           func(p *slpPool, r *storeSLAPhase)
	}{
		"no context deadline":   {func(t *testing.T) context.Context { return t.Context() }, "ten_a", "dec_1", nil},
		"no tenant":             {slpCtx, "", "dec_1", nil},
		"no decision":           {slpCtx, "ten_a", "", nil},
		"a tenant with no pool": {slpCtx, "ten_z", "dec_1", nil},
		"a nil pool":            {slpCtx, "ten_a", "dec_1", func(_ *slpPool, r *storeSLAPhase) { r.pools["ten_a"] = nil }},
		"no pools at all":       {slpCtx, "ten_a", "dec_1", func(_ *slpPool, r *storeSLAPhase) { r.pools = nil }},
		"no row":                {slpCtx, "ten_a", "dec_1", func(p *slpPool, _ *storeSLAPhase) { p.row = slpRow{err: pgx.ErrNoRows} }},
		"a read failure":        {slpCtx, "ten_a", "dec_1", func(p *slpPool, _ *storeSLAPhase) { p.row = slpRow{err: errors.New("connection reset")} }},
		"a NULL phase":          {slpCtx, "ten_a", "dec_1", func(p *slpPool, _ *storeSLAPhase) { p.row = slpRow{} }},
		"an empty phase":        {slpCtx, "ten_a", "dec_1", func(p *slpPool, _ *storeSLAPhase) { p.row = slpRow{phase: slpStr("")} }},
		"a phase of no clock":   {slpCtx, "ten_a", "dec_1", func(p *slpPool, _ *storeSLAPhase) { p.row = slpRow{phase: slpStr("LATE")} }},
		"a lower-case phase":    {slpCtx, "ten_a", "dec_1", func(p *slpPool, _ *storeSLAPhase) { p.row = slpRow{phase: slpStr("running")} }},
		"a phase with a space":  {slpCtx, "ten_a", "dec_1", func(p *slpPool, _ *storeSLAPhase) { p.row = slpRow{phase: slpStr("RUNNING ")} }},
	} {
		t.Run(name, func(t *testing.T) {
			p, r := good()
			if c.edit != nil {
				c.edit(p, &r)
			}
			got, err := r.SLAPhase(c.ctx(t), c.tenant, c.decide)
			if err == nil || got != "" {
				t.Errorf("SLAPhase = %q, %v; want an error and no phase", got, err)
			}
			if c.tenant == "" || c.decide == "" || c.tenant == "ten_z" {
				if p.n != 0 {
					t.Errorf("the database was read %d times for a call that could not be made", p.n)
				}
			}
		})
	}
}

// A1009, A918: the queue of an escalation, end to end over the reader: the phase the decision's row holds picks the owner queue the pack's routing gives it; a phase the routing does not list, or
// a row that is not there, starts nothing (orchestrator.ErrEscalationNoQueue).
func TestTheEscalationQueueIsLookedUpFromThePhaseTheDecisionsRowHolds(t *testing.T) {
	pool := &slpPool{row: slpRow{phase: slpStr("BREACHED")}}
	q := slaQueues{Phases: storeSLAPhase{pools: map[string]phaseQuerier{"ten_a": pool}}, Routing: slqRoutes()}
	got, err := q.QueueFor(slqDeadline(t), orchestrator.Session{TenantID: "ten_a"}, "dec_1")
	if err != nil || got != slqRoutes()["BREACHED"].OwnerQueue {
		t.Fatalf("QueueFor = %q, %v; want the routing's queue of BREACHED", got, err)
	}
	pool.row = slpRow{err: pgx.ErrNoRows}
	if got, err := q.QueueFor(slqDeadline(t), orchestrator.Session{TenantID: "ten_a"}, "dec_1"); !errors.Is(err, orchestrator.ErrEscalationNoQueue) || got != "" {
		t.Errorf("a decision with no row: %q, %v; want ErrEscalationNoQueue and no queue", got, err)
	}
}
