package reconstruct

// BEN-39 P11 (REQ-AUD-001, REQ-AUD-003; INV-21, AGENT-13): a Mode 2 correlation is reconstructable into its sections. Its request is the PROPOSAL_RECEIVED the edge appended
// Record-first (record-event.v6, written at "6.0"), as a Mode 1 request is its INPUT_RECEIVED. The REQUEST item names the proposal by identifiers only: never a hash of the body, the
// params or the stated reasoning, never the replay key of the signature and never the key list it was checked against. The rows are built by the chain's own Body and Hash and
// verified by chain.VerifyRows, as payload_build_test.go builds them; nothing is mocked and no database is read. SYNTHETIC data only (AGENT-25).

import (
	"fmt"
	"regexp"
	"sort"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/platform/crypto"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

const (
	m2Tenant    = "ten_synth01"
	m2Corr      = "corr_m2synth01"
	m2Principal = "end_user:usr_SYNTH01" // the represented principal is the actor of a PROPOSAL_RECEIVED (record-event.v6); the agent never is
	// m2Proposal is a minted proposal id (a ULID body) whose body holds a run of five digits: it is the event's object_ref, so the Record cites it and it is served as written.
	m2Proposal = "prp_01JF00000ABCDEFGHJKMNPQRST"
)

type m2Event struct {
	by, actor, typ, ref string
	payload             map[string]any
}

// m2Chain is memChain with the actor named per event: the actor of a Mode 2 event is the principal, not the emitter. Each row extends the one before it as the appender would.
func m2Chain(t *testing.T, evs []m2Event) []chain.Row {
	t.Helper()
	prev := chain.GenesisHash(m2Tenant)
	at := time.Date(2026, 12, 20, 9, 0, 0, 0, time.UTC)
	var rows []chain.Row
	for i, e := range evs {
		ph, canon, err := chain.PayloadHash(e.payload)
		if err != nil {
			t.Fatal(err)
		}
		ce := chain.Event{TenantID: m2Tenant, CorrelationID: m2Corr, WrittenBy: e.by, Actor: e.actor, EventType: e.typ, ObjectRef: e.ref, Payload: e.payload}
		id := fmt.Sprintf("recev_m2%04d", i)
		body := chain.Body(ce, id, int64(i+1), prev, ph, at.Add(time.Duration(i)*time.Second))
		hash, err := chain.Hash(prev, body)
		if err != nil {
			t.Fatal(err)
		}
		bodyJSON, err := crypto.CanonicalJSON(body)
		if err != nil {
			t.Fatal(err)
		}
		sv, _ := body["schema_version"].(string)
		row := chain.Row{Seq: int64(i + 1), EventID: id, PrevHash: prev, Hash: hash, WrittenBy: e.by, Actor: e.actor, EventType: e.typ, ObjectRef: e.ref, PayloadHash: ph,
			CorrelationID: m2Corr, SchemaVersion: sv, Body: string(bodyJSON)}
		if s, ok := canon.(string); ok {
			row.Payload = &s
		}
		rows = append(rows, row)
		prev = hash
	}
	return rows
}

// m2Received is a SYNTHETIC ProposalReceivedPayload with every member record-event.v6 defines, as the gateway writes it.
func m2Received() map[string]any {
	return map[string]any{
		"proposal_id": m2Proposal, "request_id": "0f6b2c3e-1a2b-4c3d-8e9f-0a1b2c3d4e5f", "agent_id": "agt_SYNTH01", "kid": "agk_SYNTH01", "delegation_ref": "dlg_SYNTH01",
		"capability_id": "synth.cap.move_to_review", "target_ref": "synth.item:ITEM001",
		"body_sha256": "sha256:" + hex64("1"), "params_sha256": "sha256:" + hex64("2"), "stated_reasoning_sha256": "sha256:" + hex64("3"),
		"signature_sha256": "sha256:" + hex64("4"), "key_list_digest": "sha256:" + hex64("5"), "key_list_generation": num(3), "assurance": "SESSION",
		"agent_verification": map[string]any{"facts": []any{"SIGNATURE_VALID", "KEY_BOUND_TO_TOKEN", "KEY_BOUND_TO_AGENT", "FRESHNESS_VALID", "AUDIENCE_MATCH",
			"TENANT_MATCH", "DELEGATION_PRESENT", "DELEGATION_UNEXPIRED", "DELEGATION_UNREVOKED"}},
	}
}

func hex64(c string) string {
	out := ""
	for len(out) < 64 {
		out += c
	}
	return out
}

// m2Story is a Mode 2 span: the proposal received, a repeat of it, the decision, and a key-list transition the edge wrote under the same correlation.
func m2Story() []m2Event {
	dedup := map[string]any{"proposal_id": m2Proposal, "request_id": "0f6b2c3e-1a2b-4c3d-8e9f-0a1b2c3d4e5f", "agent_id": "agt_SYNTH01",
		"original_event_id": "recev_m20000", "body_sha256": "sha256:" + hex64("1")}
	keys := map[string]any{"from_state": "VALID", "to_state": "VALID", "digest": "sha256:" + hex64("6"), "generation": num(4)}
	return []m2Event{
		{"core-edge", m2Principal, "PROPOSAL_RECEIVED", m2Proposal, m2Received()},
		{"core-edge", m2Principal, "PROPOSAL_DEDUPLICATED", m2Proposal, dedup},
		{"core-trust", "core-trust", "DECISION_MADE", "dec_synth0001", map[string]any{"decision_outcome": "ALLOW", "decision_id": "dec_synth0001"}},
		{"core-edge", "core-edge", "AGENT_KEY_LIST_STATE_CHANGED", "agk_SYNTH01", keys},
	}
}

type m2Body struct {
	Events []struct {
		EventType     string `json:"event_type"`
		SchemaVersion string `json:"schema_version"`
	} `json:"events"`
	Sections []struct {
		Kind  string           `json:"kind"`
		Items []map[string]any `json:"items"`
	} `json:"sections"`
}

func m2Served(t *testing.T, story []m2Event) m2Body {
	t.Helper()
	res := served(t, m2Chain(t, story), m2Tenant, m2Corr, Options{})
	var b m2Body
	if err := decodeNumbers(res.Body, &b); err != nil {
		t.Fatal(err)
	}
	return b
}

func m2Section(b m2Body, kind string) []map[string]any {
	for _, s := range b.Sections {
		if s.Kind == kind {
			return s.Items
		}
	}
	return nil
}

// The span is what the chain writes: the three Mode 2 types at "6.0" and the decision at "3.0". The test is about that span, so it says so.
func TestTheMode2SpanCarriesItsProposalEventsAtMajorSix(t *testing.T) {
	b := m2Served(t, m2Story())
	got := map[string]string{}
	for _, e := range b.Events {
		got[e.EventType] = e.SchemaVersion
	}
	want := map[string]string{"PROPOSAL_RECEIVED": "6.0", "PROPOSAL_DEDUPLICATED": "6.0", "DECISION_MADE": "3.0", "AGENT_KEY_LIST_STATE_CHANGED": "6.0"}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s written at %q, want %q", k, got[k], v)
		}
	}
}

