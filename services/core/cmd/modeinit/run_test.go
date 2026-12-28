package main

// TRU-22 (REQ-TRU-017, REQ-AUD-001, REQ-SEC-004; INV-12; SoT v1.18 §39): the provisioning command sets a tenant's initial modes through the same store and the same Record event as an operator, by
// the operator the token shows, and never overrides a setting that is there. The database is a real PostgreSQL with every migration; the store is the real one. SYNTHETIC.

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/internal/recordsig"
	"github.com/Noemai-org/noema/services/core/internal/testpg"
	"github.com/Noemai-org/noema/services/core/migrations"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/db"
	"github.com/Noemai-org/noema/services/core/platform/ids"
	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/trust/modes"
	"github.com/Noemai-org/noema/services/core/trust/modes/modestore"
)

func TestMain(m *testing.M) { testpg.Main(m) }

type logins map[string]*pgxpool.Pool

func (l logins) For(tenant string) (modestore.Beginner, error) {
	p, ok := l[tenant]
	if !ok {
		return nil, errors.New("synthetic: no admin login")
	}
	return p, nil
}

type fixedSources struct{ synthetic bool }

func (fixedSources) Caps(context.Context, string, string) (modes.Caps, error) {
	return modes.Caps{Pack: modes.Governed, Tier: modes.Governed, Policy: modes.Governed}, nil
}
func (fixedSources) Governed(context.Context, string, string) (modes.GovernedBasis, error) {
	return modes.GovernedBasis{Declaring: 1}, nil
}
func (s fixedSources) SyntheticTenant(context.Context, string) (bool, error) { return s.synthetic, nil }

type world struct {
	t     *testing.T
	admin *pgxpool.Pool
	store *modestore.Store
	idp   *idp
}

func newWorld(t *testing.T, synthetic bool) *world {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	t.Cleanup(cancel)
	admin, dsn := testpg.NewDatabase(t)
	if _, err := db.Migrate(ctx, admin, migrations.FS); err != nil {
		t.Fatal(err)
	}
	clk := clock.NewManual(time.Date(2026, 12, 22, 9, 0, 0, 0, time.UTC))
	l := logins{}
	for _, id := range []string{"ten_aa", "ten_bb"} {
		if _, err := admin.Exec(ctx, `INSERT INTO tenant (tenant_id, name) VALUES ($1, 'Synthetic')`, id); err != nil {
			t.Fatal(err)
		}
		l[id] = testpg.EmitterLogin(t, admin, dsn, id, "admin")
	}
	st := &modestore.Store{RealStanding: true, AssistedOpen: true, Logins: l, Appender: &chain.Appender{Clock: clk, IDs: ids.New(clk, nil), Signers: recordsig.All(t, admin, "modeinit", nil)}, Sources: fixedSources{synthetic}, Clock: clk, Timeout: 5 * time.Second}
	return &world{t: t, admin: admin, store: st, idp: newIDP(t, clk.Now())}
}

func (w *world) count(q string, args ...any) int {
	w.t.Helper()
	var n int
	if err := w.admin.QueryRow(context.Background(), q, args...).Scan(&n); err != nil {
		w.t.Fatal(err)
	}
	return n
}

func opens(w *world) openFunc {
	return func(context.Context, settings) (*modestore.Store, func(), error) { return w.store, func() {}, nil }
}

// runWith runs with a good token for each setting, for the tenant the arguments name.
func (w *world) runWith(seedJSON string, args []string, open openFunc) (code int, out, errOut string) {
	w.t.Helper()
	s, _ := parseArgs(args)
	return w.runWithTokens(seedJSON, w.idp.tokens(s.tenant, seedJSON), args, open)
}

func (w *world) runWithTokens(seedJSON, tokens string, args []string, open openFunc) (code int, out, errOut string) {
	var o, e strings.Builder
	read := func(string) ([]byte, error) { return []byte(seedJSON), nil }
	code = runWith(with(args, "--operator-key-dir", w.idp.dir), strings.NewReader(tokens), &o, &e, outside{open: open, readSeeds: read, clock: w.store.Clock})
	return code, o.String(), e.String()
}

