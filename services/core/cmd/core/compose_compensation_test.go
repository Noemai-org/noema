package main

// RES-04 (REQ-RES-004; INV-03, INV-16, INV-19): the write path puts the compensation read in front of the revalidator it was given. SYNTHETIC.

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/evidence/layer"
	"github.com/Noemai-org/noema/services/core/evidence/readseal"
	"github.com/Noemai-org/noema/services/core/execution/controller"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/orchestrator"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trustpack"
	"github.com/Noemai-org/noema/services/core/trust/reconcile"
)

// passRevalidator is an inner revalidator that passes every write and counts its calls.
type passRevalidator struct{ calls *int }

func (p passRevalidator) Revalidate(context.Context, controller.Grant, controller.PlanStep) (controller.Revalidation, error) {
	*p.calls++
	return controller.Revalidation{Passed: true}, nil
}

// With no Evidence composed the target cannot be read, so every write the pack does not list is an error at E7 (the grant is then void), never a pass.
func TestTheComposedWritePathReadsTheCompensationBeforeTheRevalidator(t *testing.T) {
	calls := 0
	in, st := wpEnv(wpIn(t, "ten_aa", "ten_bb")), sideStub{}
	in.Seams = writePathSeams{Dispatcher: st, Revalidator: passRevalidator{&calls}, Intents: st, Plans: st, Verifier: st}
	w, err := buildWritePath(context.Background(), in)
	if err != nil || len(w.side.Controllers) != 2 {
		t.Fatalf("write path %v, err %v", w, err)
	}
	pack, err := in.Pack(in.Env)
	if err != nil {
		t.Fatal(err)
	}
	for tenant, ctl := range w.side.Controllers {
		g := controller.Grant{TenantID: tenant, PrincipalID: rcvUser, CorrelationID: rcvCorr, TargetRef: packResourceKind + ":" + rcvRecordID, PackVersion: pack.Ref()}
		rev, err := ctl.Reval.Revalidate(rcvCtx(t), g, controller.PlanStep{CapabilityID: r4Governed(t), GovernedWrite: true})
		if err == nil || rev.Passed || calls != 0 {
			t.Errorf("%s: revalidation %+v, err %v, %d inner calls; want an error before the inner revalidator is asked", tenant, rev, err, calls)
		}
	}
}

// fakeTarget answers a fresh read with what it holds and keeps who asked.
type fakeTarget struct {
	got   readseal.FreshRead
	err   error
	asked *[]orchestrator.Session
}

func (f fakeTarget) Fresh(_ context.Context, s orchestrator.Session, _, _ string) (readseal.FreshRead, error) {
	*f.asked = append(*f.asked, s)
	return f.got, f.err
}

// settledRead is a read whose target is as the grant's evidence was: classified, every source KNOWN, at version 7.
func settledRead(mutate func(*readseal.FreshRead)) readseal.FreshRead {
	r := readseal.FreshRead{Class: readseal.Classified{ReconciliationID: "rec_AA11", Classification: "SUCCESS_CONFIRMED"}, Versions: map[string]string{"acme.src.primary": "7"},
		Items: []layer.Item{{Source: "acme.src.primary", Status: contracts.EnumsV1FactStatusKNOWN}, {Source: "acme.src.second", Status: contracts.EnumsV1FactStatusUNKNOWN}}}
	if mutate != nil {
		mutate(&r)
	}
	return r
}

func compGrant() controller.Grant {
	return controller.Grant{TenantID: "ten_aa", PrincipalID: "usr_aa", CorrelationID: "corr_AA11", TargetRef: "acme.thing:T1", PackVersion: "acme@1.0.0",
		TargetVersions: []controller.TargetVersion{{ResourceRef: "acme.thing:T1", Source: "acme.src.primary", VersionToken: "7"}}}
}

