package main

// TRU-22 (REQ-TRU-017; SoT v1.18 §39; AGENT-25): the bench's seed file is read by the command's own parser and names exactly the capabilities that the pack's action graphs write with. A write the pack gains and the
// file lacks would silently never be enabled; a name the pack does not have would be refused at provisioning. A stack whose tenants hold two packs has a file for the two (GW1): on 26 Dec 2026 it was given the
// finance pack's file, and the two GW1 cases that the account pack allows got no decision, because the capability had no mode. SYNTHETIC.

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"testing"
)

func TestTheBenchSeedFileNamesExactlyTheWritesOfThePacksGraphs(t *testing.T) {
	for file, packs := range map[string][]string{"bench_modes.synthetic.json": {"fintech"}, "bench_modes.gw1.synthetic.json": {"fintech", "acct"}} {
		t.Run(file, func(t *testing.T) { seedsAreTheWritesOf(t, file, packs) })
	}
}

func seedsAreTheWritesOf(t *testing.T, file string, packs []string) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "synthetic", "modes", file))
	if err != nil {
		t.Fatal(err)
	}
	seeds, err := parseSeeds(raw)
	if err != nil {
		t.Fatalf("the bench seed file is not one the command reads: %v", err)
	}
	var seeded []string
	for _, s := range seeds {
		seeded = append(seeded, string(s.CapabilityId))
		if s.WriteMode != "GOVERNED" || !s.ReadEnabled || s.NotBefore != nil || s.NotAfter != nil {
			t.Errorf("%s: %s read %v window %v %v", s.CapabilityId, s.WriteMode, s.ReadEnabled, s.NotBefore, s.NotAfter)
		}
	}
	var files []string
	for _, pack := range packs {
		found, err := filepath.Glob(filepath.Join("..", "..", "..", "..", "packs", pack, "graph", "*.json"))
		if err != nil || len(found) == 0 {
			t.Fatalf("no graph files of %s: %v", pack, err)
		}
		files = append(files, found...)
	}
	want := map[string]bool{}
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		var g struct {
			Nodes []struct {
				Capability string `json:"capability_id"`
				Kind       string `json:"kind"`
			} `json:"nodes"`
		}
		if err := json.Unmarshal(b, &g); err != nil {
			t.Fatal(err)
		}
		for _, n := range g.Nodes {
			if n.Kind == "WRITE" {
				want[n.Capability] = true
			}
		}
	}
	var wanted []string
	for c := range want {
		wanted = append(wanted, c)
	}
	sort.Strings(seeded)
	sort.Strings(wanted)
	if len(wanted) == 0 || len(seeded) != len(wanted) {
		t.Fatalf("seeded %v, the graphs write with %v", seeded, wanted)
	}
	for i := range wanted {
		if seeded[i] != wanted[i] {
			t.Fatalf("seeded %v, the graphs write with %v", seeded, wanted)
		}
	}
}
