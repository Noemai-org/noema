package main

// STM-01 (A868, A891, A1046; REQ-STM-001, REQ-EXE-001, REQ-PLN-002; INV-03, INV-14, INV-16): the plan source of the write path is composed from the verified pack (its graphs, its registry and
// its descriptors at v3), the Execution logins and the two settings the Planner has; with any of them absent there is no source and the missing part is named. All data is SYNTHETIC.

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/execution/controller"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trustpack"
	"github.com/Noemai-org/noema/services/core/platform/packdoc"
	"github.com/Noemai-org/noema/services/core/platform/packload"
)

// boundCapability is the one capability of the synthetic pack that psV2Pack gives an adapter binding.
var boundCapability = firstPackID("cap.create_escalation_case")

// psV2Pack is the real synthetic pack written as a pack.v2 (its `revalidation_reads` as objects), from the bytes the manifest verified.
func psV2Pack(t *testing.T) *trustpack.Pack {
	t.Helper()
	v := workItemsVerified(t) // the frozen pack: its ungoverned writes are what this source must read without a governed declaration
	var m map[string]any
	if err := json.Unmarshal(v.Pack, &m); err != nil {
		t.Fatal(err)
	}
	for _, c := range m["capabilities"].([]any) {
		cp := c.(map[string]any)
		if cp["capability_id"] == boundCapability {
			cp["adapter_binding"] = map[string]any{"connector_ref": "con_synthetic", "command": "create_case", "param_map": map[string]any{"reason_code": "reason"}}
		}
	}
	raw, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	p, err := trustpack.LoadVerified(raw, v.ActionGraphs)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// psV1Pack is the shipped pack in its pack.v1 reading (A1049: what the core's view of a pack.v3 is): a pack with no descriptors at v3.
func psV1Pack(t *testing.T) *trustpack.Pack {
	t.Helper()
	v := tiVerified(t)
	view, _, err := packdoc.DecodeGoverned(v.Pack)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(view)
	if err != nil {
		t.Fatal(err)
	}
	p, err := trustpack.LoadVerified(raw, v.ActionGraphs)
	if err != nil {
		t.Fatal(err)
	}
	if _, v3 := p.DescriptorsV3(); v3 {
		t.Fatal("the v1 reading of the pack has descriptors at v3")
	}
	return p
}

func psPools(t *testing.T) map[string]*pgxpool.Pool {
	t.Helper()
	pool, err := pgxpool.New(context.Background(), "postgres://synthetic:synthetic@127.0.0.1:1/synthetic?pool_min_conns=0") // the pool connects lazily: nothing is dialled
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return map[string]*pgxpool.Pool{"ten_aa": pool}
}

// A1046: the write path composes the plan source itself when none was given, from the verified pack and the Execution logins; a source that was
// given is kept.
func TestTheWritePathComposesThePlanSourceFromAV2PackAndKeepsOneThatWasGiven(t *testing.T) {
	t.Parallel()
	withBounds := func(in writePathIn) writePathIn {
		base := in.Env
		in.Env = Env{Getenv: func(n string) string {
			switch n {
			case EnvTrustDBTimeout:
				return "1000"
			case EnvPlanTextMaxBytes:
				return "4096"
			}
			return base.Getenv(n)
		}, ReadFile: base.ReadFile, ReadDir: base.ReadDir}
		return in
	}
	v2 := withBounds(wpEnv(wpIn(t, "ten_aa")))
	p2 := psV2Pack(t)
	v2.Pack = func(Env) (*trustpack.Pack, error) { return p2, nil }
	w, err := buildWritePath(context.Background(), v2)
	if err != nil || strings.Contains(gapsOf(w), "plan source") {
		t.Fatalf("a v2 pack: gaps %q, err %v; want no plan source gap", gapsOf(w), err)
	}
	v1 := withBounds(wpEnv(wpIn(t, "ten_aa")))
	if w, err = buildWritePath(context.Background(), v1); err != nil || strings.Contains(gapsOf(w), "plan source") {
		t.Fatalf("a v1 pack: gaps %q, err %v; want no plan source gap (the source is composed from its v2 descriptors)", gapsOf(w), err)
	}
	given := withBounds(wpEnv(wpIn(t, "ten_aa")))
	given.Seams.Plans = sideStub{}
	if w, err = buildWritePath(context.Background(), given); err != nil || strings.Contains(gapsOf(w), "plan source") {
		t.Fatalf("a given source: gaps %q, err %v", gapsOf(w), err)
	}
}

type countingDispatcher struct{ calls int }

func (c *countingDispatcher) Dispatch(context.Context, controller.DispatchRequest) controller.TransportResult {
	c.calls++
	return controller.TransportResult{Class: controller.TransportAck2xx}
}

// A1047, REQ-EXE-011: with a v2 pack the dispatcher the write path was given is gated by the binding table of the pack's descriptors: a capability with an adapter binding is passed on, any other
// makes no call. With a v1 pack (no descriptors at v3) the given dispatcher is used as it is.
func TestTheWritePathGatesTheDispatcherByTheBindingTableOfTheV2Pack(t *testing.T) {
	t.Parallel()
	next := &countingDispatcher{}
	st := sideStub{}
	in := wpEnv(wpIn(t, "ten_aa"))
	in.Seams = writePathSeams{Dispatcher: next, Revalidator: st, Intents: st, Plans: st, Verifier: st}
	p2 := psV2Pack(t)
	in.Pack = func(Env) (*trustpack.Pack, error) { return p2, nil }
	w, err := buildWritePath(context.Background(), in)
	if err != nil {
		t.Fatal(err)
	}
	out := w.side.Controllers["ten_aa"].Out
	if got := out.Dispatch(context.Background(), controller.DispatchRequest{CapabilityID: boundCapability, Params: map[string]any{"reason_code": "X"}}); got.Class != controller.TransportAck2xx || next.calls != 1 {
		t.Fatalf("a bound capability: %+v, %d calls; want one call passed on", got, next.calls)
	}
	if got := out.Dispatch(context.Background(), controller.DispatchRequest{CapabilityID: firstPackID("cap.log_complaint_reference")}); got.Class != controller.TransportDefect || next.calls != 1 {
		t.Errorf("a capability with no binding: %+v, %d calls; want a defect and no call", got, next.calls)
	}
	v1 := wpEnv(wpIn(t, "ten_aa"))
	v1.Seams = writePathSeams{Dispatcher: next, Revalidator: st, Intents: st, Plans: st, Verifier: st}
	p1 := psV1Pack(t)
	v1.Pack = func(Env) (*trustpack.Pack, error) { return p1, nil }
	w, err = buildWritePath(context.Background(), v1)
	if err != nil || w.side.Controllers["ten_aa"].Out != controller.Dispatcher(next) {
		t.Errorf("a v1 pack: dispatcher %v, err %v; want the one given", w.side.Controllers["ten_aa"].Out, err)
	}
}

// A1401 (GW1; A1325, REQ-CAP-006): the plan source recomputes the plan the grant names with the planner Trust used, magnitudes included: a bounded capability's amount is an integer in the
// recomputed plan, as in the decision's, or the two plan hashes differ. SYNTHETIC pack.
func TestThePlanSourceOfARealPackKnowsTheMagnitudesTrustPlannedWith(t *testing.T) {
	t.Parallel()
	dir := psrcCopy(t)
	p, err := packload.Load(dir, psrcManifest, 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	pk, err := trustpack.LoadVerifiedWithLimits(p.Pack, p.ActionGraphs, p.Limits)
	if err != nil {
		t.Fatal(err)
	}
	src, err := planSourceOfPack(writePathIn{Parts: &executionParts{ExecutionPools: psPools(t)}}, pk, 4096, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if src.Magnitudes == nil {
		t.Fatal("the plan source has no magnitudes: a remedy's amount would be recomputed as text")
	}
}
