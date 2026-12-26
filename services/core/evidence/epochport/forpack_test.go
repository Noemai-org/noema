package epochport_test

// EXE-18 (A1858, PERD 27.2; REQ-EXE-002; INV-14, INV-19; SYNTHETIC): each pack's epoch follows the statuses that pack declares terminal.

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
	"github.com/Noemai-org/noema/services/core/adapters/synthetic_tushe"
	"github.com/Noemai-org/noema/services/core/evidence/epochport"
	"github.com/Noemai-org/noema/services/core/evidence/portread"
	"github.com/Noemai-org/noema/services/core/platform/sourceread"
)

// oneRecord is a case list with one record of the subject asked for, at epoch 1 and in the given status.
type oneRecord struct {
	adapters.Case
	adapters.CaseRecords
	status string
}

func (o oneRecord) FindCases(_ context.Context, q adapters.CaseQuery) (adapters.CasePage, error) {
	return adapters.CasePage{Complete: true, Items: []adapters.CaseRecord{{CaseID: "c1", TenantID: q.TenantID, PrincipalID: q.PrincipalID, TransactionRef: q.TransactionRef, Status: o.status, Epoch: 1}}}, nil
}

// caseSource is the system the fixture's delivery is read back from, and here the one the case list is read from too.
const caseSource = "syn.src.destination"

var listTarget = sourceread.Target{Source: caseSource, ResourceKind: "syn.job"}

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
	mine, err := epochport.ForPack(&epochport.Setup{Cases: &portread.ListReader{Source: synthetic_tushe.CaseLists{Ports: oneRecord{status: status}, Cases: listTarget},
		Sources: portread.ListSources{Subject: portread.Source{ID: listTarget.Source, ResourceKind: listTarget.ResourceKind}}, ReadTimeout: time.Second, SubjectKind: "syn.thing"}, Kind: "syn.thing", Timeout: time.Second, Source: caseSource}, pack)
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
		{"a destination with no status changes nothing: today's word", "CLOSED", silent, 2}, // A2035
		{"a destination with no status changes nothing: any other word", "Done", silent, 1},
	} {
		if got := epochFor(t, tc.pack, tc.status); got != tc.want {
			t.Errorf("%s: epoch %d, want %d", tc.name, got, tc.want)
		}
	}
}

func TestThePacksInUseKeepTheEpochTheyHaveToday(t *testing.T) { // no shipped pack declares a finished status
	paths, err := filepath.Glob("../../../../packs/*_v1.json")
	if err != nil || len(paths) < 2 {
		t.Fatalf("shipped packs %v, err %v; want at least two", paths, err)
	}
	for _, path := range paths {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if bytes.Contains(raw, []byte(`"terminal_statuses"`)) {
			continue // the pack declares its own statuses: the test above covers it
		}
		for status, want := range map[string]int{"CLOSED": 2, "OPEN": 1, "ROUTED": 1, "Done": 1} {
			if got := epochFor(t, raw, status); got != want {
				t.Errorf("%s, %s: epoch %d, want %d", filepath.Base(path), status, got, want)
			}
		}
	}
}

func TestAPackEpochThatCannotBeSetStopsTheBuild(t *testing.T) { // INV-19: never the shared reader's answer for a pack that declares its own
	pack := terminalPack(t, func(map[string]any) {})
	other := &epochport.Setup{Cases: epochport.Cases(nil), Kind: "syn.thing", Timeout: time.Second, Source: caseSource}
	if got, err := epochport.ForPack(other, pack); got != nil || !errors.Is(err, epochport.ErrRefused) {
		t.Errorf("a case list that cannot take the pack's statuses: %v %v, want it refused", got, err)
	}
	whole := &epochport.Setup{Cases: &portread.ListReader{}, Kind: "syn.thing", Timeout: time.Second, Source: caseSource}
	if got, err := epochport.ForPack(whole, []byte(`{"schema_version":"3.1"}`)); got != nil || err == nil {
		t.Errorf("a pack that does not decode: %v %v, want it refused", got, err)
	}
	if got, err := epochport.ForPack(nil, pack); got != nil || err != nil {
		t.Errorf("no setup: %v %v, want none", got, err)
	}
}
