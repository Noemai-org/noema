package main

// EXE-13: what each tenant's packs say of the tripwire, read by the composition (REQ-EXE-008, REQ-OPS-002, REQ-SEC-004; INV-14, AGENT-16; A1721, A1960). Every document is SYNTHETIC.

import (
	"context"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trustpack"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/ids"
	"github.com/Noemai-org/noema/services/core/trust/packset"
)

func ruleIDs(r tripwireRules) []string {
	var out []string
	if r.set != nil {
		for _, x := range r.set.Rules() {
			out = append(out, x.ID)
		}
	}
	return out
}

// twProhibited is a capability the tests' pack registers as prohibited.
func twProhibited(t *testing.T) string {
	t.Helper()
	reg, err := twPack(t, func(string) map[string]string { return nil }).Registry()
	if err != nil || len(reg.Prohibited()) == 0 {
		t.Fatalf("no prohibited capability: %v", err)
	}
	return reg.Prohibited()[0]
}

func TestThePinnedDocumentIsTheOnlySourceOfATenantsRules(t *testing.T) {
	t.Parallel()
	one := func(id string) string { return twDoc(id, "syn.trip.first") }
	empty := func(id string) string {
		return `{"schema_version":"1.0","pack_id":"` + id + `","label":"SYNTHETIC","owner":"Founder","values_version":1,"source":"s","rules":[]}`
	}
	for name, c := range map[string]struct {
		files   func(id string) map[string]string
		rules   []string
		refused string
	}{
		"no document":           {files: func(string) map[string]string { return map[string]string{"synthetic/limits/other.json": `{}`} }},
		"one document":          {files: func(id string) map[string]string { return map[string]string{twDocPath: one(id)} }, rules: []string{"syn.trip.first"}},
		"a document of no rule": {files: func(id string) map[string]string { return map[string]string{twDocPath: empty(id)} }, refused: "the document has no rule"},
		"a mistyped capability": {files: func(id string) map[string]string {
			return map[string]string{twDocPath: strings.Replace(one(id), twCap, twCap+"x", 1)}
		}, refused: "rule 0 is on a capability the pack does not register"},
		"a capability the pack prohibits": {files: func(id string) map[string]string {
			return map[string]string{twDocPath: strings.Replace(one(id), twCap, twProhibited(t), 1)}
		}, refused: "rule 0 is on a capability the pack does not register"},
		"an empty file":  {files: func(string) map[string]string { return map[string]string{twDocPath: ``} }, refused: "the document is not exactly the contract"},
		"another pack's": {files: func(string) map[string]string { return map[string]string{twDocPath: one("other")} }, refused: "the document header is not the contract's, or it is another pack's"},
		"two documents": {files: func(id string) map[string]string {
			return map[string]string{twDocPath: one(id), "synthetic/b/tripwires.json": one(id)}
		}, refused: "the pack pins more than one tripwire document"},
	} {
		got := tripwireRulesOf(twCtx(t), []*trustpack.Pack{twPack(t, c.files)})
		if !reflect.DeepEqual(ruleIDs(got), c.rules) || got.refused != c.refused || (got.set != nil && got.refused != "") {
			t.Errorf("%s: rules %v, refused %q; want %v, %q", name, ruleIDs(got), got.refused, c.rules, c.refused)
		}
	}
}

// A pack whose registry cannot be read registers nothing, so no rule of it loads (AGENT-16).
func TestARegistryThatCannotBeReadRegistersNothing(t *testing.T) {
	t.Parallel()
	if registeredIn(&trustpack.Pack{})(twCap) {
		t.Fatal("a pack that was never loaded registers a capability")
	}
}

