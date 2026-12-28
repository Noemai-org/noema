package interpreterport_test

// UND-GW1, A1361 (REQ-INT-001, REQ-INT-002, REQ-TRU-016; INV-02, INV-12, INV-14; AGENT-09, AGENT-10): one tenant, several packs. The pack of a turn is the one the conversation declared, chosen by
// the port's Packs for the session's tenant, and it is never read from the text or from the model. The compile request carries that pack's reference; the required slots are that pack's.
// An unbound or unknown pack is refused before anything is sent. SYNTHETIC.

import (
	"context"
	"errors"
	"testing"

	"github.com/Noemai-org/noema/services/core/orchestrator"
	interpreterport "github.com/Noemai-org/noema/services/core/orchestrator/portadapters/interpreter"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/understanding/interpreter"
)

type fixedRequired map[string][]string

func (f fixedRequired) RequiredSlots(node string) ([]string, bool) { r, ok := f[node]; return r, ok }

// packTable is the Packs of the test: per tenant, the packs it is bound to.
type packTable map[string]map[string]interpreterport.Pack

func (p packTable) Select(tenantID, declared string) (interpreterport.Pack, error) {
	set := p[tenantID]
	if declared == "" && len(set) == 1 {
		for _, only := range set {
			return only, nil
		}
	}
	if pk, ok := set[declared]; ok && declared != "" {
		return pk, nil
	}
	return interpreterport.Pack{}, interpreterport.ErrPackRef
}

func multiPack(t *testing.T, w *world, packs interpreterport.Packs, f func(context.Context, interpreter.Input) (interpreter.Result, error)) *interpreterport.Port {
	t.Helper()
	p, err := interpreterport.New(interpreterport.Config{Sessions: w.sess, Interpreter: fnInterpreter(f), Clock: clock.NewManual(now), Packs: packs, Admissions: w.adm})
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func twoPacks(t *testing.T) packTable {
	t.Helper()
	real, err := interpreterport.RequiredFromPack(pack(t))
	if err != nil {
		t.Fatal(err)
	}
	return packTable{"ten_demo": {
		"alpha@1.0.0": {Ref: "alpha@1.0.0", Required: real},
		"beta@2.0.0":  {Ref: "beta@2.0.0", Required: fixedRequired{}}, // describes no node: any admitted node is an error for it
	}, "ten_solo": {"alpha@1.0.0": {Ref: "alpha@1.0.0", Required: real}}}
}

func TestTheCompileRequestCarriesTheDeclaredPacksReferenceAndItsRequiredSlots(t *testing.T) {
	w := newWorld(t, proposal(nil))
	var got []string
	port := multiPack(t, w, twoPacks(t), func(ctx context.Context, in interpreter.Input) (interpreter.Result, error) {
		got = append(got, in.Request.PackRef)
		return stubInterpreter{w: w}.Interpret(ctx, in)
	})
	tn := turn("hello")
	tn.PackRef = "alpha@1.0.0"
	r, err := port.Interpret(context.Background(), tenant, tn)
	if err != nil || r.Kind != orchestrator.Admitted {
		t.Fatalf("%+v %v", r, err)
	}
	tn.PackRef = "beta@2.0.0"
	if _, err := port.Interpret(context.Background(), tenant, tn); !errors.Is(err, interpreterport.ErrPack) {
		t.Fatalf("the other pack describes no such node: %v, want ErrPack", err)
	}
	if len(got) != 2 || got[0] != "alpha@1.0.0" || got[1] != "beta@2.0.0" {
		t.Fatalf("the compile requests named %v", got)
	}
}

func TestAPackTheTenantIsNotBoundToIsRefusedAndNothingIsSent(t *testing.T) {
	w := newWorld(t, proposal(nil))
	called := 0
	port := multiPack(t, w, twoPacks(t), func(context.Context, interpreter.Input) (interpreter.Result, error) {
		called++
		return interpreter.Result{}, nil
	})
	for name, declared := range map[string]string{"another vertical": "gamma@1.0.0", "another version": "alpha@9.9.9", "none for a tenant with two": ""} {
		tn := turn("hello")
		tn.PackRef = declared
		if _, err := port.Interpret(context.Background(), tenant, tn); !errors.Is(err, interpreterport.ErrPackRef) {
			t.Errorf("%s: %v, want ErrPackRef", name, err)
		}
	}
	if called != 0 || w.sess.calls != 0 || len(w.adm.asked) != 0 {
		t.Fatalf("a refused pack reached the Interpreter (%d), the session resolver (%d) or the Record (%d)", called, w.sess.calls, len(w.adm.asked))
	}
}

func TestATenantWithOnePackNeedsNoDeclarationAndIsServedByThatPack(t *testing.T) {
	w := newWorld(t, proposal(nil))
	var got string
	port := multiPack(t, w, twoPacks(t), func(ctx context.Context, in interpreter.Input) (interpreter.Result, error) {
		got = in.Request.PackRef
		return stubInterpreter{w: w}.Interpret(ctx, in)
	})
	solo := orchestrator.Session{TenantID: "ten_solo", PrincipalID: "usr_88213", Role: "member"}
	w.adm.out.TenantID = "ten_solo"
	w.sess.out.Session.TenantID = "ten_solo"
	if _, err := port.Interpret(context.Background(), solo, turn("hello")); err != nil || got != "alpha@1.0.0" {
		t.Fatalf("%q %v", got, err)
	}
}

func TestNewTakesPacksOrOnePackNeverBoth(t *testing.T) {
	w := newWorld(t, proposal(nil))
	real, _ := interpreterport.RequiredFromPack(pack(t))
	cfg := interpreterport.Config{Sessions: w.sess, Interpreter: fnInterpreter(nil), Clock: clock.NewManual(now), Admissions: w.adm}
	both := cfg
	both.Packs, both.PackRef, both.Required = twoPacks(t), packRef, real
	if _, err := interpreterport.New(both); !errors.Is(err, interpreterport.ErrNotUsable) {
		t.Fatalf("both: %v", err)
	}
	if _, err := interpreterport.New(cfg); !errors.Is(err, interpreterport.ErrNotUsable) {
		t.Fatalf("neither: %v", err)
	}
}

func TestALegacySinglePackPortRefusesAnotherDeclaredPack(t *testing.T) {
	w := newWorld(t, proposal(nil))
	tn := turn("hello")
	tn.PackRef = "alpha@1.0.0"
	if _, err := w.port.Interpret(context.Background(), tenant, tn); !errors.Is(err, interpreterport.ErrPackRef) {
		t.Fatalf("%v, want ErrPackRef", err)
	}
	tn.PackRef = packRef
	if r, err := w.port.Interpret(context.Background(), tenant, tn); err != nil || r.Kind != orchestrator.Admitted {
		t.Fatalf("the port's own pack: %+v %v", r, err)
	}
}
