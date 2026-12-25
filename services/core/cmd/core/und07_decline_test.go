package main

// UND-07 (REQ-INT-005, REQ-CAP-002, REQ-EXP-002; INV-03, INV-19; US-10, US-22, PUS-03): a request the pack does not cover, or one for a prohibited capability, is refused before anything about a
// target is read, and the person who asked is told so in the pack's own words. Real, over a migrated PostgreSQL: the composed evidence gate, the T1 to T15 intake with the shipped pack's capability registry
// and scope, the Recorder, the write runner and the composed explainer, which signs and appends as itself. Doubles: the Interpreter, the stored intent and the enterprise's reads, which are counted.
// The declined sentences are SYNTHETIC and are written by the test: the shipped pack has none yet, and no text lives in code.

import (
	"context"
	"encoding/json"
	"errors"
	"math/rand"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/internal/recordsig"
	"github.com/Noemai-org/noema/services/core/orchestrator"
	"github.com/Noemai-org/noema/services/core/orchestrator/investigations"
	explainerport "github.com/Noemai-org/noema/services/core/orchestrator/portadapters/explainer"
	trustport "github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trust"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trustpack"
	"github.com/Noemai-org/noema/services/core/platform/ids"
	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/trust/decide"
	"github.com/Noemai-org/noema/services/core/trust/intake"
)

const (
	und07Intent = "int_UND07A"
	und07Corr   = "corr_UND07A"
	und07Inv    = "inv_UND07A"
	und07Input  = "recev_US18U7"
)

// declineStory is one refused request: the node and the capability of its stored intent, and the template key and sentence the pack words the refusal with (both empty for a pack that words none).
type declineStory struct{ node, capability, key, text string }

type und07Interpreter struct{}

func (und07Interpreter) Interpret(context.Context, orchestrator.Session, orchestrator.Turn) (orchestrator.Interpretation, error) {
	return orchestrator.Interpretation{Kind: orchestrator.Admitted, IntentRef: und07Intent + "@1"}, nil
}

type und07Admissions struct{}

func (und07Admissions) Lookup(_ context.Context, s orchestrator.Session, _ string) (orchestrator.Admission, error) {
	return orchestrator.Admission{EventType: "INPUT_RECEIVED", TenantID: s.TenantID, PrincipalID: s.PrincipalID, CorrelationID: und07Corr, RequestID: us18Turn.RequestID}, nil
}

// countedReads is the enterprise's side: a refused request must never reach it.
type countedReads struct{ n int }

func (c *countedReads) Read(context.Context, orchestrator.Session, string) (orchestrator.EvidenceRef, error) {
	c.n++
	return orchestrator.EvidenceRef{SnapshotID: "evs_AA1"}, nil
}

// und07Nodes reads from the shipped pack the node that has no outcome and a prohibited capability of the pack: nothing here spells either.
func und07Nodes(t *testing.T) (uncovered, prohibited string) {
	t.Helper()
	var doc struct {
		Nodes []struct {
			ID       string   `json:"node_id"`
			Outcomes []string `json:"outcome_definitions"`
		} `json:"intent_nodes"`
		Capabilities []struct {
			ID         string `json:"capability_id"`
			Prohibited bool   `json:"prohibited"`
		} `json:"capabilities"`
	}
	if err := json.Unmarshal(wpPackBytes(t), &doc); err != nil {
		t.Fatal(err)
	}
	for _, n := range doc.Nodes {
		if len(n.Outcomes) == 0 {
			uncovered = n.ID
		}
	}
	for _, c := range doc.Capabilities {
		if c.Prohibited {
			prohibited = c.ID
		}
	}
	if uncovered == "" || prohibited == "" {
		t.Fatalf("the pack: uncovered node %q, prohibited capability %q", uncovered, prohibited)
	}
	return uncovered, prohibited
}

