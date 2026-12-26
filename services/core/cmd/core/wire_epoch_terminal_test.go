package main

// EXE-18 (A1858, PERD 27.2; REQ-EXE-002; INV-14, INV-19; SYNTHETIC): the composition gives each pack its own case-list reader, set to the statuses that pack declares terminal. The case list is read
// by the real client from a test server; the rule for each status is evidence/epochport's own test (forpack_test.go).

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/Noemai-org/noema/services/core/evidence/epochport"
	"github.com/Noemai-org/noema/services/core/evidence/standinsource"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/trust/packset"
)

// servedEpoch is the epoch setup the composition builds from its settings, over a target that serves one record of the subject asked for, at epoch 1 and in the given status. The record names
// its subject by kind and id (A1313), so a read that asks for the id alone does not get it accepted.
func servedEpoch(t *testing.T, status string) *epochport.Setup {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"complete": true, "items": []any{map[string]any{"case_id": "c1", "reference": "SYN-1", "status": status, "version_token": "v_1",
			"created_at": "2026-12-01T09:00:00Z", "tenant_id": q.Get("tenant_id"), "principal_id": q.Get("principal_id"), "transaction_ref": "syn.thing:T1", "epoch": 1}}})
	}))
	t.Cleanup(srv.Close)
	e := epochSettings(t)
	e[EnvEvidenceResourceKind], e[standinsource.EnvListURL] = "syn.thing", srv.URL
	e[EnvEvidenceSourceCase] = packCaseSource(t)
	setup, gap, err := epochSetupFrom(Env{Getenv: e.get})
	if err != nil || len(gap) != 0 {
		t.Fatalf("gap %v, err %v", gap, err)
	}
	return setup
}

// declaring makes a shipped pack deliver its handoff to its case system, with one terminal status, in memory: the pack files are not touched. The words describe the system the delivery is read
// back from (A2035), so the pack has to deliver there.
func declaring(t *testing.T, raw []byte, status string) []byte {
	t.Helper()
	var d map[string]any
	if err := json.Unmarshal(raw, &d); err != nil {
		t.Fatal(err)
	}
	d["schema_version"] = "3.1"
	delivers := ""
	for _, b := range d["archetype_bindings"].([]any) {
		if b := b.(map[string]any); b["archetype"] == "CREATE_WORK_ITEM" {
			b["archetype"], delivers = "DELIVER_HANDOFF", b["capability_id"].(string)
		}
	}
	d["handoff"] = map[string]any{"steps": []any{map[string]any{"capability_id": delivers}}, "destinations": []any{"CONNECTOR"}, "destination_has_status": true, "terminal_statuses": []any{status}}
	out, err := json.Marshal(d)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func epochOfParts(t *testing.T, p packParts) int {
	t.Helper()
	e, err := p.Epochs.EpochOf(context.Background(), "ten_aa", "usr_aa", "syn.thing:T1")
	if err != nil {
		t.Fatal(err)
	}
	return e
}

func TestAPackOfASetReadsItsOwnTerminalStatusesAndItsNeighbourKeepsToday(t *testing.T) { // A1858, both packs share one setup
	root, manifests, hashes := realPackRoot(t)
	l, err := newDirPackLoader(mapEnv(root, manifests))
	if err != nil {
		t.Fatal(err)
	}
	var bound []packset.Binding
	var verified []packset.Verified
	for i, rp := range realPacks {
		v, err := l.Load(rp.ref)
		if err != nil {
			t.Fatal(err)
		}
		if i == 0 {
			v.Members["pack"] = declaring(t, v.Members["pack"], "ROUTED")
		}
		bound, verified = append(bound, packset.Binding{Ref: rp.ref, ManifestSHA256: hashes[rp.ref]}), append(verified, v)
	}
	set, err := packset.Resolve(bound, verified)
	if err != nil {
		t.Fatal(err)
	}
	shared := servedEpoch(t, "ROUTED")
	for i, rp := range realPacks {
		p, err := loadPackParts(set, rp.ref, testPackLimits, shared)
		if err != nil {
			t.Fatal(err)
		}
		if got, want := epochOfParts(t, p), map[bool]int{true: 2, false: 1}[i == 0]; got != want {
			t.Errorf("%s: epoch %d, want %d", rp.ref, got, want)
		}
	}
}

func TestTheOnePackOfTheBuildReadsItsOwnTerminalStatuses(t *testing.T) { // A1858
	for _, tc := range []struct {
		declare bool
		want    int
	}{{false, 1}, {true, 2}} {
		dir := copyPack(t)
		if tc.declare {
			for _, f := range readJSON(t, filepath.Join(dir, undManifestRel))["files"].([]any) {
				if e := f.(map[string]any); e["kind"] == "pack" {
					path := filepath.Join(dir, filepath.FromSlash(e["path"].(string)))
					raw, err := os.ReadFile(path)
					if err != nil {
						t.Fatal(err)
					}
					if err := os.WriteFile(path, declaring(t, raw, "ROUTED"), 0o644); err != nil {
						t.Fatal(err)
					}
				}
			}
			reseal(t, dir)
		}
		env := Env{Getenv: undSettings(dir, newModelStub(t)).get, ReadFile: os.ReadFile, ReadDir: os.ReadDir}
		p, err := buildUnderstandingWith(env, clock.NewManual(apiEpoch), undFakeRecorder(t, "ten_aa"), undAdmissions{}, servedEpoch(t, "ROUTED"))
		if err != nil {
			t.Fatal(err)
		}
		if got := epochOfParts(t, p.Packs.legacy); got != tc.want {
			t.Errorf("declared %v: epoch %d, want %d", tc.declare, got, tc.want)
		}
	}
}
