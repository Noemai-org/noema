package main

// A1047 (REQ-STM-001, REQ-EXE-001, REQ-PLN-002; INV-03, INV-12, INV-14, AGENT-16): the plan source is composed from the verified pack, the tenants' own Execution logins and the two bounds the
// settings give, with the step facts read from the pack's capability descriptors (v2: the timeout of the limits, the concurrency control, and the prohibited flag). No bound, no pack: the
// plan source stays a named gap. SYNTHETIC.

import (
	"context"
	"os"
	"strings"
	"testing"
)

func psV2Facts(t *testing.T) planStepFactsReader {
	t.Helper()
	raw, err := os.ReadFile("../../../../packs/fintech_v1.json")
	if err != nil {
		t.Fatal(err)
	}
	r, err := packStepFacts(psV2Pack(t), raw)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestTheV2StepFactsComeFromTheDescriptorAndNothingElse(t *testing.T) {
	r := psV2Facts(t)
	got, err := r.StepFacts(context.Background(), firstPackID("cap.create_escalation_case"))
	if err != nil || !got.AdapterExists || got.TimeoutMS <= 0 || !got.Conditional || got.Governed != nil || got.GovernedWrite {
		t.Fatalf("facts %+v, %v; want a conditional, ungoverned step with the descriptor's timeout", got, err)
	}
	if p, err := r.StepFacts(context.Background(), firstPackID("cap.transfer_funds")); err != nil || p.AdapterExists {
		t.Errorf("a prohibited capability: %+v, %v; want no adapter", p, err)
	}
	if _, err := r.StepFacts(context.Background(), firstPackID("cap.unknown")); err == nil {
		t.Error("an unknown capability was given facts")
	}
}

func TestTheCaseReasonCatalogueIsThePacks(t *testing.T) {
	raw, _ := os.ReadFile("../../../../packs/fintech_v1.json")
	c, err := reasonsFromPack(raw)
	if err != nil || !c.Has(packReasons[0]) || c.Has("NOT_A_REASON") {
		t.Fatalf("catalogue %v, %v", c, err)
	}
}

func TestWithThePackTheLoginsAndTheTwoBoundsThePlanSourceIsBuiltAndNotNamed(t *testing.T) {
	in := wpEnv(wpIn(t, "ten_aa"))
	base := in.Env
	in.Env = Env{Getenv: func(n string) string {
		switch n {
		case EnvPlanTextMaxBytes:
			return "256"
		case EnvTrustDBTimeout:
			return "1000"
		}
		return base.Getenv(n)
	}, ReadFile: os.ReadFile, ReadDir: os.ReadDir}
	w, err := buildWritePath(context.Background(), in)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(gapsOf(w), "plan source") {
		t.Errorf("gaps %q; the plan source is built", gapsOf(w))
	}
	none, _ := buildWritePath(context.Background(), wpEnv(wpIn(t, "ten_aa")))
	if !strings.Contains(gapsOf(none), "execution: plan source missing") {
		t.Errorf("with no bound the gap is %q; want the plan source named", gapsOf(none))
	}
}
