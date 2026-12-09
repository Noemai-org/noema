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
)

// boundCapability is the one capability of the synthetic pack that psV2Pack gives an adapter binding.
const boundCapability = "fin.cap.create_escalation_case"

// psV2Pack is the real synthetic pack written as a pack.v2 (its `revalidation_reads` as objects), from the bytes the manifest verified.
func psV2Pack(t *testing.T) *trustpack.Pack {
	t.Helper()
	v := tiVerified(t)
	var m map[string]any
	if err := json.Unmarshal(v.Pack, &m); err != nil {
		t.Fatal(err)
	}
	m["schema_version"] = "2.0"
	for _, c := range m["capabilities"].([]any) {
		cp := c.(map[string]any)
		if cp["capability_id"] == boundCapability {
			cp["adapter_binding"] = map[string]any{"connector_ref": "con_synthetic", "command": "create_case", "param_map": map[string]any{"reason_code": "reason"}}
		}
		if reads, ok := cp["revalidation_reads"].([]any); ok {
			objs := make([]any, len(reads))
			for i, r := range reads {
				objs[i] = map[string]any{"name": r, "comparison": "EQUALS_GRANT"}
			}
			cp["revalidation_reads"] = objs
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

func psPools(t *testing.T) map[string]*pgxpool.Pool {
	t.Helper()
	pool, err := pgxpool.New(context.Background(), "postgres://synthetic:synthetic@127.0.0.1:1/synthetic?pool_min_conns=0") // the pool connects lazily: nothing is dialled
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return map[string]*pgxpool.Pool{"ten_aa": pool}
}

func psIn(t *testing.T) planSourceIn {
	return planSourceIn{Pack: psV2Pack(t), Pools: psPools(t), ReadTimeout: time.Second, TextBound: 4096}
}

// A source is composed when every part is there, and it is the plan source of the controller's port.
func TestThePlanSourceIsComposedFromAV2PackTheExecutionLoginsAndTheTwoBounds(t *testing.T) {
	src, gaps, err := planSourceOver(psIn(t))
	if err != nil || src == nil || len(gaps) != 0 {
		t.Fatalf("source %v, gaps %v, err %v; want a source and no gap", src, gaps, err)
	}
	if _, ok := src.(planSource); !ok {
		t.Errorf("source is %T; want the plan source", src)
	}
}

// Each absent part gives no source and is named, in fixed text with no value (AGENT-16): nothing is defaulted.
func TestAnAbsentPartGivesNoPlanSourceAndIsNamed(t *testing.T) {
	cases := map[string]struct {
		mutate func(*planSourceIn)
		want   string
	}{
		"no pack":               {func(in *planSourceIn) { in.Pack = nil }, needPack},
		"no Execution login":    {func(in *planSourceIn) { in.Pools = nil }, needExecutionLogins},
		"no read bound":         {func(in *planSourceIn) { in.ReadTimeout = 0 }, needPlanReadBound},
		"no text bound":         {func(in *planSourceIn) { in.TextBound = 0 }, needPlanTextBound},
		"a pack with no v3 set": {func(in *planSourceIn) { in.Pack = tiPack(t) }, needV3Descriptors},
	}
	for name, c := range cases {
		in := psIn(t)
		c.mutate(&in)
		src, gaps, err := planSourceOver(in)
		if err != nil || src != nil || len(gaps) != 1 || gaps[0] != c.want {
			t.Errorf("%s: source %v, gaps %v, err %v; want no source and %q", name, src, gaps, err, c.want)
		}
	}
	if _, _, err := planSourceOver(func() planSourceIn { in := psIn(t); in.TextBound = -1; return in }()); err == nil {
		t.Error("a negative text bound was accepted")
	}
	for _, g := range []string{needExecutionLogins, needPlanReadBound, needV3Descriptors} {
		if strings.ContainsAny(g, "=/") {
			t.Errorf("gap %q carries a value or a path", g)
		}
	}
}

// A1046: the write path composes the plan source itself when none was given, from the verified pack and the Execution logins; a pack.v1 leaves it a named gap, and a source that was
// given is kept.
func TestTheWritePathComposesThePlanSourceFromAV2PackAndKeepsOneThatWasGiven(t *testing.T) {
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
	if w, err = buildWritePath(context.Background(), v1); err != nil || !strings.Contains(gapsOf(w), "plan source") {
		t.Fatalf("a v1 pack: gaps %q, err %v; want the plan source named", gapsOf(w), err)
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
	if got := out.Dispatch(context.Background(), controller.DispatchRequest{CapabilityID: "fin.cap.route_to_internal_owner"}); got.Class != controller.TransportDefect || next.calls != 1 {
		t.Errorf("a capability with no binding: %+v, %d calls; want a defect and no call", got, next.calls)
	}
	v1 := wpEnv(wpIn(t, "ten_aa"))
	v1.Seams = writePathSeams{Dispatcher: next, Revalidator: st, Intents: st, Plans: st, Verifier: st}
	w, err = buildWritePath(context.Background(), v1)
	if err != nil || w.side.Controllers["ten_aa"].Out != controller.Dispatcher(next) {
		t.Errorf("a v1 pack: dispatcher %v, err %v; want the one given", w.side.Controllers["ten_aa"].Out, err)
	}
}