func TestTheInitialModesAreSetByTheVerifiedOperatorAndAreOnTheRecord(t *testing.T) { // REQ-TRU-017, REQ-AUD-001
	w := newWorld(t, true)
	code, out, errOut := w.runWith(`[`+seedA+`,`+seedB+`]`, goodArgs(), opens(w))
	if code != exitDone || out != `{"seeded":2,"already_set":0}`+"\n" || errOut != "" {
		t.Fatalf("exit %d out %q err %q", code, out, errOut)
	}
	if n := w.count(`SELECT count(*) FROM capability_mode_config WHERE tenant_id = 'ten_aa'`); n != 2 {
		t.Fatalf("%d settings", n)
	}
	for capability, want := range map[string]string{"tst.cap.example_write": "ASSISTED", "tst.cap.other_write": "SHADOW"} { // exactly what the file says, never GOVERNED
		var got string
		if err := w.admin.QueryRow(context.Background(), `SELECT write_mode FROM capability_mode_config WHERE tenant_id = 'ten_aa' AND capability_id = $1`, capability).Scan(&got); err != nil || got != want {
			t.Errorf("%s is %q (%v), want %q", capability, got, err, want)
		}
	}
	var actor, by string
	if err := w.admin.QueryRow(context.Background(), `SELECT actor, written_by FROM record_event WHERE tenant_id = 'ten_aa' AND event_type = 'CONFIG_CHANGED' AND payload ->> 'config' IS DISTINCT FROM 'HANDOFF_SETTING' ORDER BY seq LIMIT 1`).Scan(&actor, &by); err != nil {
		t.Fatal(err)
	}
	if actor != "operator:provisioner_1" || by != "admin" {
		t.Errorf("actor %q written_by %q", actor, by)
	}
	if n := w.count(`SELECT count(*) FROM record_event WHERE tenant_id = 'ten_aa' AND event_type = 'CONFIG_CHANGED' AND payload ->> 'config' IS DISTINCT FROM 'HANDOFF_SETTING'`); n != 2 {
		t.Errorf("%d events: a setting without its Record event, or the reverse", n)
	}
	if n := w.count(`SELECT count(*) FROM capability_mode_config WHERE tenant_id = 'ten_bb'`); n != 0 {
		t.Errorf("another tenant has %d settings", n)
	}
}

func TestARunAgainChangesNothingAndNeverOverridesAnOperator(t *testing.T) { // REQ-TRU-017: provisioning seeds, it does not override
	w := newWorld(t, true)
	if code, _, e := w.runWith(`[`+seedA+`]`, goodArgs(), opens(w)); code != exitDone {
		t.Fatalf("%d %q", code, e)
	}
	// an operator lowers the capability to OFF afterwards
	op := modes.Operator{PrincipalID: "operator:op_synthetic_1", TenantID: "ten_aa", Permissions: []string{modes.PermissionModeChange}, Assurance: modes.AssuranceSession, TokenID: "jti_lower_1"}
	if _, err := w.store.Set(context.Background(), "corr_modeinit01", op, modes.Request{CapabilityID: "tst.cap.example_write", ExpectedVersion: 1, WriteMode: modes.WriteOff}); err != nil {
		t.Fatal(err)
	}
	events := w.count(`SELECT count(*) FROM record_event WHERE tenant_id = 'ten_aa' AND event_type = 'CONFIG_CHANGED' AND payload ->> 'config' IS DISTINCT FROM 'HANDOFF_SETTING'`)
	code, out, _ := w.runWith(`[`+seedA+`,`+seedB+`]`, goodArgs(), opens(w))
	if code != exitDone || out != `{"seeded":1,"already_set":1}`+"\n" {
		t.Fatalf("exit %d out %q", code, out)
	}
	var write string
	if err := w.admin.QueryRow(context.Background(), `SELECT write_mode FROM capability_mode_config WHERE tenant_id = 'ten_aa' AND capability_id = 'tst.cap.example_write' ORDER BY config_version DESC LIMIT 1`).Scan(&write); err != nil || write != "OFF" {
		t.Fatalf("the operator's setting is now %q (%v)", write, err)
	}
	if n := w.count(`SELECT count(*) FROM record_event WHERE tenant_id = 'ten_aa' AND event_type = 'CONFIG_CHANGED' AND payload ->> 'config' IS DISTINCT FROM 'HANDOFF_SETTING'`); n != events+1 {
		t.Errorf("%d events, want %d: only the new seed is on the Record", n, events+1)
	}
}