func und07Refuse(t *testing.T, s declineStory) (*us18World, *countedReads, orchestrator.Result, error) {
	t.Helper()
	w := newUS18World(t, us18Terms{})
	doc := `{"intent_id":"` + und07Intent + `","tenant_id":"` + confTenant + `","correlation_id":"` + und07Corr + `","version":1,"status":"VALIDATED","intent_node":"` + s.node + `","slots":{}}`
	if _, err := w.admin.Exec(deadline(t), `INSERT INTO admitted_intent (tenant_id, intent_id, version, intent_node, intent_hash, correlation_id, json, created_at) VALUES ($1, $2, 1, $3, $4, $5, $6::jsonb, now())`,
		confTenant, und07Intent, s.node, us18Hash("declined"), und07Corr, doc); err != nil {
		t.Fatal(err)
	}
	gen := ids.New(w.clk, rand.New(rand.NewSource(7)))
	app := &chain.Appender{Clock: w.clk, IDs: gen, Signers: recordsig.For(t, w.admin, "us18", nil, us18Signers()...)}
	svc := w.service(app, gen)
	pack, err := wpPack(t)(Env{})
	if err != nil {
		t.Fatal(err)
	}
	caps, err := trustpack.NewCapabilities(pack, syntheticEscalationGraph)
	if err != nil {
		t.Fatal(err)
	}
	scope, err := trustpack.NewScope(pack)
	if err != nil {
		t.Fatal(err)
	}
	svc.Ports.Intents = &us18Trust{intent: intake.AdmittedIntent{TenantID: confTenant, IntentID: und07Intent, Version: 1, IntentNode: s.node, IntentHash: us18Hash("declined"), CorrelationID: und07Corr,
		PrincipalID: us18User, RequestedCapability: s.capability, View: decide.IntentView{Version: 1}}}
	svc.Ports.Capabilities, svc.Ports.Scope = caps, scope

	st := &investigations.Store{Pool: w.orchestrator, Appender: app, Inputs: us18Inputs{}}
	if _, _, err := st.Start(deadline(t), us18Session, investigations.StartRequest{InvestigationID: und07Inv, CorrelationID: und07Corr, InputReceivedRef: und07Input}); err != nil {
		t.Fatal(err)
	}
	tab, err := orchestrator.LoadTable()
	if err != nil {
		t.Fatal(err)
	}
	reads := &countedReads{}
	run, err := orchestrator.NewWriteRunner(&orchestrator.Machine{Table: tab}, orchestrator.Ports{Interpreter: und07Interpreter{},
		Evidence: evidenceGate{Intents: svc.Ports.Intents, Capabilities: caps, Scope: scope}.before(reads),
		Trust:    trustport.Port{Evaluator: svc, Intents: svc.Ports.Intents, Records: us18NoRecords{}}, Explainer: und07Explainer(t, w, s),
		Recorder: &orchestratorRecorder{stores: map[string]*investigations.Store{confTenant: st}}, Admissions: und07Admissions{}},
		orchestrator.WritePorts{Executor: w, Verifier: w, Journal: us18Journal{}, Bindings: us18NoBindings{}}, orchestrator.WriteConfig{MaxDispatchesPerKey: orchestrator.PERDMaxDispatchesPerKey})
	if err != nil {
		t.Fatal(err)
	}
	turn := us18Turn
	turn.InvestigationID, turn.CorrelationID, turn.InputReceivedRef = und07Inv, und07Corr, und07Input
	res, err := run.RunWrite(deadline(t), us18Session, turn)
	return w, reads, res, err
}

// und07Explainer is the composed explainer with the explainer's own login and key; its templates are the pack's and, when the story has one, the declined sentence.
func und07Explainer(t *testing.T, w *us18World, s declineStory) orchestrator.Explainer {
	t.Helper()
	e := explainerSettingsFor(t)
	e[EnvExplainerNoWriteOutcome] = us18Pack.NoWriteOutcome
	logins := e[EnvExplainerDSNDir]
	if err := os.Remove(filepath.Join(logins, confTenant)); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(logins, confTenant), []byte(w.explainerDSN+"\n"), 0o400); err != nil {
		t.Fatal(err)
	}
	in := explainerInput(t, e)
	in.TrustLogins, in.Clock, in.IDs = map[string]*pgxpool.Pool{confTenant: w.trust}, w.clk, ids.New(w.clk, rand.New(rand.NewSource(71)))
	uncovered, _ := und07Nodes(t)
	in.Seams.Templates = shippedTexts(tiVerified(t).Limits, func(texts map[string]string) {
		delete(texts, uncovered+"/REJECT_OUT_OF_SCOPE") // the pack may word its refusals: each story states its own
		delete(texts, uncovered+"/REJECT_OUT_OF_SCOPE/advice_do")
		if s.key != "" {
			delete(texts, s.key+"/advice_do")
			texts[s.key] = s.text
		}
	})
	ex, gaps, closer, err := buildExplainer(context.Background(), in)
	if err != nil || ex == nil || len(gaps) > 0 {
		t.Fatalf("explainer %v, gaps %v, %v", ex, gaps, err)
	}
	t.Cleanup(closer)
	return explainerport.Port{Explainer: ex}
}

