package reconstruct_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/Noemai-org/noema/services/core/platform/crypto"
	"github.com/Noemai-org/noema/services/core/record/reconstruct"
)

// A2318, A2159 (REQ-AUD-003 "Masked", REQ-SEC-003): an explanation that names a reference of five digits is appended through the guard on PostgreSQL, and the reader serves the reference with its last
// four digits only. The payload of the audit principal is not served with it: a value that does not fit its contract is dropped and never masked (REC-19). SYNTHETIC data.
func TestADisclosedReferenceIsServedWithItsLastFourDigitsOnly(t *testing.T) {
	w := newWorld(t)
	events := us01()
	last := len(events) - 1
	events[last].payload = map[string]any{"claims": []any{map[string]any{"fact_id": "f1", "text": "Your transfer has settled.", "bound_fact_status": "KNOWN", "disclosed_refs": []any{"test.transaction:TX88213"}}}}
	w.append(t, tenant, "corr_us01", events...)
	for _, payloads := range []bool{false, true} {
		res, err := reconstruct.BuildWith(ctx(t), w.readers[tenant], tenant, "corr_us01", reconstruct.Options{Payloads: payloads})
		if err != nil {
			t.Fatal(err)
		}
		if got := fmt.Sprint(parse(t, res.Body).section("EXPLANATION")[0].Facts["disclosed_refs"]); got != "[test.transaction:TX*8213]" {
			t.Errorf("payloads %v: disclosed_refs %s, want it masked to its last four digits", payloads, got)
		}
		if bytes.Contains(res.Body, []byte("88213")) {
			t.Errorf("payloads %v: the body holds the reference whole", payloads)
		}
	}
}

// A2318 (REQ-AUD-003, SoT 38.3): a question names the resource behind each option that was shown, and the reader serves the list, masked again whatever the writer did.
func TestAQuestionServesTheResourcesItsOptionsShowed(t *testing.T) {
	w := newWorld(t)
	question := func(refs ...any) map[string]any {
		return map[string]any{"clarification_id": "clr_synth0001", "decision_id": "dec_synth0001", "slot": "subject", "mode": "OPTIONS", "round": 1, "expires_at": "2026-11-02T10:00:00Z", "offered_refs": refs}
	}
	add := func(corr string, payload map[string]any) {
		w.append(t, tenant, corr, ev{writtenBy: "core-trust", eventType: "DECISION_MADE", objectRef: "dec_synth0001", payload: map[string]any{"decision_outcome": "CLARIFY", "decision_id": "dec_synth0001"}},
			ev{writtenBy: "core-trust", eventType: "CLARIFICATION_REQUESTED", objectRef: "clr_synth0001", payload: payload})
	}
	add("corr_shown1", question("test.transaction:TX4411", "test.transaction:TX*8213"))
	raw, err := build(t, w, tenant, "corr_shown1")
	if err != nil {
		t.Fatal(err)
	}
	if got := fmt.Sprint(parse(t, raw).section("AMBIGUITY")[0].Facts["offered_refs"]); got != "[test.transaction:TX4411 test.transaction:TX*8213]" {
		t.Errorf("offered_refs %s", got)
	}
	add("corr_shown2", question("not a reference"))
	if _, err := build(t, w, tenant, "corr_shown2"); err == nil {
		t.Error("a question that names no resource reference was served")
	}
}

// A2318, AGENT-15 (REQ-AUD-003, REQ-SEC-003): the body the reader serves for a masked disclosed reference is the golden file that
// tools/contracts/test_exp01_reconstruction_v6.py validates against reconstruction.v6.json (and shows reconstruction.v5.json and v4 refuse). The two
// tests meet in this file, so the contract is checked against what is served and not against a hand-written copy. Run with -update to rewrite it.
// SYNTHETIC data only (AGENT-25).
func TestTheServedMaskedBodyIsTheGoldenTheContractIsCheckedAgainst(t *testing.T) {
	w := newWorld(t)
	events := us01()
	last := len(events) - 1
	events[last].payload = map[string]any{"claims": []any{map[string]any{"fact_id": "f1", "text": "Your transfer has settled.", "bound_fact_status": "KNOWN", "disclosed_refs": []any{"test.transaction:TX88213"}}}}
	w.append(t, tenant, "corr_us01", events...)
	res, err := reconstruct.BuildWith(ctx(t), w.readers[tenant], tenant, "corr_us01", reconstruct.Options{})
	if err != nil {
		t.Fatal(err)
	}
	var v any
	d := json.NewDecoder(bytes.NewReader(res.Body))
	d.UseNumber()
	if err := d.Decode(&v); err != nil {
		t.Fatal(err)
	}
	got, err := crypto.CanonicalJSON(v)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join("testdata", "disclosed_refs_masked_served.json")
	if *update {
		if err := os.WriteFile(path, append(got, '\n'), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("no golden file (run with -update): %v", err)
	}
	if !bytes.Equal(append(got, '\n'), want) {
		t.Errorf("the served body differs from %s", path)
	}
	if !bytes.Contains(got, []byte("test.transaction:TX*8213")) || bytes.Contains(got, []byte("88213")) {
		t.Errorf("the golden does not hold the masked reference and only it")
	}
}