// Two packs of one tenant: their rules are one set, one rule id in both is refused, and one refused document refuses all: a tenant never runs on part of its rules.
func TestTheRulesOfATenantsPacksAreOneSetOrNone(t *testing.T) {
	t.Parallel()
	pack := func(doc func(string) string) *trustpack.Pack {
		return twPack(t, func(id string) map[string]string { return map[string]string{twDocPath: doc(id)} })
	}
	a, b, bad := pack(twRule("syn.trip.first")), pack(twRule("syn.trip.second")), pack(func(string) string { return `{` })
	if got := tripwireRulesOf(twCtx(t), []*trustpack.Pack{a, b}); !reflect.DeepEqual(ruleIDs(got), []string{"syn.trip.first", "syn.trip.second"}) || got.refused != "" {
		t.Errorf("two packs: %v, %q", ruleIDs(got), got.refused)
	}
	if got := tripwireRulesOf(twCtx(t), []*trustpack.Pack{a, a}); got.set != nil || got.refused != "two packs of the tenant declare one rule id" {
		t.Errorf("one id twice: %v, %q", ruleIDs(got), got.refused)
	}
	for _, packs := range [][]*trustpack.Pack{{a, bad}, {bad, a}} {
		if got := tripwireRulesOf(twCtx(t), packs); got.set != nil || got.refused != "the document is not exactly the contract" {
			t.Errorf("a refused one of two: %v, %q", ruleIDs(got), got.refused)
		}
	}
}

// A tenant bound to a pack set has the rules of that set only; a tenant with none has the pack source's.
func TestATenantHasTheRulesOfThePacksItIsServed(t *testing.T) {
	t.Parallel()
	v := tiVerified(t)
	id, _, _ := strings.Cut(wpRef(t), "@")
	members := map[string][]byte{"pack": v.Pack, "limits:" + twDocPath: []byte(twDoc(id, "syn.trip.bound"))}
	for name, b := range v.ActionGraphs {
		members["graph:"+name] = b
	}
	source := twPack(t, func(id string) map[string]string { return map[string]string{twDocPath: twDoc(id, "syn.trip.source")} })
	in := writePathIn{Parts: &executionParts{ExecutionPools: map[string]*pgxpool.Pool{twA: nil, twB: nil}}, Pack: func(Env) (*trustpack.Pack, error) { return source, nil }}
	in.Components.PackSets = map[string]packset.Set{twA: routeSet(t, map[string]map[string][]byte{id + "@1": members})}
	got, err := composeTripwireRules(twCtx(t), in)
	if err != nil {
		t.Fatal(err)
	}
	if a, b := ruleIDs(got[twA]), ruleIDs(got[twB]); !reflect.DeepEqual(a, []string{"syn.trip.bound"}) || !reflect.DeepEqual(b, []string{"syn.trip.source"}) {
		t.Fatalf("rules %v and %v", a, b)
	}
	in.Pack = func(Env) (*trustpack.Pack, error) { return nil, errPackNotConfigured }
	if got, err = composeTripwireRules(twCtx(t), in); err != nil || got[twB].set != nil || got[twB].refused != "" {
		t.Fatalf("no pack source: %+v, %v; want no rules", got[twB], err)
	}
}

// The process starts each tenant's tripwire and stops it: with a refused document the whole core still composes, and the refusal is in the log (A1960).
func TestTheCoreStartsWithARefusedRuleSetAndSaysSo(t *testing.T) {
	t.Parallel()
	e := fullEnv(t)
	clk := clock.NewManual(time.Date(2026, 12, 24, 9, 0, 0, 0, time.UTC))
	log := &twLog{}
	d := productionDeps()
	d.StandingStart = noStandingStart
	d.WorkerDial = mcWorkerDeps(new([]string), nil, false).WorkerDial
	d.Surfaces.Recovery = &sfReader{}
	wire := d.WireTrust
	d.WireTrust = func(in trustWiringIn) (trustWired, error) { // as in the whole-core test: a synthetic set stands for the bindings Postgres would hold
		w, err := wire(in)
		if err != nil {
			return w, err
		}
		v := tiVerified(t)
		id, _, _ := strings.Cut(wpRef(t), "@")
		members := map[string][]byte{"pack": v.Pack, "limits:" + twDocPath: []byte(`{`)}
		for name, b := range v.ActionGraphs {
			members["graph:"+name] = b
		}
		w.PackSets = map[string]packset.Set{fullTenant: routeSet(t, map[string]map[string][]byte{id + "@1": members})}
		return w, nil
	}
	p, err := newProcess(context.Background(), mcEnvOf(e), clk, ids.New(clk, nil), log, d)
	if err != nil {
		t.Fatalf("a refused rule set stopped the core: %v", err)
	}
	eventually(t, "the refusal is in the log", func() bool { return strings.Contains(log.String(), "tripwire rules refused") })
	p.Close() // it waits for the last step, which cannot reach a database here
	if !strings.Contains(log.String(), fullTenant) {
		t.Fatalf("the log names no tenant: %s", log)
	}
}