// REQ-RES-004, INV-19: what each fresh read means for a write the pack does not list. Only a settled, unmoved target reaches the inner revalidator.
func TestWhatAFreshReadMeansForTheWrite(t *testing.T) {
	status := func(i int, s contracts.EnumsV1FactStatus) func(*readseal.FreshRead) {
		return func(r *readseal.FreshRead) { r.Items[i].Status = s }
	}
	class := func(c string) func(*readseal.FreshRead) {
		return func(r *readseal.FreshRead) { r.Class.Classification = c }
	}
	pendingFinality := func(r *readseal.FreshRead) { r.Class.Classification = string(reconcile.FinalityPending) }
	const pass, void, refuse = "pass", "void", "error"
	for name, tc := range map[string]struct {
		read   func(*readseal.FreshRead)
		grant  func(*controller.Grant)
		err    error
		want   string
		change string
	}{
		"settled and unmoved":                 {want: pass},
		"settled, finality pending":           {read: pendingFinality, want: pass},
		"rejected":                            {read: class("REJECTED_CONFIRMED"), want: pass},
		"compensated":                         {read: class("COMPENSATION_CONFIRMED"), want: void, change: controller.FactCompensation},
		"compensated, under the stored name":  {read: class("REVERSED_CONFIRMED"), want: void, change: controller.FactCompensation},
		"compensation pending":                {read: class("COMPENSATION_PENDING"), want: refuse},
		"a contradiction":                     {read: class("CONTRADICTORY_STATE"), want: refuse},
		"an unknown outcome":                  {read: class("EXECUTION_OUTCOME_UNKNOWN"), want: refuse},
		"a possible duplicate":                {read: class("POSSIBLE_DUPLICATE"), want: refuse},
		"partial":                             {read: class("PARTIAL"), want: refuse},
		"an uncertain order":                  {read: class("EVENT_ORDER_UNCERTAIN"), want: refuse},
		"insufficient evidence":               {read: class("INSUFFICIENT_EVIDENCE"), want: refuse},
		"no classification":                   {read: class(""), want: refuse},
		"a name that is not a classification": {read: class("REVERSED"), want: refuse},
		"an open convergence window":          {read: func(r *readseal.FreshRead) { r.Class.WaitUntil = 1 }, want: refuse},
		"the read failed":                     {err: errors.New("synthetic"), want: refuse},
		"a source is unavailable":             {read: status(1, contracts.EnumsV1FactStatusUNAVAILABLE), want: refuse},
		"a source is stale":                   {read: status(1, contracts.EnumsV1FactStatusSTALE), want: refuse},
		"a source is ambiguous":               {read: status(1, contracts.EnumsV1FactStatusAMBIGUOUS), want: refuse},
		"a source contradicts itself":         {read: status(1, contracts.EnumsV1FactStatusCONTRADICTORY), want: refuse},
		"a source is not authorised":          {read: status(1, contracts.EnumsV1FactStatusUNAUTHORIZED), want: refuse},
		"a status that does not exist":        {read: status(1, "SURE"), want: refuse},
		"the target's own source is unknown":  {read: status(0, contracts.EnumsV1FactStatusUNKNOWN), want: refuse},
		"nothing was read":                    {read: func(r *readseal.FreshRead) { r.Items = nil }, want: refuse},
		"no version":                          {read: func(r *readseal.FreshRead) { r.Versions = nil }, want: refuse},
		"the version moved":                   {read: func(r *readseal.FreshRead) { r.Versions["acme.src.primary"] = "8" }, want: void, change: factTargetVersion},
		"the grant has no version":            {grant: func(g *controller.Grant) { g.TargetVersions = nil }, want: refuse},
		"the version is another resource's":   {grant: func(g *controller.Grant) { g.TargetVersions[0].ResourceRef = "acme.thing:T2" }, want: refuse},
		"another tenant's grant":              {grant: func(g *controller.Grant) { g.TenantID = "ten_bb" }, want: refuse},
		"a target of another kind":            {grant: func(g *controller.Grant) { g.TargetRef = "acme.other:T1" }, want: refuse},
		"a target that is no reference":       {grant: func(g *controller.Grant) { g.TargetRef = "" }, want: refuse},
		"a pack that is not served":           {grant: func(g *controller.Grant) { g.PackVersion = "acme@2.0.0" }, want: refuse},
		"no pack":                             {grant: func(g *controller.Grant) { g.PackVersion = "" }, want: refuse},
	} {
		calls, asked, g := 0, []orchestrator.Session{}, compGrant()
		if tc.grant != nil {
			tc.grant(&g)
		}
		r := compensationRevalidator{inner: passRevalidator{&calls}, allowed: map[string]doubtSteps{"acme@1.0.0": {frozen: []string{"acme.cap.ok"}, unknown: []string{"acme.cap.ok"}}},
			targets: map[string][]kindReads{"ten_aa": {{kind: "acme.thing", reads: fakeTarget{got: settledRead(tc.read), err: tc.err, asked: &asked}}}}}
		rev, err := r.Revalidate(context.Background(), g, controller.PlanStep{CapabilityID: "acme.cap.write"})
		got := pass
		switch {
		case err != nil:
			got = refuse
		case !rev.Passed:
			got = void
		}
		if got != tc.want || (calls == 1) != (tc.want == pass) {
			t.Errorf("%s: %s (%+v, %v), %d inner calls; want %s", name, got, rev, err, calls, tc.want)
		}
		if tc.change != "" && (len(rev.ChangedFacts) != 1 || rev.ChangedFacts[0] != tc.change) {
			t.Errorf("%s: changed facts %v; want %s", name, rev.ChangedFacts, tc.change)
		}
		for _, s := range asked {
			if s.TenantID != "ten_aa" || s.PrincipalID != "usr_aa" {
				t.Errorf("%s: read as %+v; want the grant's own tenant and principal (INV-12)", name, s)
			}
		}
	}
}

