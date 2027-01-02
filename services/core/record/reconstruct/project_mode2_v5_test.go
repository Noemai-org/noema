package reconstruct

// BEN-39 P11, ruling A1681 (REQ-AUD-003, REQ-AUD-001; AGENT-15): the body served is reconstruction.v5, for either mode. Its schema_version is major 5, as reconstruction.v5.json
// requires, so a body says which reconstruction major it is. The body of a Mode 2 span (record-event.v3 and v6 events) is committed as a golden file that
// tools/contracts/test_ben39_p11.py validates against reconstruction.v5. The rows are built by the chain's own Body and Hash; nothing is mocked. SYNTHETIC data only (AGENT-25).

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"testing"
)

var majorSix = regexp.MustCompile(`^6\.[0-9]+$`)

// A1681 as moved by A2382 and the Founder ruling of 1 Jan 2027 (EXP-01): the core serves reconstruction.v6, so the body of a Mode 1 span and of a Mode 2 span both announce major 6 (pattern ^6\.[0-9]+$). This test said major 5; it is changed on purpose, not weakened, and the same two bodies are still checked.
func TestTheServedBodyAnnouncesReconstructionMajorSix(t *testing.T) {
	bodies := map[string][]byte{
		"mode 1": served(t, memChain(t, "ten_synth01", "corr_gov00001", grantStory()), "ten_synth01", "corr_gov00001", Options{Payloads: true}).Body,
		"mode 2": served(t, m2Chain(t, m2Story()), m2Tenant, m2Corr, Options{}).Body,
	}
	for name, raw := range bodies {
		var b struct {
			SchemaVersion string `json:"schema_version"`
		}
		if err := json.Unmarshal(raw, &b); err != nil {
			t.Fatal(err)
		}
		if !majorSix.MatchString(b.SchemaVersion) {
			t.Errorf("%s: the body announces schema_version %q; reconstruction.v6 requires major 6", name, b.SchemaVersion)
		}
	}
}

// A1681, REQ-AUD-003: the whole served body of the Mode 2 span is committed as a golden file. Update it only for an intended change:
// go test ./record/reconstruct/ -run Mode2Body -update.
func TestTheMode2BodyMatchesTheGoldenFile(t *testing.T) {
	res := served(t, m2Chain(t, m2Story()), m2Tenant, m2Corr, Options{})
	path := filepath.Join("testdata", "mode2_body.v5.json")
	if goldenUpdate() {
		if err := os.WriteFile(path, append(res.Body, '\n'), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("no golden file (run with -update): %v", err)
	}
	if !bytes.Equal(append(res.Body, '\n'), want) {
		t.Errorf("the served body differs from %s", path)
	}
}