// A2046: the same run records that the tenant's handoffs stay in the console, once, as the verified operator; a refused mode does not undo it, and a later run leaves what an operator chose.
func TestTheRunSetsTheTenantUpForTheConsole(t *testing.T) { // REQ-TRU-010, REQ-AUD-001
	w := newWorld(t, false)
	governed := `{"schema_version":"1.0","capability_id":"tst.cap.example_write","segment":"","expected_version":0,"read_enabled":true,"write_mode":"GOVERNED"}`
	if code, _, _ := w.runWith(`[`+governed+`]`, goodArgs(), opens(w)); code != exitRefused {
		t.Fatalf("exit %d; want a refused mode", code)
	}
	for i := 0; i < 2; i++ {
		if code, _, e := w.runWith(`[`+seedB+`]`, goodArgs(), opens(w)); code != exitDone {
			t.Fatalf("exit %d %q", code, e)
		}
	}
	var capability, destination, by, actor, writer string
	if err := w.admin.QueryRow(context.Background(), `SELECT s.capability_id, s.destination, s.changed_by, e.actor, e.written_by FROM handoff_setting s JOIN record_event e ON e.tenant_id = s.tenant_id AND e.event_id = s.event_id
		WHERE s.tenant_id = 'ten_aa' AND s.config_version = 1 AND e.event_type = 'CONFIG_CHANGED'`).Scan(&capability, &destination, &by, &actor, &writer); err != nil {
		t.Fatal(err)
	}
	if capability != "" || destination != "CONSOLE_ONLY" || by != "operator:provisioner_1" || actor != by || writer != "admin" {
		t.Errorf("%q %s by %s; event of %s written by %s", capability, destination, by, actor, writer)
	}
	if n := w.count(`SELECT count(*) FROM handoff_setting`); n != 1 {
		t.Errorf("%d settings; want one, of the tenant named", n)
	}
}

// A set-up that cannot record where handoffs stay is a failed run, and it sets no mode.
func TestARunThatCannotSetTheConsoleSetsNoMode(t *testing.T) {
	w := newWorld(t, true)
	if _, err := w.admin.Exec(context.Background(), `REVOKE EXECUTE ON FUNCTION handoff_setting_lock_t(text) FROM record_emitter`); err != nil {
		t.Fatal(err)
	}
	code, out, errOut := w.runWith(`[`+seedA+`]`, goodArgs(), opens(w))
	if code != exitFailure || out != "" || !strings.Contains(errOut, "handoff") {
		t.Fatalf("exit %d out %q err %q", code, out, errOut)
	}
	if n := w.count(`SELECT count(*) FROM capability_mode_config`); n != 0 {
		t.Errorf("%d modes", n)
	}
}

type brokenLogins struct{}

func (brokenLogins) For(string) (modestore.Beginner, error) { return nil, errors.New("SECRET-VALUE") }

func TestASetUpThatFailsNamesNothingOfTheCause(t *testing.T) { // fail closed, AGENT-13; kept from noema#1728 (A2185)
	w := newWorld(t, true)
	broken := *w.store
	broken.Logins = brokenLogins{}
	open := func(context.Context, settings) (*modestore.Store, func(), error) { return &broken, func() {}, nil }
	code, out, errOut := w.runWith(`[`+seedA+`]`, goodArgs(), open)
	if code != exitFailure || out != "" || !strings.Contains(errOut, "no mode was set") || strings.Contains(errOut, "SECRET-VALUE") {
		t.Errorf("exit %d out %q err %q", code, out, errOut)
	}
}