// A1965: a listed write is stopped by an observed compensation and by nothing else the read finds; a governed write whose target moved is left to its own revalidator, which names the pack's facts; a second reader's doubt or compensation counts.
func TestTheAllowListTheGovernedWriteAndASecondReader(t *testing.T) {
	calls, asked := 0, []orchestrator.Session{}
	target := func(m func(*readseal.FreshRead)) kindReads {
		return kindReads{kind: "acme.thing", reads: fakeTarget{got: settledRead(m), asked: &asked}}
	}
	moved := func(r *readseal.FreshRead) { r.Versions["acme.src.primary"] = "8" }
	reversed := func(r *readseal.FreshRead) { r.Class.Classification = "COMPENSATION_CONFIRMED" }
	doubtful := func(r *readseal.FreshRead) { r.Class.Classification = "PARTIAL" }
	with := func(reads ...kindReads) compensationRevalidator {
		calls, asked = 0, nil
		return compensationRevalidator{inner: passRevalidator{&calls}, allowed: map[string]doubtSteps{"acme@1.0.0": {frozen: []string{"acme.cap.ok"}, unknown: []string{"acme.cap.ok"}}}, targets: map[string][]kindReads{"ten_aa": reads}}
	}
	ctx, g, write := context.Background(), compGrant(), controller.PlanStep{CapabilityID: "acme.cap.write"}

	listed := controller.PlanStep{CapabilityID: "acme.cap.ok"}
	if rev, err := with(target(reversed)).Revalidate(ctx, g, listed); err != nil || rev.Passed || calls != 0 || !slices.Equal(rev.ChangedFacts, []string{controller.FactCompensation}) {
		t.Errorf("listed, compensated: %+v, %v, %d inner calls; want a changed state", rev, err, calls)
	}
	if rev, err := with(target(doubtful), target(reversed)).Revalidate(ctx, g, listed); err != nil || rev.Passed || calls != 0 {
		t.Errorf("listed, a doubt then a compensation: %+v, %v; want a changed state", rev, err)
	}
	unread := target(nil)
	unread.reads = fakeTarget{err: errors.New("synthetic"), asked: &asked}
	for name, k := range map[string]kindReads{"doubtful": target(doubtful), "moved": target(moved), "settled": target(nil), "not readable": unread} {
		if rev, err := with(k).Revalidate(ctx, g, listed); err != nil || !rev.Passed || calls != 1 || len(asked) != 1 {
			t.Errorf("listed, %s: %+v, %v, %d inner calls, %d reads; want one read and the inner answer", name, rev, err, calls, len(asked))
		}
	}
	if rev, err := with().Revalidate(ctx, g, listed); !errors.Is(err, controller.ErrNoTargetReader) || rev.Passed || calls != 0 {
		t.Errorf("listed, nothing reads the target: %+v, %v, %d inner calls; want it refused (EL on noema#1665)", rev, err, calls)
	}
	for _, unwired := range []error{readseal.ErrNotWired, readseal.ErrNotFreshReader} { // a reader that is not one is the same gap, and no doubt about the state
		calls = 0
		r := with(kindReads{kind: "acme.thing", reads: fakeTarget{err: fmt.Errorf("SYNTHETIC: %w", unwired), asked: &asked}})
		if rev, err := r.Revalidate(ctx, g, listed); !errors.Is(err, controller.ErrNoTargetReader) || rev.Passed || calls != 0 {
			t.Errorf("listed, %v: %+v, %v, %d inner calls; want it refused", unwired, rev, err, calls)
		}
	}
	governed := controller.PlanStep{CapabilityID: "acme.cap.write", GovernedWrite: true}
	if rev, err := with(target(moved)).Revalidate(ctx, g, governed); err != nil || !rev.Passed || calls != 1 {
		t.Errorf("governed, moved: %+v, %v, %d inner calls; want its own revalidator asked", rev, err, calls)
	}
	if rev, err := with(target(reversed)).Revalidate(ctx, g, governed); err != nil || rev.Passed || calls != 0 {
		t.Errorf("governed, compensated: %+v, %v, %d inner calls; want a changed state", rev, err, calls)
	}
	if rev, err := with(target(doubtful), target(reversed)).Revalidate(ctx, g, write); err != nil || rev.Passed || calls != 0 {
		t.Errorf("a doubt then a compensation: %+v, %v; want a changed state", rev, err)
	}
	other := target(doubtful)
	other.kind = "acme.other"
	if rev, err := with(other, target(nil)).Revalidate(ctx, g, write); err != nil || !rev.Passed || len(asked) != 1 {
		t.Errorf("a reader of another kind: %+v, %v, %d reads; want only the target's own kind asked", rev, err, len(asked))
	}
	if _, err := with(target(nil), target(doubtful)).Revalidate(ctx, g, write); err == nil || calls != 0 {
		t.Errorf("one settled reader and one doubtful: err %v, %d inner calls; want an error", err, calls)
	}
}

