package reconstruct

// BEN-39 P11, ruling A1681 (REQ-AUD-003; AGENT-13, A154): the identifiers of a Mode 2 REQUEST are not masked. agent_id (common.v3 AgentId), kid (common.v3 AgentKeyId) and
// delegation_ref (common.v3 DelegationId) each have an entry in idShapes and are served as written exactly when an `_id` fact is: the value has the shape of its own key and either
// holds no run of five digits or is a minted ID (a ULID body) the Record itself cites as an object. Any other value (a wrong shape, injected text, a shaped value with a run of
// digits that the Record does not cite) is masked exactly as before. SYNTHETIC data only (AGENT-25).

import "testing"

// Minted SYNTHETIC identifiers (a ULID body each), every one holding a run of five digits, so the masking rule would change them if they were not exempt.
const (
	m2AgentMinted = "agt_01JF11111ABCDEFGHJKMNPQRST"
	m2KidMinted   = "agk_01JF22222ABCDEFGHJKMNPQRST"
	m2DlgMinted   = "dlg_01JF33333ABCDEFGHJKMNPQRST"
)


// m2IDStory is the Mode 2 span with the given identifiers on its PROPOSAL_RECEIVED; when cite is true, a timeline-only key-list transition names each as its object, so the Record cites it.
func m2IDStory(agent, kid, dlg string, cite bool) []m2Event {
	story := m2Story()
	story[0].payload["agent_id"], story[0].payload["kid"], story[0].payload["delegation_ref"] = agent, kid, dlg
	if !cite {
		return story
	}
	keys := map[string]any{"from_state": "VALID", "to_state": "VALID", "digest": "sha256:" + hex64("6"), "generation": num(4)}
	for _, ref := range []string{agent, kid, dlg} {
		story = append(story, m2Event{"core-edge", "core-edge", "AGENT_KEY_LIST_STATE_CHANGED", ref, keys})
	}
	return story
}

func m2RequestFacts(t *testing.T, story []m2Event) map[string]any {
	t.Helper()
	items := m2Section(m2Served(t, story), secRequest)
	if len(items) != 1 {
		t.Fatalf("REQUEST holds %d items, want 1", len(items))
	}
	f, _ := items[0]["facts"].(map[string]any)
	return f
}

// A1681: each of the three keys has its contract shape in idShapes (common.v3), never an invented one.
func TestTheAgentIdentifiersHaveTheirCommonV3ShapesInIdShapes(t *testing.T) {
	want := map[string]string{
		"agent_id":       `^agt_[0-9A-Za-z]{2,32}$`,
		"kid":            `^agk_[0-9A-Za-z]{2,32}$`,
		"delegation_ref": `^dlg_[0-9A-Za-z]{2,32}$`,
	}
	for k, p := range want {
		re, ok := idShapes[k]
		if !ok {
			t.Errorf("idShapes has no entry for %s (A1681)", k)
			continue
		}
		if re.String() != p {
			t.Errorf("idShapes[%s] is %q, want the common.v3 pattern %q", k, re.String(), p)
		}
	}
}

// A1681: a minted agent id, key id and delegation id that the Record cites are served as written, even though each holds a run of five digits.
func TestCitedMintedAgentIdentifiersAreServedAsWritten(t *testing.T) {
	f := m2RequestFacts(t, m2IDStory(m2AgentMinted, m2KidMinted, m2DlgMinted, true))
	for k, v := range map[string]string{"agent_id": m2AgentMinted, "kid": m2KidMinted, "delegation_ref": m2DlgMinted} {
		if f[k] != v {
			t.Errorf("%s served as %v, want %s as written (A1681: IDs are not masked)", k, f[k], v)
		}
	}
}

// A1681, AGENT-13: the same shaped values, when the Record does not cite them, are masked as before: the shape alone is no proof (A154).
func TestUncitedAgentIdentifiersWithADigitRunAreMasked(t *testing.T) {
	f := m2RequestFacts(t, m2IDStory(m2AgentMinted, m2KidMinted, m2DlgMinted, false))
	for _, k := range []string{"agent_id", "kid", "delegation_ref"} {
		if s, _ := f[k].(string); s == "" || fiveDigits.MatchString(s) {
			t.Errorf("%s served as %q: an uncited value with a run of five digits must be masked", k, s)
		}
	}
}

// A1681: a value of the wrong shape (another key's prefix, injected text) is masked exactly as before, even when the Record cites it.
func TestAgentIdentifiersOfTheWrongShapeAreMasked(t *testing.T) {
	cases := map[string][3]string{
		"another prefix": {"agk_01JF11111ABCDEFGHJKMNPQRST", "dlg_01JF22222ABCDEFGHJKMNPQRST", "agt_01JF33333ABCDEFGHJKMNPQRST"},
		"injected text":  {"agt_SYNTH 4111111111111111", "agk_SYNTH;4111111111111111", "dlg_SYNTH/4111111111111111"},
	}
	for name, c := range cases {
		f := m2RequestFacts(t, m2IDStory(c[0], c[1], c[2], true))
		for i, k := range []string{"agent_id", "kid", "delegation_ref"} {
			if s, _ := f[k].(string); s == c[i] || fiveDigits.MatchString(s) {
				t.Errorf("%s: %s served as %q: a value of the wrong shape must be masked", name, k, s)
			}
		}
	}
}

// A1681: a value of its own shape that holds no run of five digits is served as written, cited or not.
func TestShapedAgentIdentifiersWithoutADigitRunAreServed(t *testing.T) {
	for _, cite := range []bool{false, true} {
		f := m2RequestFacts(t, m2IDStory("agt_SYNTHAB", "agk_SYNTHCD", "dlg_SYNTHEF", cite))
		if f["agent_id"] != "agt_SYNTHAB" || f["kid"] != "agk_SYNTHCD" || f["delegation_ref"] != "dlg_SYNTHEF" {
			t.Errorf("cite=%v: facts %v, want the three identifiers as written", cite, f)
		}
	}
}
