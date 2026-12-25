package main

// EXE-18 (A2117; REQ-TRU-017, REQ-AUD-001): the query that the bench stack asks after the modes are set (tools/ci/bench_modes.sql) finds one CONFIG_CHANGED event and one setting for each capability of the bench's own
// file, with the mode the file gives, and nothing of a tenant that was given none. tools/ci/bench_modes.py judges its answer. SYNTHETIC.

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/jackc/pgx/v5"
)

func TestTheBenchReadsTheModesItSetBackFromTheRecord(t *testing.T) {
	root := filepath.Join("..", "..", "..", "..")
	query, err := os.ReadFile(filepath.Join(root, "tools", "ci", "bench_modes.sql"))
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(root, "synthetic", "modes", "bench_modes.synthetic.json"))
	if err != nil {
		t.Fatal(err)
	}
	seeds, err := parseSeeds(raw)
	if err != nil {
		t.Fatal(err)
	}
	w := newWorld(t, true)
	if _, err := w.admin.Exec(context.Background(), `SELECT tenant_class_set('ten_aa', 'SYNTHETIC')`); err != nil {
		t.Fatal(err)
	}
	if code, _, said := w.runWith(string(raw), goodArgs(), opens(w)); code != exitDone {
		t.Fatalf("exit %d %q", code, said)
	}
	rows, err := w.admin.Query(context.Background(), string(query))
	if err != nil {
		t.Fatal(err)
	}
	lines, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatal(err)
	}
	type setting struct {
		CapabilityID  string `json:"capability_id"`
		ConfigVersion int    `json:"config_version"`
		ReadEnabled   bool   `json:"read_enabled"`
		WriteMode     string `json:"write_mode"`
	}
	classes, events, settings := map[string]string{}, map[string]string{}, map[string]string{}
	for _, line := range lines {
		var one struct {
			setting
			Kind      string `json:"kind"`
			TenantID  string `json:"tenant_id"`
			Class     string `json:"class"`
			Actor     string `json:"actor"`
			WrittenBy string `json:"written_by"`
			Payload   struct {
				CapabilityID string   `json:"capability_id"`
				Before       *setting `json:"before"`
				After        setting  `json:"after"`
			} `json:"payload"`
		}
		if err := json.Unmarshal([]byte(line), &one); err != nil {
			t.Fatalf("%q: %v", line, err)
		}
		p := one.Payload
		switch {
		case one.Kind == "tenant":
			classes[one.TenantID] = one.Class
		case one.TenantID != "ten_aa":
			t.Errorf("another tenant: %s", line)
		case one.Kind == "event" && one.Actor == "operator:provisioner_1" && one.WrittenBy == "admin" && p.Before == nil && p.After.ConfigVersion == 1 && p.After.ReadEnabled && events[p.CapabilityID] == "":
			events[p.CapabilityID] = p.After.WriteMode
		case one.Kind == "setting" && one.ConfigVersion == 1 && one.ReadEnabled && settings[one.CapabilityID] == "":
			settings[one.CapabilityID] = one.WriteMode
		default:
			t.Errorf("not expected: %s", line)
		}
	}
	if classes["ten_aa"] != "SYNTHETIC" || classes["ten_bb"] != "REAL" || len(classes) != 2 {
		t.Errorf("classes %v; want ten_aa synthetic and ten_bb, whose class nobody set, real", classes)
	}
	if len(seeds) == 0 || len(events) != len(seeds) || len(settings) != len(seeds) {
		t.Fatalf("%d events and %d settings for %d seeds", len(events), len(settings), len(seeds))
	}
	for _, s := range seeds {
		if id := string(s.CapabilityId); events[id] != string(s.WriteMode) || settings[id] != string(s.WriteMode) {
			t.Errorf("%s: the Record says %q, the setting %q, the file %q", id, events[id], settings[id], s.WriteMode)
		}
	}
}
