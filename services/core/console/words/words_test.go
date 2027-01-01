package words_test

// UI-08 slice 3 (REQ-UI-003; AGENT-13; PERD §40.1; A2044): the reason of a handoff is shown in the pack's plain words, never as a code. The words are the pack's reason catalogue, loaded through the
// verified manifest like every other pack file; a code the pack does not describe has no words, and a meaning that is not plain text is not used. All packs here are SYNTHETIC.

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/console/words"
)

const bound = int64(1 << 16)

func sum(b string) string { s := sha256.Sum256([]byte(b)); return hex.EncodeToString(s[:]) }

// pack writes the smallest pack the loader accepts (manifest version 1: the pack, its evidence mapping, its reconciliation rules and its injection patterns), with the given pack document.
func pack(t *testing.T, packBody string) (dir, manifest string) { return packWith(t, packBody, "") }

// packWith is pack with the pack's packet labels file when labels is not empty.
func packWith(t *testing.T, packBody, labels string) (dir, manifest string) {
	t.Helper()
	dir = t.TempDir()
	files := map[string]string{
		"demo_v1.json": packBody, "demo/evidence_mapping/mapping.v1.json": `{"mapping_id":"demo.map.v1","version":1,"ruleset":"demo.rules@1"}`,
		"demo/recon_rules/rules.v1.json":          `{"ruleset_id":"demo.rules","version":1}`,
		"demo/context/injection_patterns.v1.json": `{"pack_id":"demo.ctx.injection_patterns","version":1,"label":"SYNTHETIC","note":"n","patterns":[]}`,
	}
	if labels != "" {
		files["demo/labels/packet_labels.json"] = labels
	}
	kinds := map[string]string{"demo/labels/packet_labels.json": "packet_labels", "demo_v1.json": "pack", "demo/evidence_mapping/mapping.v1.json": "evidence_mapping", "demo/recon_rules/rules.v1.json": "recon_rules", "demo/context/injection_patterns.v1.json": "injection_patterns"}
	var list []map[string]string
	for rel, body := range files {
		p := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		list = append(list, map[string]string{"kind": kinds[rel], "path": rel, "sha256": sum(body)})
	}
	doc := map[string]any{"manifest_id": "demo.manifest", "version": 1, "label": "SYNTHETIC", "note": "synthetic",
		"expected": map[string]string{"evidence_mapping_id": "demo.map.v1@1", "recon_rule_set_id": "demo.rules@1", "injection_patterns_id": "demo.ctx.injection_patterns@1"}, "files": list}
	b, _ := json.Marshal(doc)
	if err := os.MkdirAll(filepath.Join(dir, "demo"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "demo/manifest.v1.json"), b, 0o644); err != nil {
		t.Fatal(err)
	}
	return dir, "demo/manifest.v1.json"
}

const catalogue = `{"pack_id":"demo","pack_version":"1.0.0","reason_catalogue":[
 {"code":"demo.reason.stale","meaning":"The evidence was too old to act on.","produced_by":"POLICY_RULE"},
 {"code":"demo.reason.digits","meaning":"Action 1234567 was unclear.","produced_by":"POLICY_RULE"},
 {"code":"demo.reason.empty","meaning":"","produced_by":"POLICY_RULE"},
 {"code":"demo.reason.long","meaning":"` + "xxxxxxxxxx" + `","produced_by":"POLICY_RULE"}]}`

func TestAReasonCodeHasTheWordsOfThePacksCatalogue(t *testing.T) {
	dir, m := pack(t, catalogue)
	w, err := words.Load(dir, m, bound)
	if err != nil {
		t.Fatal(err)
	}
	if s, ok := w.Reason("demo.reason.stale"); !ok || s != "The evidence was too old to act on." {
		t.Errorf("%q %v", s, ok)
	}
	for _, code := range []string{"NO_RUNNABLE_CAPABILITY", "demo.reason.unknown", "", "demo.reason.stale ", "DEMO.REASON.STALE"} {
		if s, ok := w.Reason(code); ok {
			t.Errorf("%q has words %q: a code the pack does not describe has none", code, s)
		}
	}
}

