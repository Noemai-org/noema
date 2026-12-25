package reconstruct_test

import (
	"bytes"
	"reflect"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/record/reconstruct"
)

// PCK-06 (A1754, A1958; REQ-AUD-003; INV-10, INV-11): the control references of the rules a decision applied, shown beside the rules and never as a claim. The Record holds the rule IDs, the policy
// version and, in POLICY_PUBLISHED, the hash of that version's document. The core holds documents. A reference is shown only when the held document is the published one. SYNTHETIC data only.

const (
	refRule  = "test.pol.default.permit_case_writes"
	bareRule = "test.pol.workflow.case_dedupe"
	otherOne = "test.pol.default.confirm_case_writes"
	refLabel = "reference, not a claim"
)

var docHash, otherHash = "sha256:" + strings.Repeat("0a", 32), "sha256:" + strings.Repeat("0b", 32)

func held(version, hash string) reconstruct.PolicyDocument {
	return reconstruct.PolicyDocument{PolicyID: "test.pol", Version: version, DocumentHash: hash,
		ControlRefs: map[string][]string{refRule: {"CTRL-7", "Standard 12345 clause 4"}, otherOne: {"CTRL-9"}}}
}

func published(version, hash string) ev {
	return ev{writtenBy: "core-trust", eventType: "POLICY_PUBLISHED", objectRef: "pol_synth01", payload: map[string]any{"policy_id": "test.pol", "version": version, "document_hash": hash}}
}

func evaluated(version string, rules ...any) ev {
	return ev{writtenBy: "core-trust", eventType: "POLICY_EVALUATED", objectRef: "dec_synth0008", payload: map[string]any{"policy_id": "test.pol", "policy_version": "test.pol@" + version, "rule_ids": rules}}
}

func policyFacts(t *testing.T, w *world, corr string, opts reconstruct.Options) ([]map[string]any, []byte) {
	t.Helper()
	res, err := reconstruct.BuildWith(ctx(t), w.readers[tenant], tenant, corr, opts)
	if err != nil {
		t.Fatal(err)
	}
	var out []map[string]any
	for _, it := range parse(t, res.Body).section("POLICY") {
		out = append(out, it.Facts)
	}
	return out, res.Body
}

func TestAnAppliedRulesControlReferencesAreShownLabelledWhenTheHeldDocumentIsThePublishedOne(t *testing.T) {
	w := newWorld(t)
	w.append(t, tenant, "corr_admin", published("3.1", docHash), published("3.2", otherHash))
	st := w.append(t, tenant, "corr_refs", evaluated("3.1", refRule, bareRule), evaluated("3.2", otherOne))
	got, raw := policyFacts(t, w, "corr_refs", reconstruct.Options{Payloads: true, Policies: []reconstruct.PolicyDocument{held("3.1", docHash), held("3.2", docHash)}})
	want := []map[string]any{
		{"policy_id": "test.pol", "policy_version": "test.pol@3.1", "rule_ids": []any{refRule, bareRule}},
		{"control_refs_of": refRule, "control_refs": []any{"CTRL-7", "Standard *2345 clause 4"}, "control_refs_label": refLabel}, // masked like any other string (A331)
		{"policy_id": "test.pol", "policy_version": "test.pol@3.2", "rule_ids": []any{otherOne}},                                 // the held 3.2 is not the published one
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("POLICY facts\n%v\nwant\n%v", got, want)
	}
	b := parse(t, raw)
	checkCitations(t, b, st)
	if b.section("POLICY")[1].RecordEventID != st[0].EventID {
		t.Error("the references do not cite the event that names their rule")
	}
	if n := bytes.Count(raw, []byte("CTRL-7")); n != 1 {
		t.Errorf("the reference is in the body %d times, want once: no payload carries it", n)
	}
}

// A1958: when the version or the hash does not match, or the Record holds no publication before the decision, nothing is shown and the rest of the body is what it was.
func TestNoControlReferenceIsShownWhenTheHeldDocumentIsNotProvedToBeThePublishedOne(t *testing.T) {
	for name, c := range map[string]struct {
		before, after []ev
		held          []reconstruct.PolicyDocument
	}{
		"another document of the version": {before: []ev{published("3.1", otherHash)}, held: []reconstruct.PolicyDocument{held("3.1", docHash)}},
		"another version":                 {before: []ev{published("3.1", docHash)}, held: []reconstruct.PolicyDocument{held("3.2", docHash)}},
		"no publication":                  {held: []reconstruct.PolicyDocument{held("3.1", docHash)}},
		"published after the decision":    {after: []ev{published("3.1", docHash)}, held: []reconstruct.PolicyDocument{held("3.1", docHash)}},
		"a publication with no hash":      {before: []ev{published("3.1", "")}, held: []reconstruct.PolicyDocument{held("3.1", "")}},
		"nothing held":                    {before: []ev{published("3.1", docHash)}},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			if len(c.before) > 0 {
				w.append(t, tenant, "corr_admin", c.before...)
			}
			w.append(t, tenant, "corr_refs", evaluated("3.1", refRule))
			if len(c.after) > 0 {
				w.append(t, tenant, "corr_admin", c.after...)
			}
			got, raw := policyFacts(t, w, "corr_refs", reconstruct.Options{Policies: c.held})
			if len(got) != 1 {
				t.Errorf("POLICY facts %v; want the rules alone", got)
			}
			if _, plain := policyFacts(t, w, "corr_refs", reconstruct.Options{}); !bytes.Equal(raw, plain) {
				t.Error("the body differs from the one built with no document")
			}
		})
	}
}

// INV-12: the publication another tenant recorded proves nothing for this one.
func TestAnotherTenantsPublicationShowsNoControlReference(t *testing.T) {
	w := newWorld(t)
	w.append(t, other, "corr_admin", published("3.1", docHash))
	w.append(t, tenant, "corr_refs", evaluated("3.1", refRule))
	if got, _ := policyFacts(t, w, "corr_refs", reconstruct.Options{Policies: []reconstruct.PolicyDocument{held("3.1", docHash)}}); len(got) != 1 {
		t.Errorf("POLICY facts %v; want the rules alone", got)
	}
}