// A2119, A2048 (INV-20; US-14): a step that a pack lets go on while the outcome is not known (its case steps) never goes out on a target that a contradiction freezes: only the pack's list for a frozen target does.
func TestAStepAllowedInAnUnknownOutcomeNeverGoesOutOnAFrozenTarget(t *testing.T) {
	for class, passes := range map[string]bool{"EXECUTION_OUTCOME_UNKNOWN": true, "CONTRADICTORY_STATE": false} {
		calls, asked := 0, []orchestrator.Session{}
		read := settledRead(func(r *readseal.FreshRead) { r.Class.Classification = class })
		r := compensationRevalidator{inner: passRevalidator{&calls}, allowed: map[string]doubtSteps{"acme@1.0.0": {unknown: []string{"acme.cap.case_step"}}},
			targets: map[string][]kindReads{"ten_aa": {{kind: "acme.thing", reads: fakeTarget{got: read, asked: &asked}}}}}
		rev, err := r.Revalidate(context.Background(), compGrant(), controller.PlanStep{CapabilityID: "acme.cap.case_step"})
		if rev.Passed != passes || (err == nil) != passes || (calls == 1) != passes {
			t.Errorf("%s: %+v, %v, %d inner calls; want passed %v", class, rev, err, calls, passes)
		}
	}
}

