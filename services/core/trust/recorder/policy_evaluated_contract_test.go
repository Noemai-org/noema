package recorder_test

// TRU-08 (A1593, A1136; REQ-TRU-005, REQ-AUD-001; INV-09, AGENT-15): the event Trust writes is the one record-event.v4 defines, at minor 4.10. The patterns and limits are read from the contract, never
// repeated here. Real PostgreSQL. All data is SYNTHETIC.

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"testing"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/trust/decide"
)

type schemaNode struct {
	Pattern     string                `json:"pattern"`
	Enum        []string              `json:"enum"`
	MinItems    int                   `json:"minItems"`
	UniqueItems bool                  `json:"uniqueItems"`
	Items       *schemaNode           `json:"items"`
	OneOf       []schemaNode          `json:"oneOf"`
	Properties  map[string]schemaNode `json:"properties"`
	Defs        map[string]schemaNode `json:"$defs"`
}

func schemaDef(t *testing.T, file, def string) schemaNode {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "contracts", "schemas", file))
	if err != nil {
		t.Fatal(err)
	}
	var doc schemaNode
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	n, ok := doc.Defs[def]
	if !ok {
		t.Fatalf("%s defines no %s", file, def)
	}
	return n
}

// matches reports whether the whole of s is of the pattern; a definition with no pattern is a fault of the test, not a match.
func matches(t *testing.T, pattern, s string) bool {
	t.Helper()
	if pattern == "" {
		t.Fatal("the contract states no pattern where this test expects one")
	}
	return regexp.MustCompile(pattern).MatchString(s)
}

// contractFaults lists what PolicyEvaluatedPayload refuses in a stored payload.
func contractFaults(t *testing.T, raw string) []string {
	t.Helper()
	def, packID := schemaDef(t, "record-event.v4.json", "PolicyEvaluatedPayload"), schemaDef(t, "common.v1.json", "PackId")
	core := schemaDef(t, "enums.v3.json", "CoreReasonCode")
	rules, reasons := def.Properties["rule_ids"], def.Properties["reason_codes"]
	if rules.MinItems != 1 || !rules.UniqueItems || reasons.MinItems != 1 || !reasons.UniqueItems || len(reasons.Items.OneOf) != 2 || len(core.Enum) == 0 {
		t.Fatal("the definition is not the one this test reads")
	}
	var p contracts.RecordEventV4PolicyEvaluatedPayload
	if err := json.Unmarshal([]byte(raw), &p); err != nil { // closed object, required members, no null
		return []string{err.Error()}
	}
	var out []string
	if !matches(t, packID.Pattern, string(p.PolicyId)) {
		out = append(out, "policy_id")
	}
	if !matches(t, def.Properties["policy_version"].Pattern, p.PolicyVersion) {
		out = append(out, "policy_version")
	}
	if len(p.RuleIds) == 0 || repeats(p.RuleIds) || slices.ContainsFunc(p.RuleIds, func(id contracts.CommonV1PackId) bool { return !matches(t, packID.Pattern, string(id)) }) {
		out = append(out, "rule_ids")
	}
	if p.ReasonCodes != nil {
		bad := func(c contracts.RecordEventV4PolicyEvaluatedPayloadReasonCodesItem) bool {
			return !slices.Contains(core.Enum, string(c)) && !matches(t, reasons.Items.OneOf[1].Pattern, string(c))
		}
		if len(*p.ReasonCodes) == 0 || repeats(*p.ReasonCodes) || slices.ContainsFunc(*p.ReasonCodes, bad) {
			out = append(out, "reason_codes")
		}
	}
	return out
}

func repeats[T ~string](list []T) bool {
	seen := map[T]bool{}
	for _, v := range list {
		if seen[v] {
			return true
		}
		seen[v] = true
	}
	return false
}

func TestEveryPolicyEvaluatedIsTheEventTheContractDefines(t *testing.T) { // A1593, A1136
	if minor, ok := contracts.EventMinor("POLICY_EVALUATED"); !ok || minor != "4.10" {
		t.Fatalf("the contract table gives %q, %v; want 4.10", minor, ok)
	}
	for name, rules := range map[string][]decide.PolicyRuleVersion{
		"two versions":           twoVersions,
		"a repeated rule":        {twoVersions[0], twoVersions[0]},
		"a rule with no reason":  {polRule("test.policy.rule", "test.policy", "3.1", "")},
		"a core reason":          {polRule("test.policy.rule", "test.policy", "3.1", "NOT_AUTHORIZED")},
		"a three-part version":   {polRule("test.policy.rule", "test.policy", "3.1.2", "NOT_AUTHORIZED")},
		"two rules, one reason":  {polRule("test.policy.rule_b", "test.policy", "3.1", "NOT_AUTHORIZED"), polRule("test.policy.rule_a", "test.policy", "3.1", "NOT_AUTHORIZED")},
		"two rules, two reasons": {polRule("test.policy.rule_b", "test.policy", "3.1", "NOT_AUTHORIZED"), polRule("test.policy.rule_a", "test.policy", "3.1", "test.reason.permitted")},
	} {
		w := newWorld(t)
		b := evaluatedRules(t, rules...)
		if _, err := w.write(t, policyRequest(t, decision(t, decide.Reject, b), b), true); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		rows := w.eventsOf(t, "POLICY_EVALUATED")
		if len(rows) == 0 {
			t.Fatalf("%s: no POLICY_EVALUATED", name)
		}
		for _, r := range rows {
			var body struct {
				SchemaVersion string `json:"schema_version"`
			}
			if err := json.Unmarshal([]byte(r.Body), &body); err != nil || body.SchemaVersion != "4.10" || r.SchemaVersion != "4.10" {
				t.Errorf("%s: schema_version %q in the column, %q in the signed body (%v); want 4.10", name, r.SchemaVersion, body.SchemaVersion, err)
			}
			if faults := contractFaults(t, *r.Payload); len(faults) != 0 {
				t.Errorf("%s: payload %s is not of the contract: %v", name, *r.Payload, faults)
			}
		}
		if _, err := chain.Verify(ctx(t), w.admin, tenant); err != nil {
			t.Errorf("%s: chain verify: %v", name, err)
		}
	}
}

func TestTheContractCheckOfPolicyEvaluatedRefusesWhatTheContractRefuses(t *testing.T) { // the check above can fail
	dir := filepath.Join("..", "..", "..", "..", "contracts", "fixtures", "invalid", "record-event.v4")
	files, err := filepath.Glob(filepath.Join(dir, "PolicyEvaluatedPayload__*.json"))
	if err != nil || len(files) < 8 {
		t.Fatalf("%d invalid fixtures (%v), want at least 8", len(files), err)
	}
	for _, f := range files {
		raw, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		if len(contractFaults(t, string(raw))) == 0 {
			t.Errorf("%s passes the check", filepath.Base(f))
		}
	}
}
