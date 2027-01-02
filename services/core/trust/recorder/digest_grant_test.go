package recorder_test

// SEC-24 slice A2130 (A2016; REQ-SEC-005, REQ-TRU-008, REQ-EXE-009; INV-03, INV-21, EC-E16; SoT §47.4; AGENT-15; SYNTHETIC data, AGENT-25): the Writer issues the grant of every step in the form of the
// ACTIVE signer. With Trust's managed signer every grant is a decision-grant.v3 signed in the digest form (a person's step, a governed step and an agent's step alike), stored, verified and
// replayed as such; with the key files it is the v1 or v2 grant it has always been. A stored grant of either kind is returned by a retry whichever signer is active now.

import (
	"context"
	"errors"
	"fmt"
	"math/rand"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/ids"
	"github.com/Noemai-org/noema/services/core/platform/signer"
	"github.com/Noemai-org/noema/services/core/trust/decide"
	"github.com/Noemai-org/noema/services/core/trust/grants"
	"github.com/Noemai-org/noema/services/core/trust/recorder"
)

func managedWorld(t *testing.T, label string) (*world, *managedKeys) {
	t.Helper()
	m := newManaged(t, label)
	return buildWorld(t, m), m
}

// threeSteps is a governed step, an agent's step and a person's plain step of one decision.
func threeSteps(t *testing.T) []grants.Step {
	gov := step(t)
	gov.Slot = &grants.GovernedSlot{Family: "zed.slot.original", SubjectRef: target, Epoch: 1}
	agent := step(t)
	agent.PlanStep = 2
	agent.Agent = &grants.AgentActor{DelegationRef: "dlg_synth01"}
	plain := step(t)
	plain.PlanStep = 3
	return []grants.Step{gov, agent, plain}
}

func TestEveryStepOfAManagedWriterIsIssuedAV3GrantThatVerifiesAndIsStored(t *testing.T) {
	w, m := managedWorld(t, "writer")
	b := evaluated(t)
	r := request(t, decision(t, decide.Allow, b), b, threeSteps(t)...)
	res, err := w.write(t, r, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.GrantsV3) != 3 || len(res.Grants) != 0 || len(res.GrantsV2) != 0 {
		t.Fatalf("the result holds %d v3, %d v2 and %d v1 grants; want three v3", len(res.GrantsV3), len(res.GrantsV2), len(res.Grants))
	}
	for i, g := range res.GrantsV3 {
		if g.SchemaVersion != "3.0" || g.Sig.KeyId != managedID {
			t.Fatalf("grant %d: version %q key %q", i, g.SchemaVersion, g.Sig.KeyId)
		}
		if err := m.V.VerifyGrantV3(g); err != nil {
			t.Fatalf("grant %d does not verify: %v", i, err)
		}
		var schema, key, value string
		if err := w.admin.QueryRow(ctx(t), `SELECT json ->> 'schema_version', sig_key_id, sig_value FROM decision_grant WHERE grant_id = $1`, string(g.GrantId)).Scan(&schema, &key, &value); err != nil {
			t.Fatal(err)
		}
		if schema != "3.0" || key != g.Sig.KeyId || value != g.Sig.Value {
			t.Fatalf("grant %d stored as %q %q %q", i, schema, key, value)
		}
	}
	if res.GrantsV3[0].SlotKey == nil || res.GrantsV3[1].ActorKind == nil || res.GrantsV3[2].SlotKey != nil || res.GrantsV3[2].ActorKind != nil {
		t.Fatalf("the slot, the agent and the plain step lost or gained members: %+v", res.GrantsV3)
	}
	// the Record: POLICY_EVALUATED (TRU-08), one DECISION_MADE and one GRANT_ISSUED for each grant, in that order; the service never saw a message of the full form
	if ev := w.events(t); len(ev) != 5 || !strings.HasPrefix(ev[0], "POLICY_EVALUATED:") || !strings.HasPrefix(ev[1], "DECISION_MADE:") {
		t.Fatalf("events %v", ev)
	}
	if m.Service.LargestMessage() > 4096 {
		t.Fatalf("the largest message %d", m.Service.LargestMessage())
	}
}

