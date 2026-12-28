package trustport

// BEN-39 P5, REQ-TRU-011's contract test (POC-FR-16; A1499; SYNTHETIC): a synthetic MODE_2 proposal, built by the core's deterministic builder and normalised through the same
// schema gate, reaches Trust as exactly the AdmittedIntent a Mode 1 intent of the same node, target and slots reaches it as. Trust, Execution and Outcome are not changed by
// this: the test drives the stored-intent adapter, the one place a document becomes Trust's input, and compares what Trust is given.

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/trust/intake"
	"github.com/Noemai-org/noema/services/core/understanding"
	"github.com/Noemai-org/noema/services/core/understanding/intentstore"
	"github.com/Noemai-org/noema/services/core/understanding/proposal"
)

const proposalPack = `{"pack_id":"work","pack_version":"1.0.0",
 "intent_nodes":[{"node_id":"work.item.move","pack":"work","pack_version":"1.0.0","subject_slot":"item","trust_profile":"work.trust.move",
   "outcome_definitions":["work.outcome.item.moved"],
   "slots":[{"name":"item","type":"Resource","resource_kind":"work.item","required":true},
            {"name":"queue","type":"Reference","required":true,"vocabulary":["REVIEW","DONE"]},
            {"name":"cap","type":"Reference","required":false,"references":"capability"}]}],
 "trust_profiles":[{"profile_id":"work.trust.move","authority":{"principal_must_own":["item"]}}],
 "outcome_definitions":[{"outcome_id":"work.outcome.item.moved"}],
 "capabilities":[{"capability_id":"work.cap.move_item","expected_outcome":"work.outcome.item.moved"}]}`

func agentSession() understanding.AgentSession {
	return understanding.AgentSession{
		Session:       understanding.Session{PrincipalID: "usr_SYNTH01", TenantID: "ten_SYNTH01", AuthnRef: "ses_7a1b", PrincipalType: "end_user", AssertedBy: "noema-poc-idp"},
		AgentID:       "agt_SYNTH01",
		DelegationRef: "dlg_SYNTH01",
		Facts:         understanding.AllAgentFacts(),
	}
}

// admittedProposal builds and admits the proposal, as the route does (P6).
func admittedProposal(t *testing.T, params string) []byte {
	t.Helper()
	b, err := proposal.NewBuilder([]byte(proposalPack))
	if err != nil {
		t.Fatal(err)
	}
	var p contracts.ActionProposalV1
	if err := json.Unmarshal([]byte(`{"request_id":"0b6f1c8e-4d7a-4b52-9a3e-2f1d5c6b7a80","capability_id":"work.cap.move_item","target_ref":"work.item:IT-7","params":`+params+`}`), &p); err != nil {
		t.Fatal(err)
	}
	raw, err := b.Build(p, agentSession(), proposal.Ref{IntentID: "int_SYNTH01", CorrelationID: "corr_SYNTH01", CreatedAt: "2026-06-01T00:00:00Z", RawRef: "recev_SYNTH01"})
	if err != nil {
		t.Fatal(err)
	}
	view, err := understanding.NewPackView([]byte(proposalPack))
	if err != nil {
		t.Fatal(err)
	}
	g, err := understanding.NewGate(1<<16, view)
	if err != nil {
		t.Fatal(err)
	}
	a, err := g.AdmitProposal(raw, agentSession(), "corr_SYNTH01", true)
	if err != nil {
		t.Fatal(err)
	}
	return a.JSON()
}

// modeOne is the Mode 1 intent of the same node, target and slots, as the model service's gate would have admitted it.
func modeOne(t *testing.T, slots string) []byte {
	t.Helper()
	return []byte(`{"schema_version":"3.0","intent_id":"int_SYNTH01","version":1,"supersedes":null,"tenant_id":"ten_SYNTH01","correlation_id":"corr_SYNTH01",
	 "created_at":"2026-06-01T00:00:00Z","principal":{"principal_id":"usr_SYNTH01","principal_type":"end_user","authn_ref":"ses_7a1b","asserted_by":"noema-poc-idp"},
	 "source":{"mode":"MODE_1","channel":"text","locale_detected":[],"asr_confidence":null,"raw_ref":"recev_SYNTH01"},"pack":{"pack_id":"work","pack_version":"1.0.0"},
	 "intent_node":"work.item.move","slots":` + slots + `,"ambiguity_flags":[],"desired_outcome_refs":["work.outcome.item.moved"],"status":"VALIDATED",
	 "sig":{"key_id":"unsigned","value":"unsigned"}}`)
}

func adapter(t *testing.T) *StoredIntents {
	t.Helper()
	id, version, nodes, err := readPack([]byte(proposalPack))
	if err != nil {
		t.Fatal(err)
	}
	return &StoredIntents{packID: id, packVersion: version, nodes: nodes}
}