func TestNothingIsSetForACapabilityTheFileDoesNotName(t *testing.T) { // never a default of GOVERNED
	w := newWorld(t, true)
	if code, out, _ := w.runWith(`[]`, goodArgs(), opens(w)); code != exitDone || out != `{"seeded":0,"already_set":0}`+"\n" {
		t.Fatalf("%d %q", code, out)
	}
	if n := w.count(`SELECT (SELECT count(*) FROM capability_mode_config) + (SELECT count(*) FROM handoff_setting)`); n != 0 {
		t.Fatalf("%d settings from an empty file, which nobody signed", n)
	}
	if code, _, _ := w.runWith(`[`+seedA+`]`, goodArgs(), opens(w)); code != exitDone {
		t.Fatal(code)
	}
	if n := w.count(`SELECT count(*) FROM capability_mode_config`); n != 1 {
		t.Fatalf("%d settings from a file of one", n)
	}
}

func TestGovernedOnARealTenantStillNeedsItsEvidenceAndTheRefusalIsTheExitCode(t *testing.T) { // SoT §39 "No silent downgrade"; the same Decide
	w := newWorld(t, false)
	governed := `{"schema_version":"1.0","capability_id":"tst.cap.example_write","segment":"","expected_version":0,"read_enabled":true,"write_mode":"GOVERNED"}`
	code, out, errOut := w.runWith(`[`+governed+`]`, goodArgs(), opens(w))
	if code != exitRefused || out != "" || !strings.Contains(errOut, "GOVERNED_EVIDENCE_REQUIRED") || !strings.Contains(errOut, "tst.cap.example_write") {
		t.Fatalf("exit %d out %q err %q", code, out, errOut)
	}
	if n := w.count(`SELECT count(*) FROM capability_mode_config`); n != 0 {
		t.Fatalf("%d settings", n)
	}
}

func TestTheKillSwitchStopsASeedToo(t *testing.T) { // design note section 5: a raise is refused while the switch is on
	w := newWorld(t, true)
	if _, err := w.admin.Exec(context.Background(), `UPDATE tenant SET kill_switch = true WHERE tenant_id = 'ten_aa'`); err != nil {
		t.Fatal(err)
	}
	code, _, errOut := w.runWith(`[`+seedA+`]`, goodArgs(), opens(w))
	if code != exitRefused || !strings.Contains(errOut, "KILL_SWITCH_ON") {
		t.Fatalf("%d %q", code, errOut)
	}
}

func TestAFileThatIsNotValidTouchesNothing(t *testing.T) { // the whole file is read and checked before the database is opened
	w := newWorld(t, true)
	opened := false
	open := func(context.Context, settings) (*modestore.Store, func(), error) {
		opened = true
		return w.store, func() {}, nil
	}
	code, out, errOut := w.runWith(`[`+seedA+`,`+strings.Replace(seedB, `"expected_version":0`, `"expected_version":4`, 1)+`]`, goodArgs(), open)
	if code != exitUsage && code != exitRefused || out != "" || opened {
		t.Fatalf("exit %d out %q opened %v err %q", code, out, opened, errOut)
	}
	if n := w.count(`SELECT count(*) FROM capability_mode_config`); n != 0 {
		t.Fatalf("%d settings from a file with a bad item", n)
	}
}

func TestAStoreThatCannotBeOpenedIsAFailureAndNamesNothing(t *testing.T) { // AGENT-13
	w := newWorld(t, true)
	open := func(context.Context, settings) (*modestore.Store, func(), error) {
		return nil, nil, errors.New("postgres://u:SECRET-VALUE@h/db refused")
	}
	code, out, errOut := w.runWith(`[`+seedA+`]`, goodArgs(), open)
	if code != exitFailure || out != "" || strings.Contains(errOut, "SECRET-VALUE") || strings.Contains(errOut, "postgres://") {
		t.Fatalf("exit %d out %q err %q", code, out, errOut)
	}
}

func TestTheSeedGoesToTheTenantNamedAndToNoOther(t *testing.T) { // REQ-SEC-004, INV-12: the store is given the one tenant's login and no other
	w := newWorld(t, true)
	args := with(goodArgs(), "--tenant", "ten_bb")
	if code, _, _ := w.runWith(`[`+seedA+`]`, args, opens(w)); code != exitDone {
		t.Fatal(code)
	}
	if w.count(`SELECT count(*) FROM capability_mode_config WHERE tenant_id = 'ten_aa'`) != 0 || w.count(`SELECT count(*) FROM capability_mode_config WHERE tenant_id = 'ten_bb'`) != 1 {
		t.Fatal("the seed did not go to the tenant named")
	}
}
