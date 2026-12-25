package main

// compose_tripwire.go composes the tripwire of each tenant (EXE-13; REQ-EXE-008, REQ-OPS-002, REQ-SEC-004; INV-03, INV-12, INV-14, AGENT-13, AGENT-16; A835, A1002, A1590, A1721, A1960). Each tenant
// has its own rule set (from the packs it is served, by their manifest-pinned bytes), its own observer, its own engager and recorder over its own execution login, and one goroutine that sweeps. Nothing
// is shared between tenants. No rules: nothing is built and no scope is ever engaged automatically. Rules that are present and refused: that tenant's writes are blocked at E6, the Record gets
// SECURITY_EVENT TRIPWIRE_RULES_REFUSED and the operator's alert, the core starts, and the other tenants run.

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"path"
	"strings"
	"time"

	"github.com/Noemai-org/noema/services/core/execution/controller"
	"github.com/Noemai-org/noema/services/core/execution/tripwire"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trustpack"
	"github.com/Noemai-org/noema/services/core/trust/packset"
)

// tripwireFile is the name of a pack's tripwire document among the limits files its manifest pins (tools/packcheck checks the same name).
const tripwireFile = "tripwires.json"

// tripwireRules is what a tenant's packs say: a set of rules, a refusal with its fixed reason, or neither (no pack pins a document).
type tripwireRules struct {
	set     *tripwire.Set
	refused string
}

// refusalNote keeps the loader's fixed reason; the tenant's own goroutine records it, so that a Record that cannot be reached at start neither stops the core nor loses the event.
type refusalNote struct{ reason string }

func (n *refusalNote) RulesRefused(_ context.Context, reason string) error {
	n.reason = reason
	return nil
}

// composeTripwireRules reads the rules of each tenant from the packs it is served: its own set when it is bound to one, else the pack source's pack.
func composeTripwireRules(ctx context.Context, in writePathIn) (map[string]tripwireRules, error) {
	if in.Parts == nil {
		return nil, nil
	}
	var source []*trustpack.Pack
	if in.Pack != nil {
		p, err := in.Pack(in.Env)
		if err != nil && !errors.Is(err, errPackNotConfigured) {
			return nil, err
		}
		if err == nil && p != nil {
			source = []*trustpack.Pack{p}
		}
	}
	out := make(map[string]tripwireRules, len(in.Parts.ExecutionPools))
	for tenant := range in.Parts.ExecutionPools {
		packs := source
		if set, bound := in.Components.PackSets[tenant]; bound {
			own, err := writePacksOfSets(map[string]packset.Set{tenant: set})
			if err != nil {
				return nil, err
			}
			packs = own
		}
		out[tenant] = tripwireRulesOf(ctx, packs)
	}
	return out, nil
}

// tripwireRulesOf loads the document of each pack and joins them. One refused document refuses them all: a tenant never runs on part of its rules.
func tripwireRulesOf(ctx context.Context, packs []*trustpack.Pack) tripwireRules {
	var sets []*tripwire.Set
	for _, p := range packs {
		files := p.LimitsFiles()
		var pinned []string
		for name := range files {
			if path.Base(name) == tripwireFile {
				pinned = append(pinned, name)
			}
		}
		if len(pinned) == 0 {
			continue
		}
		if len(pinned) > 1 {
			return tripwireRules{refused: "the pack pins more than one tripwire document"}
		}
		packID, _, _ := strings.Cut(p.Ref(), "@")
		note := &refusalNote{}
		set, err := tripwire.LoadAtStart(ctx, files, pinned[0], packID, registeredIn(p), note)
		if err != nil {
			return refusedRules(note.reason)
		}
		sets = append(sets, set)
	}
	if len(sets) == 0 {
		return tripwireRules{}
	}
	set, err := tripwire.Join(sets...)
	if err != nil {
		return tripwireRules{refused: "two packs of the tenant declare one rule id"}
	}
	return tripwireRules{set: set}
}

// refusedRules is a tenant's refused rule set with the reason that the loader gave. It always has a reason: a set with neither rules nor a reason is a tenant with no rules, and its writes would go on.
func refusedRules(reason string) tripwireRules {
	if reason == "" {
		reason = "the document was refused with no reason"
	}
	return tripwireRules{refused: reason}
}

// registeredIn says whether the pack's own registry has the capability and does not prohibit it. A registry that cannot be read has none, so every rule is refused.
func registeredIn(p *trustpack.Pack) func(capabilityID string) bool {
	reg, err := p.Registry()
	if err != nil {
		return func(string) bool { return false }
	}
	return reg.Registered
}

// tripwireClock is the platform clock as the tripwire uses it.
type tripwireClock interface {
	Now() time.Time
	After(d time.Duration) <-chan time.Time
}