func trustInput(t *testing.T, doc []byte) (intake.AdmittedIntent, error) {
	t.Helper()
	obj, agent, err := decode(doc)
	if err != nil {
		return intake.AdmittedIntent{}, err
	}
	row := intentstore.Admitted{TenantID: "ten_SYNTH01", IntentID: "int_SYNTH01", Version: 1, IntentNode: "work.item.move", IntentHash: "sha256:00", CorrelationID: "corr_SYNTH01",
		JSON: doc, LogicalResolutionEpoch: 1}
	return adapter(t).build(row, obj, agent)
}

func TestAModeTwoProposalReachesTrustAsTheSameIntent(t *testing.T) {
	for name, tc := range map[string]struct{ params, slots string }{
		"every slot": {`{"queue":"REVIEW"}`, `{"item":{"type":"Resource","status":"RESOLVED","resolved_ref":"work.item:IT-7","candidates_ref":null},
			"queue":{"type":"Reference","status":"RESOLVED","value":"REVIEW"},"cap":{"type":"Reference","status":"RESOLVED","value":"work.cap.move_item"}}`},
		"a required slot missing (Trust clarifies)": {`{}`, `{"item":{"type":"Resource","status":"RESOLVED","resolved_ref":"work.item:IT-7","candidates_ref":null},
			"cap":{"type":"Reference","status":"RESOLVED","value":"work.cap.move_item"}}`},
	} {
		t.Run(name, func(t *testing.T) {
			two, err := trustInput(t, admittedProposal(t, tc.params))
			if err != nil {
				t.Fatalf("the adapter refused the proposal intent: %v", err)
			}
			one, err := trustInput(t, modeOne(t, tc.slots))
			if err != nil {
				t.Fatal(err)
			}
			// P5b (the CONFLICT block of BEN-39 P5, alternative 1): the one member that differs is the agent's delegation, read from the stored document, which the grant signs.
			if two.Agent == nil || two.Agent.DelegationRef != "dlg_SYNTH01" || one.Agent != nil {
				t.Fatalf("the proposal carries agent %+v and the Mode 1 intent %+v; want dlg_SYNTH01 and none", two.Agent, one.Agent)
			}
			two.Agent = nil
			if !reflect.DeepEqual(one, two) {
				t.Fatalf("Trust is given\n%+v\nfor the proposal, and\n%+v\nfor the Mode 1 intent", two, one)
			}
		})
	}
}

// The adapter's own refusals hold for a proposal document too: another pack, or a document that is neither version, is not an intent Trust is given.
func TestTheAdapterRefusesAProposalDocumentItCannotRead(t *testing.T) {
	doc := admittedProposal(t, `{"queue":"REVIEW"}`)
	for name, bad := range map[string][]byte{
		"another pack":                       []byte(strings.Replace(string(doc), `"pack_version":"1.0.0"`, `"pack_version":"9.0.0"`, 1)),
		"another major":                      []byte(strings.Replace(string(doc), `"schema_version":"5.0"`, `"schema_version":"4.0"`, 1)),
		"a version 5 document from no agent": []byte(strings.Replace(string(doc), `"mode":"MODE_2"`, `"mode":"MODE_1"`, 1)),
		"a proposal under no delegation":     []byte(strings.Replace(string(doc), `"delegation_ref":"dlg_SYNTH01",`, ``, 1)),
		"an agent member on a v3 document":   []byte(strings.Replace(string(modeOne(t, `{}`)), `"asserted_by":"noema-poc-idp"`, `"asserted_by":"noema-poc-idp","agent_id":"agt_SYNTH01"`, 1)),
	} {
		if _, err := trustInput(t, bad); err == nil {
			t.Errorf("%s: given to Trust", name)
		}
	}
}

// What the store holds is what Trust is given: an ambiguity flag on a stored proposal document is material to Trust, never dropped by the read.
func TestAStoredFlagOnAProposalIsGivenToTrust(t *testing.T) {
	doc := strings.Replace(string(admittedProposal(t, `{"queue":"REVIEW"}`)), `"ambiguity_flags":[]`, `"ambiguity_flags":["SYNTHETIC_FLAG"]`, 1)
	got, err := trustInput(t, []byte(doc))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(fmt.Sprintf("%+v", got), "SYNTHETIC_FLAG") {
		t.Fatalf("the flag was dropped: %+v", got)
	}
}

// P5b: Verify holds the AdmittedIntent Trust carries to the stored one, the agent's delegation included: an intent whose delegation was dropped or changed on the way is not the stored one.
func TestTheStoredDelegationIsPartOfTheSameIntent(t *testing.T) {
	a, err := trustInput(t, admittedProposal(t, `{"queue":"REVIEW"}`))
	if err != nil {
		t.Fatal(err)
	}
	if !sameIntent(a, a) {
		t.Fatal("an intent is not the same as itself")
	}
	dropped := a
	dropped.Agent = nil
	changed := a
	changed.Agent = &intake.AgentActor{DelegationRef: "dlg_SYNTH02"}
	for name, b := range map[string]intake.AdmittedIntent{"dropped": dropped, "changed": changed} {
		if sameIntent(b, a) || sameIntent(a, b) {
			t.Errorf("a delegation %s on the way is the same intent", name)
		}
	}
}