func TestARetryOfAStoredV3DecisionReturnsTheStoredGrantsAndAChangedStepIsAConflict(t *testing.T) {
	w, m := managedWorld(t, "retry")
	b := evaluated(t)
	r := request(t, decision(t, decide.Allow, b), b, threeSteps(t)...)
	first, err := w.write(t, r, true)
	if err != nil {
		t.Fatal(err)
	}
	signed := len(m.Service.Requests())
	again, err := w.write(t, r, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(again.GrantsV3) != 3 || again.GrantsV3[0].GrantId != first.GrantsV3[0].GrantId || again.GrantsV3[2].Nonce != first.GrantsV3[2].Nonce {
		t.Fatalf("a retry returned %+v; want the stored grants", again.GrantsV3)
	}
	if n := w.count(t, `SELECT count(*) FROM decision_grant`); n != 3 {
		t.Fatalf("%d grants after a retry, want 3", n)
	}
	if got := len(m.Service.Requests()); got != signed {
		t.Fatalf("a retry of a stored decision asked the key service to sign (%d requests, were %d)", got, signed)
	}
	for name, mutate := range map[string]func([]grants.Step){
		"the plain step becomes governed": func(s []grants.Step) {
			s[2].Slot = &grants.GovernedSlot{Family: "zed.slot.original", SubjectRef: target, Epoch: 1}
		},
		"the governed step becomes plain":   func(s []grants.Step) { s[0].Slot = nil },
		"the agent's delegation changes":    func(s []grants.Step) { s[1].Agent = &grants.AgentActor{DelegationRef: "dlg_synth02"} },
		"the agent's step becomes a person": func(s []grants.Step) { s[1].Agent = nil },
		"a step has other params":           func(s []grants.Step) { s[2].ParamsHash = h(9) },
	} {
		steps := threeSteps(t)
		mutate(steps)
		if _, err := w.write(t, request(t, decision(t, decide.Allow, b), b, steps...), true); !errors.Is(err, recorder.ErrDecisionConflict) {
			t.Errorf("%s: err %v, want ErrDecisionConflict", name, err)
		}
	}
}

// swapSigner makes sgn the active signer of the world's Writer, as a composition that moved from the key files to a managed key service (or back) would have it.
func swapSigner(t *testing.T, w *world, sgn grants.Signer) {
	t.Helper()
	clk := clock.NewManual(epoch)
	iss, err := grants.NewIssuer(sgn, ids.New(clk, rand.New(rand.NewSource(7))), rand.New(rand.NewSource(8)), 10*time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	w.w.Signer, w.w.Issuer = sgn, iss
}

// Mixed-version replay: a decision stored under one form is returned as stored when the other signer is active, never re-issued and never re-signed.
func TestAStoredDecisionOfEitherFormIsReturnedWhicheverSignerIsActiveNow(t *testing.T) {
	b := evaluated(t)
	// stored under the key files (a v2 and a v1 grant), read while the managed signer is active
	w := newWorld(t)
	m := newManaged(t, "mixed")
	plain := step(t)
	plain.PlanStep = 2
	steps := []grants.Step{threeSteps(t)[0], plain}
	r := request(t, decision(t, decide.Allow, b), b, steps...)
	old, err := w.write(t, r, true)
	if err != nil || len(old.GrantsV2) != 1 || len(old.Grants) != 1 {
		t.Fatalf("%+v %v", old, err)
	}
	swapSigner(t, w, m.Signer)
	back, err := w.write(t, r, true)
	if err != nil || len(back.GrantsV2) != 1 || len(back.Grants) != 1 || len(back.GrantsV3) != 0 || back.Grants[0].GrantId != old.Grants[0].GrantId {
		t.Fatalf("the stored v1 and v2 grants were not returned as stored under the managed signer: %+v %v", back, err)
	}
	if n := len(m.Service.Requests()); n != 0 {
		t.Fatalf("a retry asked the key service to sign %d times", n)
	}
	if n := w.count(t, `SELECT count(*) FROM decision_grant`); n != 2 {
		t.Fatalf("%d grants, want 2", n)
	}
	// stored under the managed signer (v3), read while the key files are active
	w2, m2 := managedWorld(t, "mixed2")
	r2 := request(t, decision(t, decide.Allow, b), b, steps...)
	stored, err := w2.write(t, r2, true)
	if err != nil || len(stored.GrantsV3) != 2 {
		t.Fatalf("%+v %v", stored, err)
	}
	swapSigner(t, w2, w2.keys)
	again, err := w2.write(t, r2, true)
	if err != nil || len(again.GrantsV3) != 2 || len(again.Grants) != 0 || len(again.GrantsV2) != 0 || again.GrantsV3[1].GrantId != stored.GrantsV3[1].GrantId {
		t.Fatalf("the stored v3 grants were not returned as stored under the key files: %+v %v", again, err)
	}
	for _, g := range again.GrantsV3 {
		if err := m2.V.VerifyGrantV3(g); err != nil {
			t.Fatalf("a replayed v3 grant does not verify: %v", err)
		}
	}
}

// A2016: a grant over the limit of the key service is written, signed and stored in the digest form; the key service never sees more than the fixed-size message.
func TestAnOversizeGrantIsWrittenThroughTheManagedSigner(t *testing.T) {
	w, m := managedWorld(t, "oversize")
	b := evaluated(t)
	big := step(t)
	big.TargetVersions = nil
	for i := 0; i < 70; i++ {
		big.TargetVersions = append(big.TargetVersions, contracts.DecisionGrantV1TargetVersionsItem{ResourceRef: contracts.CommonV1ResourceRef(fmt.Sprintf("zed.transaction:TX%05d", i)), Source: "zed.src.records", VersionToken: "v7"})
	}
	res, err := w.write(t, request(t, decision(t, decide.Allow, b), b, big), true)
	if err != nil || len(res.GrantsV3) != 1 || len(res.GrantsV3[0].TargetVersions) != 70 {
		t.Fatalf("%+v %v", res, err)
	}
	if err := m.V.VerifyGrantV3(res.GrantsV3[0]); err != nil {
		t.Fatal(err)
	}
	if m.Service.LargestMessage() > 4096 {
		t.Fatalf("the key service saw a message of %d bytes", m.Service.LargestMessage())
	}
}

// failingFrom signs for the first n calls and then fails as a key service that went down would.
type failingFrom struct {
	grants.Signer
	n, calls int
}

func (f *failingFrom) Sign(ctx context.Context, msg []byte) (string, error) {
	f.calls++
	if f.calls > f.n {
		return "", &signer.Error{Kind: signer.FailureUnavailable}
	}
	return f.Signer.Sign(ctx, msg)
}

// EC-E16, INV-03: a signer that fails at the grant, after the Decision Record was signed, leaves the whole decision unwritten: no record, no grant, no event.
func TestASigningFailureAtTheGrantWritesNothing(t *testing.T) {
	_, m := managedWorld(t, "unused")
	for name, n := range map[string]int{"at the record": 0, "at the first grant": 1, "at the second grant": 2} {
		w := newWorld(t)
		swapSigner(t, w, &failingFrom{Signer: m.Signer, n: n})
		b := evaluated(t)
		plain := step(t)
		plain.PlanStep = 2
		_, err := w.write(t, request(t, decision(t, decide.Allow, b), b, step(t), plain), true)
		if !errors.Is(err, signer.ErrUnavailable) {
			t.Errorf("%s: err %v, want a signer failure", name, err)
		}
		if got := w.count(t, recordsQ) + w.count(t, `SELECT count(*) FROM decision_grant`) + w.count(t, `SELECT count(*) FROM record_event`); got != 0 {
			t.Errorf("%s: %d rows were written", name, got)
		}
	}
}