// compEvidence is an Evidence adapter that reads one kind for one tenant; nothing is dialled.
func compEvidence(tenant, kind string) *readseal.Adapter {
	return &readseal.Adapter{TenantID: tenant, ResourceKind: kind}
}

// INV-12, A1396: the reads are found per tenant and kind in the stand-in's router and in the held reads in front of it.
func TestTheFreshReadersAreEachTenantsOwn(t *testing.T) {
	base := tenantEvidence{"ten_aa": compEvidence("ten_aa", "acme.thing"), "ten_cc": nil}
	kinds := func(e orchestrator.Evidence) string {
		var out []string
		targets, known := freshTargetsOf(e)
		if !known {
			return "not known"
		}
		for tenant, ks := range targets {
			for _, k := range ks {
				out = append(out, tenant+"/"+k.kind)
			}
		}
		slices.Sort(out)
		return strings.Join(out, " ")
	}
	held := map[string]map[string]orchestrator.Evidence{"ten_aa": {"n1": compEvidence("ten_aa", "beta.record")}, "ten_bb": {"n1": compEvidence("ten_bb", "beta.record")}}
	for name, tc := range map[string]struct {
		e    orchestrator.Evidence
		want string
	}{
		"the router":       {base, "ten_aa/acme.thing"},
		"the held reads":   {routedEvidence{base: base, byNode: held}, "ten_aa/acme.thing ten_aa/beta.record ten_bb/beta.record"},
		"held reads alone": {routedEvidence{byNode: held}, "ten_aa/beta.record ten_bb/beta.record"},
		"behind the gate":  {evidenceGate{base: routedEvidence{base: base, byNode: held}}, "ten_aa/acme.thing ten_aa/beta.record ten_bb/beta.record"},
		"none":             {nil, ""},
		"another wrapper":  {hiddenEvidence{base}, "not known"},
		"behind the held":  {routedEvidence{base: hiddenEvidence{base}, byNode: held}, "not known"},
		"inside a tenant":  {tenantEvidence{"ten_aa": hiddenEvidence{base["ten_aa"]}}, "not known"},
		"inside a node":    {routedEvidence{base: base, byNode: map[string]map[string]orchestrator.Evidence{"ten_aa": {"n1": hiddenEvidence{base["ten_aa"]}}}}, "not known"},
		"an empty tenant":  {tenantEvidence{"ten_aa": nil}, ""},
	} {
		if got := kinds(tc.e); got != tc.want {
			t.Errorf("%s: %q; want %q", name, got, tc.want)
		}
	}
}

// hiddenEvidence is a port in front of the readers that the check before a write does not know.
type hiddenEvidence struct{ orchestrator.Evidence }

// REQ-RES-004, INV-20: a write path is not built over readers its check cannot see; without them it would let a write out after a compensation, and no one would know (SR2 on noema#1830).
func TestAWritePathIsNotBuiltOverReadersItsCheckCannotSee(t *testing.T) {
	v, calls := tiVerified(t), 0
	pack, err := trustpack.LoadVerifiedWithLimits(v.Pack, v.ActionGraphs, v.Limits)
	if err != nil {
		t.Fatal(err)
	}
	base := tenantEvidence{"ten_aa": compEvidence("ten_aa", "acme.thing")}
	if _, err := writePathRevalidatorOf(passRevalidator{&calls}, hiddenEvidence{base}, []*trustpack.Pack{pack}); !errors.Is(err, errCompensationPort) {
		t.Errorf("a port that hides its readers: %v; want the write path refused", err)
	}
	r, err := writePathRevalidatorOf(passRevalidator{&calls}, evidenceGate{base: base}, []*trustpack.Pack{pack})
	if err != nil || len(r.(compensationRevalidator).targets["ten_aa"]) != 1 {
		t.Errorf("behind the gate: %+v, %v; want the tenant's one reader", r, err)
	}
}

