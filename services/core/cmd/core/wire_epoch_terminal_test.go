package main

// EXE-18 (A1858, PERD 27.2; REQ-EXE-002; INV-14, INV-19; SYNTHETIC): the composition gives each pack its own case-list reader, set to the statuses that pack declares terminal.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/adapters"
	"github.com/Noemai-org/noema/services/core/evidence/epochport"
	"github.com/Noemai-org/noema/services/core/evidence/portread"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/trust/packset"
)

// oneRecord is a case list with one record of the subject asked for, at epoch 1 and in the given status.
type oneRecord struct {
	adapters.Case
	status string
}

func (o oneRecord) FindCases(_ context.Context, q adapters.CaseQuery) (adapters.CasePage, error) {
	return adapters.CasePage{Complete: true, Items: []adapters.CaseRecord{{CaseID: "c1", TenantID: q.TenantID, PrincipalID: q.PrincipalID, TransactionRef: q.TransactionRef, Status: o.status, Epoch: 1}}}, nil
}

func terminalPack(t *testing.T, change func(map[string]any)) []byte {
	t.Helper()
	raw, err := os.ReadFile("../../../../contracts/fixtures/valid/pack.v3/synthetic_handoff.json")
	if err != nil {
		t.Fatal(err)
	}
	var d map[string]any
	if err := json.Unmarshal(raw, &d); err != nil {
		t.Fatal(err)
	}
	change(d)
	out, err := json.Marshal(d)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func epochFor(t *testing.T, pack []byte, status string) int {
	t.Helper()
	shared := &epochport.Setup{Cases: &portread.Reader{Cases: oneRecord{status: status}, ReadTimeout: time.Second, SubjectKind: "syn.thing"}, Kind: "syn.thing", Timeout: time.Second}
	mine, err := packEpoch(shared, pack)
	if err != nil {
		t.Fatal(err)
	}
	epochs, err := epochport.New(*mine)
	if err != nil {
		t.Fatal(err)
	}
	e, err := epochs.EpochOf(context.Background(), "ten_aa", "usr_aa", "syn.thing:T1")
	if err != nil {
		t.Fatal(err)
	}
	return e
}

func TestEachPacksEpochFollowsItsOwnTerminalStatuses(t *testing.T) { // A1858
	declares := func(words ...any) []byte {
		return terminalPack(t, func(d map[string]any) { d["handoff"].(map[string]any)["terminal_statuses"] = words })
	}
	silent := terminalPack(t, func(d map[string]any) {
		h := d["handoff"].(map[string]any)
		h["destination_has_status"] = false
		delete(h, "terminal_statuses")
	})
	for _, tc := range []struct {
		name, status string
		pack         []byte
		want         int
	}{
		{"declared", "Done", declares("Done"), 2},
		{"not declared", "CLOSED", declares("Done"), 1},
		{"a destination with no status", "CLOSED", silent, 1},
	} {
		if got := epochFor(t, tc.pack, tc.status); got != tc.want {
			t.Errorf("%s: epoch %d, want %d", tc.name, got, tc.want)
		}
	}
}

func TestThePacksInUseKeepTheEpochTheyHaveToday(t *testing.T) { // no shipped pack declares a handoff yet
	set := realSet(t)
	for _, ref := range set.Refs() {
		raw, ok := set.Member(ref, "pack")
		if !ok {
			t.Fatalf("%s has no pack member", ref)
		}
		if bytes.Contains(raw, []byte(`"terminal_statuses"`)) {
			continue // the pack declares its own statuses: the test above covers it
		}
		for status, want := range map[string]int{"CLOSED": 2, "OPEN": 1, "ROUTED": 1, "Done": 1} {
			if got := epochFor(t, raw, status); got != want {
				t.Errorf("%s, %s: epoch %d, want %d", ref, status, got, want)
			}
		}
	}
}

func TestAPackEpochThatCannotBeSetStopsTheBuild(t *testing.T) { // INV-19: never the shared reader's answer for a pack that declares its own
	pack := terminalPack(t, func(map[string]any) {})
	other := &epochport.Setup{Cases: epochport.Cases(nil), Kind: "syn.thing", Timeout: time.Second}
	if got, err := packEpoch(other, pack); got != nil || !errors.Is(err, epochport.ErrRefused) {
		t.Errorf("a case list that cannot take the pack's statuses: %v %v, want it refused", got, err)
	}
	whole := &epochport.Setup{Cases: &portread.Reader{}, Kind: "syn.thing", Timeout: time.Second}
	if got, err := packEpoch(whole, []byte(`{"schema_version":"3.1"}`)); got != nil || err == nil {
		t.Errorf("a pack that does not decode: %v %v, want it refused", got, err)
	}
	if got, err := packEpoch(nil, pack); got != nil || err != nil {
		t.Errorf("no setup: %v %v, want none", got, err)
	}
}

// declaring adds a console handoff with one terminal status to a shipped pack's bytes, in memory: the pack files are not touched.
func declaring(t *testing.T, raw []byte, status string) []byte {
	t.Helper()
	var d map[string]any
	if err := json.Unmarshal(raw, &d); err != nil {
		t.Fatal(err)
	}
	d["schema_version"] = "3.1"
	d["handoff"] = map[string]any{"steps": []any{}, "destinations": []any{"CONSOLE"}, "destination_has_status": true, "terminal_statuses": []any{status}}
	out, err := json.Marshal(d)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func routedSetup() *epochport.Setup {
	return &epochport.Setup{Cases: &portread.Reader{Cases: oneRecord{status: "ROUTED"}, ReadTimeout: time.Second, SubjectKind: "syn.thing"}, Kind: "syn.thing", Timeout: time.Second}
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
	shared := routedSetup()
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
		p, err := buildUnderstandingWith(env, clock.NewManual(apiEpoch), undFakeRecorder(t, "ten_aa"), undAdmissions{}, routedSetup())
		if err != nil {
			t.Fatal(err)
		}
		if got := epochOfParts(t, p.Packs.legacy); got != tc.want {
			t.Errorf("declared %v: epoch %d, want %d", tc.declare, got, tc.want)
		}
	}
}