// tenantTripwire is one tenant's tripwire. The grant store tells it of a stale-version void (its VoidObserver) and its goroutine sweeps; it holds the tenant's own observer, engager and recorder.
type tenantTripwire struct {
	tenant   string
	observer *tripwire.Observer // nil when the rules were refused
	engager  tripwire.Engager
	recorder tripwire.Recorder
	refusals tripwire.RefusalRecorder
	refused  string // the fixed reason; empty when the rules loaded
	noted    bool   // the refusal is on the Record; only the goroutine reads and writes it
	clock    tripwireClock
	retry    time.Duration // the wait before what failed is tried again, and the bound of the last sweep at stop
	log      *slog.Logger
	wake     chan struct{}
}

// newTenantTripwire builds the tripwire of a tenant whose packs carry rules, or refused ones. No rules is no tripwire. Rules that cannot be watched are refused rules.
func newTenantTripwire(tenant string, r tripwireRules, db tripwireDB, rec *tripwire.PGRecorder, clk tripwireClock, bound time.Duration, log *slog.Logger) *tenantTripwire {
	if r.set == nil && r.refused == "" {
		return nil
	}
	w := &tenantTripwire{tenant: tenant, refused: r.refused, recorder: rec, refusals: rec, engager: &tripwire.PGEngager{Q: db, Timeout: bound}, clock: clk, retry: bound, log: log, wake: make(chan struct{}, 1)}
	if w.refused == "" {
		o, err := tripwire.NewObserver(tenant, r.set, clk)
		if err != nil {
			w.refused = "the rules cannot be watched"
		} else {
			w.observer = o
		}
	}
	return w
}

// tripwireDB is the tenant's execution login as the tripwire uses it.
type tripwireDB interface {
	tripwire.Querier
	tripwire.Beginner
}

// ObserveStaleVersion is the VoidObserver of the grant store: it holds the event, with the tenant and the capability the grant store read, and wakes the sweep. It never waits (A1590): the event is held before the wake, so a wake that is already pending is enough.
func (w *tenantTripwire) ObserveStaleVersion(v controller.StaleVersion) {
	if w.observer == nil {
		return
	}
	if err := w.observer.Observe(tripwire.Event{TenantID: v.TenantID, Signal: tripwire.SignalStaleVersionRejections, Capability: v.CapabilityID, Principal: v.Principal, At: v.At}); err != nil {
		if w.log != nil {
			w.log.Error("tripwire: an event of another tenant was refused", "tenant_id", w.tenant) // the composition gives each grant store its own tripwire, so this is a defect of it
		}
		return
	}
	select {
	case w.wake <- struct{}{}:
	default:
	}
}

// step does what is owed now: the record of the refusal, once, or a sweep.
func (w *tenantTripwire) step(ctx context.Context) error {
	if w.refused == "" {
		return w.observer.Sweep(ctx, w.engager, w.recorder)
	}
	if w.noted {
		return nil
	}
	if err := w.refusals.RulesRefused(ctx, w.refused); err != nil {
		return err
	}
	w.noted = true
	return nil
}

// run does a step at start, at every wake, and again after the retry wait while something failed. When ctx ends it does one last bounded step, so that a clean stop leaves nothing owed.
func (w *tenantTripwire) run(ctx context.Context) {
	if w.refused != "" && w.log != nil {
		w.log.Error("tripwire rules refused: the tenant's writes are blocked", "tenant_id", w.tenant, "reason", w.refused)
	}
	for {
		var again <-chan time.Time
		if err := w.step(ctx); err != nil && ctx.Err() == nil {
			w.report(err)
			again = w.clock.After(w.retry)
		}
		select {
		case <-ctx.Done():
			last, cancel := context.WithTimeout(context.WithoutCancel(ctx), w.retry)
			defer cancel()
			if err := w.step(last); err != nil {
				w.report(err)
			}
			return
		case <-w.wake:
		case <-again:
		}
	}
}

func (w *tenantTripwire) report(err error) {
	if w.log != nil {
		w.log.Error("tripwire: an act is still owed", "tenant_id", w.tenant, "error_class", fmt.Sprintf("%T", err)) // the error text is never logged (AGENT-13)
	}
}

// startTripwires starts each tenant's goroutine and returns the function that stops them and waits for their last step.
func (e *executionSide) startTripwires(ctx context.Context) (stop func()) {
	if e == nil || len(e.Tripwires) == 0 {
		return func() {}
	}
	ctx, cancel := context.WithCancel(ctx)
	done := make(chan struct{}, len(e.Tripwires))
	for _, w := range e.Tripwires {
		go func() { w.run(ctx); done <- struct{}{} }()
	}
	return func() {
		cancel()
		for range e.Tripwires {
			<-done
		}
	}
}

// blockedWrites is the binder of a tenant whose tripwire rules were refused (A1960): at E6 its writes are not enabled, whatever its switch says. Every other question goes to the tenant's own binder.
type blockedWrites struct{ controller.Binder }

// WritesEnabled implements controller.Binder.
func (blockedWrites) WritesEnabled(context.Context, string) (bool, error) { return false, nil }