// A794, INV-16: the allow-list is the served pack's own; an absent revalidator stays absent, so the gap that names it stays; a limits file that cannot be read stops the process.
func TestTheAllowListIsThePacksOwn(t *testing.T) {
	v := workItemsVerified(t)
	want := []string{r4Capability(t, "APPEND_EVIDENCE"), r4Capability(t, "LOG_REFERENCE")} // the pack allows nothing (A2119), so a copy of it gets a list, and the handoff steps the list must name
	slices.Sort(want)
	steps := r4Steps(t, v.Pack, want...)
	load := func(limits map[string][]byte) *trustpack.Pack {
		p, err := trustpack.LoadVerifiedWithLimits(steps, v.ActionGraphs, limits)
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	full, none, shipped := load(r4Listed(t, v.Limits, want...)), load(nil), load(v.Limits)
	calls := 0
	r, err := writePathRevalidatorOf(passRevalidator{&calls}, nil, []*trustpack.Pack{full})
	if err != nil {
		t.Fatal(err)
	}
	if got := r.(compensationRevalidator).allowed[full.Ref()].frozen; !slices.Equal(got, want) {
		t.Errorf("allowed %v; want the pack's own %v", got, want)
	}
	if r, err := writePathRevalidatorOf(passRevalidator{&calls}, nil, []*trustpack.Pack{shipped}); err != nil || !slices.Equal(slices.Sorted(slices.Values(r.(compensationRevalidator).allowed[shipped.Ref()].frozen)), slices.Sorted(slices.Values(allowedOf(t, v)))) {
		t.Errorf("the shipped pack: %+v, %v; want the pack's own list", r, err)
	}
	if r, err = writePathRevalidatorOf(passRevalidator{&calls}, nil, []*trustpack.Pack{none}); err != nil || len(r.(compensationRevalidator).allowed[none.Ref()].frozen) != 0 {
		t.Errorf("a pack with no limits: %+v, %v; want nothing allowed", r, err)
	}
	caseSteps := []string{r4Capability(t, "CREATE_WORK_ITEM"), r4Capability(t, "ROUTE_WORK_ITEM"), r4Capability(t, "APPEND_EVIDENCE")} // A2048: they go on in a doubt that freezes nothing, listed or not
	slices.Sort(caseSteps)
	if got := r.(compensationRevalidator).allowed[none.Ref()].unknown; !slices.Equal(got, caseSteps) {
		t.Errorf("steps in a doubt that freezes nothing %v; want the case steps %v and no other", got, caseSteps)
	}
	if _, err := writePathRevalidatorOf(passRevalidator{&calls}, nil, []*trustpack.Pack{full, none}); !errors.Is(err, errWritePackConflict) {
		t.Errorf("one reference with two lists: %v; want a conflict", err)
	}
	if _, err := writePathRevalidatorOf(passRevalidator{&calls}, nil, []*trustpack.Pack{load(map[string][]byte{"limits/x.json": []byte(`{}`)})}); err == nil {
		t.Error("a limits file that is not one was accepted")
	}
	served := tiVerified(t) // the shipped pack: no list and no case step, so nothing goes on in any doubt (A2309)
	p, err := trustpack.LoadVerifiedWithLimits(served.Pack, served.ActionGraphs, served.Limits)
	if err != nil {
		t.Fatal(err)
	}
	if r, err := writePathRevalidatorOf(passRevalidator{&calls}, nil, []*trustpack.Pack{p}); err != nil || len(r.(compensationRevalidator).allowed[p.Ref()].frozen)+len(r.(compensationRevalidator).allowed[p.Ref()].unknown) != 0 {
		t.Errorf("the shipped pack: %+v, %v; want no step allowed in any doubt", r, err)
	}
	if r, err := writePathRevalidatorOf(nil, nil, []*trustpack.Pack{full}); err != nil || r != nil {
		t.Errorf("no revalidator: %v, %v; want none", r, err)
	}
}
