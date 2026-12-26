package main

// EXE-18 (A2117, A2116; REQ-TRU-017, REQ-AUD-001): the command as the bench stack runs it (deploy/compose/bench-modes.yml): its own login, keys, packs and rules, over a tenant bound to one pack or to both. The query that the bench stack asks after the modes are set (tools/ci/bench_modes.sql) finds one CONFIG_CHANGED event and one setting for each capability of the bench's own
// file, with the mode the file gives, and nothing of a tenant that was given none. tools/ci/bench_modes.py judges its answer. SYNTHETIC.

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Noemai-org/noema/services/core/execution/signing"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/internal/testpg"
	"github.com/Noemai-org/noema/services/core/migrations"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/modesource"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/db"
	"github.com/Noemai-org/noema/services/core/trust/modes/modestore"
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
	for name, bound := range map[string]map[string]string{"G1, one pack": {"fin@1": "fintech"}, "GW1, two packs": {"fin@1": "fintech", "acct@1": "acct"}} {
		t.Run(name, func(t *testing.T) { benchRun(t, root, string(raw), seeds, string(query), bound) })
	}
}

func benchRun(t *testing.T, root, raw string, seeds []contracts.ModeChangeRequestV1, query string, bound map[string]string) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	admin, dsn := testpg.NewDatabase(t)
	if _, err := db.Migrate(ctx, admin, migrations.FS); err != nil {
		t.Fatal(err)
	}
	set := func(sql string, args ...any) {
		t.Helper()
		if _, err := admin.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	s, packs := files(t), filepath.Join(root, "packs")
	set(`INSERT INTO tenant (tenant_id, name) VALUES ('ten_aa', 'Synthetic'), ('ten_bb', 'Synthetic')`)
	set(`SELECT tenant_class_set('ten_aa', 'SYNTHETIC')`)
	setRoot := t.TempDir()
	for ref, dir := range bound {
		manifest, err := os.ReadFile(filepath.Join(packs, dir, "manifest.v3.json"))
		if err != nil {
			t.Fatal(err)
		}
		set(`SELECT bind_tenant_pack('ten_aa', $1, $2, 'en-NG')`, ref, fmt.Sprintf("sha256:%x", sha256.Sum256(manifest)))
	}
	abs, err := filepath.Abs(packs)
	if err != nil {
		t.Fatal(err)
	}
	for _, ref := range []string{"fin@1", "acct@1"} { // the two mounts of bench-modes.yml
		if err := os.Symlink(abs, filepath.Join(setRoot, ref)); err != nil {
			t.Fatal(err)
		}
	}
	s.packs = modesource.PackSettings{Dir: packs, Manifest: "fintech/manifest.v3.json", MaxBytes: 1 << 20, SetRoot: setRoot, SetManifests: "fin@1=fintech/manifest.v3.json acct@1=acct/manifest.v3.json"}
	login := testpg.EmitterLogin(t, admin, dsn, "ten_aa", "admin").Config().ConnString()
	if err := errors.Join(os.Chmod(s.dsnFile, 0o600), os.WriteFile(s.dsnFile, []byte(login), 0o400), os.Chmod(s.dsnFile, 0o400)); err != nil {
		t.Fatal(err)
	}
	ring, err := signing.LoadRing(adminIdentity, s.keyDir, signing.Options{MaxActive: s.keyMaxActive})
	if err != nil {
		t.Fatal(err)
	}
	for _, public := range ring.PublicKeys() {
		set(`SELECT key_register($1, 1, $2)`, adminIdentity, []byte(public))
	}
	var out, said strings.Builder
	provider := newIDP(t, clock.System{}.Now())
	if code := runWith(with(goodArgs(), "--operator-key-dir", provider.dir), strings.NewReader(provider.tokens("ten_aa", raw)), &out, &said, outside{clock: clock.System{},
		open:      func(ctx context.Context, _ settings) (*modestore.Store, func(), error) { return openStore(ctx, s) },
		readSeeds: func(string) ([]byte, error) { return []byte(raw), nil }}); code != exitDone || out.String() != fmt.Sprintf("{\"seeded\":%d,\"already_set\":0}\n", len(seeds)) {
		t.Fatalf("exit %d, %q, %q", code, out.String(), said.String())
	}
	rows, err := admin.Query(ctx, query)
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