// REQ-AUD-003: the REQUEST section of a Mode 2 reconstruction is its PROPOSAL_RECEIVED, with the basis of a principal's action, citing the event.
func TestTheRequestOfAMode2ReconstructionIsItsProposalReceived(t *testing.T) {
	items := m2Section(m2Served(t, m2Story()), secRequest)
	if len(items) != 1 {
		t.Fatalf("REQUEST holds %d items, want the one PROPOSAL_RECEIVED: %v", len(items), items)
	}
	it := items[0]
	if it["record_event_id"] != "recev_m20000" || it["object_ref"] != m2Proposal || it["basis"] != basisPrincipal {
		t.Errorf("REQUEST item %v: want event recev_m20000, object %s, basis %s", it, m2Proposal, basisPrincipal)
	}
}

// AGENT-13: the REQUEST item names the proposal by identifiers only, exactly these keys. No hash (body, params, reasoning), no signature replay key, no key list digest or
// generation, no assurance, no verification facts and no target are served from it, and a stored member the projection does not list is never served.
func TestTheRequestOfAProposalServesItsIdentifiersAndNothingElse(t *testing.T) {
	story := m2Story()
	story[0].payload["stated_reasoning"] = "SYNTHETIC reasoning text"
	story[0].payload["signature"] = "SYNTHETICsig"
	story[0].payload["token"] = "SYNTHETICtok"
	items := m2Section(m2Served(t, story), secRequest)
	if len(items) != 1 {
		t.Fatalf("REQUEST holds %d items, want 1", len(items))
	}
	f, _ := items[0]["facts"].(map[string]any)
	var keys []string
	for k := range f {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	want := []string{"agent_id", "capability_id", "delegation_ref", "kid", "proposal_id", "request_id"}
	if fmt.Sprint(keys) != fmt.Sprint(want) {
		t.Fatalf("REQUEST facts %v, want exactly %v", keys, want)
	}
	if f["proposal_id"] != m2Proposal || f["agent_id"] != "agt_SYNTH01" || f["kid"] != "agk_SYNTH01" || f["delegation_ref"] != "dlg_SYNTH01" || f["capability_id"] != "synth.cap.move_to_review" {
		t.Errorf("REQUEST facts %v", f)
	}
}

// AGENT-13: the caller's request id is a UUID the agent chose; it is masked where it holds a run of five digits, as every scalar fact is. The proposal id is minted and cited
// by the Record, so it is served as written.
func TestTheRequestIdOfAProposalIsMaskedAndItsMintedIdIsNot(t *testing.T) {
	story := m2Story()
	story[0].payload["request_id"] = "12345678-1a2b-4c3d-8e9f-0a1b2c3d4e5f"
	items := m2Section(m2Served(t, story), secRequest)
	if len(items) != 1 {
		t.Fatalf("REQUEST holds %d items, want 1", len(items))
	}
	f, _ := items[0]["facts"].(map[string]any)
	if r, _ := f["request_id"].(string); regexp.MustCompile(`[0-9]{5}`).MatchString(r) || r == "" {
		t.Errorf("request_id served as %q: a run of five digits must be masked", r)
	}
	if f["proposal_id"] != m2Proposal {
		t.Errorf("proposal_id served as %v, want %s as written", f["proposal_id"], m2Proposal)
	}
}

// A repeat of a proposal and a key-list transition are in the timeline only: they are no request, decision or action (as INPUT_DEDUPLICATED and KEY_ROTATED are not).
func TestADeduplicationAndAKeyListTransitionAreInTheTimelineOnly(t *testing.T) {
	b := m2Served(t, m2Story())
	for _, s := range b.Sections {
		for _, it := range s.Items {
			if id := it["record_event_id"]; id == "recev_m20001" || id == "recev_m20003" {
				t.Errorf("event %v is in %s; it belongs in the timeline only", id, s.Kind)
			}
		}
	}
	if d := m2Section(b, secDecision); len(d) != 1 {
		t.Errorf("DECISION holds %d items, want 1", len(d))
	}
}