func TestUND07ARefusedRequestReadsNothingAndIsAnsweredInThePacksWords(t *testing.T) {
	t.Parallel()
	uncovered, prohibited := und07Nodes(t)
	const text = "SYNTHETIC: this service can look into one kind of request, and it cannot do what was asked."
	for name, c := range map[string]struct {
		declineStory
		reason string
	}{
		"a request the pack does not cover (US-10, PUS-03)": {declineStory{uncovered, "", uncovered + "/REJECT_OUT_OF_SCOPE", text}, "OUT_OF_SCOPE"},
		"a prohibited capability (US-22)":                   {declineStory{us18Pack.IntentNode, prohibited, us18Pack.NoWriteOutcome + "/REJECT_PROHIBITED_CAPABILITY", text}, "PROHIBITED_CAPABILITY"},
		"a pack that words no refusal":                      {declineStory{node: uncovered}, "OUT_OF_SCOPE"},
	} {
		t.Run(name, func(t *testing.T) {
			w, reads, res, err := und07Refuse(t, c.declineStory)
			if err != nil || res.Investigation.State != "REJECTED" || res.Answer != c.text {
				t.Errorf("state %s, answer %q, %v; want REJECTED and the pack's sentence %q", res.Investigation.State, res.Answer, err, c.text)
			}
			if reads.n != 0 {
				t.Errorf("the enterprise was read %d times before the refusal; want none", reads.n)
			}
			if n := w.count(`SELECT count(*) FROM decision_record WHERE outcome = 'REJECT' AND json -> 'reason_codes' = jsonb_build_array($1::text)`, c.reason); n != 1 || w.events("DECISION_MADE") != 1 {
				t.Errorf("%d REJECT records with %s, %d DECISION_MADE events; want one of each", n, c.reason, w.events("DECISION_MADE"))
			}
			if n := w.count(`SELECT count(*) FROM evidence_item`) + w.count(`SELECT count(*) FROM context_snapshot`) + w.count(`SELECT count(*) FROM decision_grant`); n != 0 || w.executed != 0 {
				t.Errorf("%d evidence, snapshot and grant rows, %d dispatches; want none", n, w.executed)
			}
			rendered := 0
			if c.text != "" {
				rendered = 1
			}
			if got := w.events("EXPLANATION_RENDERED"); got != rendered || w.events("EXPLANATION_BLOCKED") != 0 {
				t.Errorf("%d EXPLANATION_RENDERED and %d EXPLANATION_BLOCKED events; want %d and none", got, w.events("EXPLANATION_BLOCKED"), rendered)
			}
			w.chainVerifies()
		})
	}
}

// The gate asks only what T4 and T5 ask. What Trust would not refuse there is read as before, another principal's intent is left to the reads' own refusal, and an answer the gate cannot get reads nothing.
func TestUND07TheEvidenceGateReadsNothingOnlyForWhatTrustRefuses(t *testing.T) {
	t.Parallel()
	uncovered, prohibited := und07Nodes(t)
	pack, err := wpPack(t)(Env{})
	if err != nil {
		t.Fatal(err)
	}
	caps, err := trustpack.NewCapabilities(pack, syntheticEscalationGraph)
	if err != nil {
		t.Fatal(err)
	}
	scope, err := trustpack.NewScope(pack)
	if err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string]struct {
		node, capability, principal, ref string
		reads                            int
		wantErr                          bool
	}{
		"in scope, no capability":     {us18Pack.IntentNode, "", us18User, und07Intent + "@1", 1, false},
		"in scope, a write it offers": {us18Pack.IntentNode, us18Pack.Capability, us18User, und07Intent + "@1", 1, false},
		"not covered":                 {uncovered, "", us18User, und07Intent + "@1", 0, false},
		"prohibited":                  {us18Pack.IntentNode, prohibited, us18User, und07Intent + "@1", 0, false},
		"a capability nobody has":     {us18Pack.IntentNode, strings.ToUpper(prohibited), us18User, und07Intent + "@1", 0, false},
		"another principal's":         {uncovered, "", "usr_other", und07Intent + "@1", 1, false},
		"an intent that is not there": {uncovered, "", us18User, "int_NOSUCH@1", 0, true},
		"not a reference":             {uncovered, "", us18User, "nonsense", 1, false},
	} {
		reads := &countedReads{}
		g := evidenceGate{Capabilities: caps, Scope: scope, Intents: &us18Trust{intent: intake.AdmittedIntent{TenantID: confTenant, IntentID: und07Intent, Version: 1, IntentNode: c.node, PrincipalID: c.principal,
			CorrelationID: und07Corr, RequestedCapability: c.capability}}}
		ref, err := g.before(reads).Read(deadline(t), us18Session, c.ref)
		if (err != nil) != c.wantErr || reads.n != c.reads || (c.reads == 0 && ref != (orchestrator.EvidenceRef{})) {
			t.Errorf("%s: %+v, %v, %d reads; want %d reads, error %v and no snapshot when nothing is read", name, ref, err, reads.n, c.reads, c.wantErr)
		}
	}
}