// AGENT-13: a meaning that is empty, has a run of five digits, holds a control character or is over 200 characters is not shown.
func TestAMeaningThatIsNotPlainTextIsNotUsed(t *testing.T) {
	long := strings.Repeat("a", 201)
	body := strings.Replace(catalogue, "xxxxxxxxxx", long, 1)
	body = strings.Replace(body, `"code":"demo.reason.empty"`, `"code":"demo.reason.ctrl","meaning":"a\u0007b","produced_by":"POLICY_RULE"},{"code":"demo.reason.empty"`, 1)
	dir, m := pack(t, body)
	w, err := words.Load(dir, m, bound)
	if err != nil {
		t.Fatal(err)
	}
	for _, code := range []string{"demo.reason.digits", "demo.reason.empty", "demo.reason.long", "demo.reason.ctrl"} {
		if s, ok := w.Reason(code); ok {
			t.Errorf("%s: %q was used", code, s)
		}
	}
	if _, ok := w.Reason("demo.reason.stale"); !ok {
		t.Error("a good meaning was lost with the bad ones")
	}
}

func TestAPackWithNoCatalogueGivesNoWordsAndAFileThatChangedIsRefused(t *testing.T) {
	dir, m := pack(t, `{"pack_id":"demo","pack_version":"1.0.0"}`)
	w, err := words.Load(dir, m, bound)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := w.Reason("demo.reason.stale"); ok {
		t.Error("words from nowhere")
	}
	dir, m = pack(t, catalogue)
	if err := os.WriteFile(filepath.Join(dir, "demo_v1.json"), []byte(strings.Replace(catalogue, "too old", "fine", 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := words.Load(dir, m, bound); err == nil {
		t.Error("a pack that differs from its manifest was loaded")
	}
	if _, err := words.Load("", m, bound); err == nil {
		t.Error("no directory was accepted")
	}
}

func TestADuplicateCodeIsRefusedNotChosen(t *testing.T) {
	dup := `{"pack_id":"demo","pack_version":"1.0.0","reason_catalogue":[{"code":"demo.reason.a","meaning":"One.","produced_by":"POLICY_RULE"},{"code":"demo.reason.a","meaning":"Two.","produced_by":"POLICY_RULE"}]}`
	dir, m := pack(t, dup)
	if _, err := words.Load(dir, m, bound); err == nil {
		t.Error("a catalogue that says one code twice was loaded")
	}
}

// REQ-UI-003, AGENT-13, INV-14 (UI-08 slice 4): the labels the approver is shown for a code of an approval packet are the pack's own packet labels, loaded through the same verified manifest. A code with no
// label, a label with a run of five digits, an empty one or one over 80 characters has none, and a code is never given back as its own label.
func TestThePacketLabelsAreThePacksOwnAndNothingIsInvented(t *testing.T) {
	labels := `{"schema_version":"1.0","pack_id":"demo","label":"SYNTHETIC","capability":{"demo.cap.one":"Correct a thing","demo.cap.digits":"Thing 123456","demo.cap.empty":"","demo.cap.long":"` + strings.Repeat("x", 81) + `"},"reason":{"demo.reason.stale":"The evidence was too old"},"slot_status":{"RESERVED":"Reserved"}}`
	dir, manifest := packWith(t, catalogue, labels)
	w, err := words.Load(dir, manifest, bound)
	if err != nil {
		t.Fatal(err)
	}
	for kind, code := range map[string]string{"capability": "demo.cap.one", "reason": "demo.reason.stale", "slot_status": "RESERVED"} {
		if got, ok := w.Label(kind, code); !ok || got == code || got == "" {
			t.Errorf("%s/%s: %q %v", kind, code, got, ok)
		}
	}
	for _, c := range [][2]string{{"capability", "demo.cap.digits"}, {"capability", "demo.cap.empty"}, {"capability", "demo.cap.long"}, {"capability", "demo.cap.none"}, {"risk_signal", "new_payee"}, {"nope", "RESERVED"}} {
		if got, ok := w.Label(c[0], c[1]); ok || got != "" {
			t.Errorf("%s/%s has a label %q", c[0], c[1], got)
		}
	}
	var none *words.Words
	if _, ok := none.Label("capability", "demo.cap.one"); ok {
		t.Error("no words, a label")
	}
	dir2, manifest2 := pack(t, catalogue) // a pack that lists no packet labels gives none
	w2, err := words.Load(dir2, manifest2, bound)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := w2.Label("capability", "demo.cap.one"); ok {
		t.Error("a pack with no packet labels file gave a label")
	}
}