// The composition puts the gate in front of whichever reads it built, and builds none for a process that has none or whose Trust is not built.
func TestUND07TheCompositionPutsTheGateInFrontOfItsReads(t *testing.T) {
	t.Parallel()
	uncovered, _ := und07Nodes(t)
	pack, err := wpPack(t)(Env{})
	if err != nil {
		t.Fatal(err)
	}
	caps, err := trustpack.NewCapabilities(pack, syntheticEscalationGraph)
	if err != nil {
		t.Fatal(err)
	}
	scope, err := trustpack.NewScope(pack)
	if err != nil {
		t.Fatal(err)
	}
	gate := evidenceGate{Capabilities: caps, Scope: scope, Intents: &us18Trust{intent: intake.AdmittedIntent{TenantID: confTenant, IntentID: und07Intent, Version: 1, IntentNode: uncovered, PrincipalID: us18User}}}
	env := Env{Getenv: func(string) string { return "" }}
	for name, c := range map[string]struct {
		gate  evidenceGate
		reads int
	}{"Trust is built": {gate, 0}, "Trust is not built": {evidenceGate{}, 1}} {
		reads, comps := &countedReads{}, Components{}
		comps.Ports.Evidence = reads
		if err := composeEvidenceAdapters(env, nil, nil, nil, evidenceFromTrust{Gate: c.gate}, &comps); err != nil {
			t.Fatal(err)
		}
		if _, err := comps.Ports.Evidence.Read(deadline(t), us18Session, und07Intent+"@1"); err != nil || reads.n != c.reads {
			t.Errorf("%s: %d reads, %v; want %d", name, reads.n, err, c.reads)
		}
	}
	none := Components{}
	if err := composeEvidenceAdapters(env, nil, nil, nil, evidenceFromTrust{Gate: gate}, &none); err != nil || none.Ports.Evidence != nil {
		t.Errorf("no reads: %v, %v; want none, so readiness names them", none.Ports.Evidence, err)
	}
}

// A gate that lost one of its ports, and a session with no tenant or no principal, read nothing and say so (UND-07; INV-12, INV-18): the gate never falls back to the reads behind it.
func TestUND07AGateWithAPortMissingOrNoSessionReadsNothing(t *testing.T) {
	t.Parallel()
	_, prohibited := und07Nodes(t)
	pack, err := wpPack(t)(Env{})
	if err != nil {
		t.Fatal(err)
	}
	caps, err := trustpack.NewCapabilities(pack, syntheticEscalationGraph)
	if err != nil {
		t.Fatal(err)
	}
	scope, err := trustpack.NewScope(pack)
	if err != nil {
		t.Fatal(err)
	}
	intents := &us18Trust{intent: intake.AdmittedIntent{TenantID: confTenant, IntentID: und07Intent, Version: 1, IntentNode: us18Pack.IntentNode, PrincipalID: us18User, RequestedCapability: prohibited}}
	noTenant, noPrincipal := us18Session, us18Session
	noTenant.TenantID, noPrincipal.PrincipalID = "", ""
	for name, c := range map[string]struct {
		gate evidenceGate
		s    orchestrator.Session
		want error
	}{
		"no intents":      {evidenceGate{Capabilities: caps, Scope: scope}, us18Session, errGatePort},
		"no capabilities": {evidenceGate{Intents: intents, Scope: scope}, us18Session, errGatePort},
		"no scope":        {evidenceGate{Intents: intents, Capabilities: caps}, us18Session, errGatePort},
		"no tenant":       {evidenceGate{Intents: intents, Capabilities: caps, Scope: scope}, noTenant, orchestrator.ErrNoSession},
		"no principal":    {evidenceGate{Intents: intents, Capabilities: caps, Scope: scope}, noPrincipal, orchestrator.ErrNoSession},
	} {
		reads := &countedReads{}
		if ref, err := c.gate.before(reads).Read(deadline(t), c.s, und07Intent+"@1"); !errors.Is(err, c.want) || reads.n != 0 || ref != (orchestrator.EvidenceRef{}) {
			t.Errorf("%s: %+v, %v, %d reads; want %v and nothing read", name, ref, err, reads.n, c.want)
		}
	}
}
