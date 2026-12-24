package settings_test

// TRU-25 (REQ-TRU-017, REQ-SEC-004, REQ-AUD-001; INV-12, INV-30; A1855, A1867, A1900; EC-E16): the versioned choice of where a tenant's handoffs go, on a real PostgreSQL. All data is SYNTHETIC (AGENT-25).

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/internal/recordsig"
	"github.com/Noemai-org/noema/services/core/internal/testpg"
	"github.com/Noemai-org/noema/services/core/migrations"
	"github.com/Noemai-org/noema/services/core/orchestrator/handoff/settings"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/db"
	"github.com/Noemai-org/noema/services/core/platform/ids"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

func TestMain(m *testing.M) { testpg.Main(m) }

const (
	tenantA = "ten_aa"
	tenantB = "ten_bb"
	corr    = "corr_setting0001"
	opOne   = "operator:op_synthetic_1"
	capA    = "tst.cap.example_write"
	console = `"destination":"CONSOLE_ONLY","label":"Operator console"`
	channel = `"destination":"CONNECTOR","connector_id":"synthetic_channel","channel_ref":"ops_desk","label":"Operations desk"`
)

func ctx(t testing.TB) context.Context {
	t.Helper()
	c, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	t.Cleanup(cancel)
	return c
}

type failingIDs struct {
	mu    sync.Mutex
	inner chain.IDSource
	fail  bool
}

func (f *failingIDs) ID(prefix string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.fail {
		return "", errors.New("synthetic: the Record refused the event")
	}
	return f.inner.ID(prefix)
}

func (f *failingIDs) set(v bool) { f.mu.Lock(); f.fail = v; f.mu.Unlock() }

type world struct {
	t                *testing.T
	admin            *pgxpool.Pool
	clk              *clock.Manual
	ids              *failingIDs
	adm, trust, exec map[string]*pgxpool.Pool
	store            *settings.Store
}

func newWorld(t *testing.T) *world {
	t.Helper()
	admin, dsn := testpg.NewDatabase(t)
	if _, err := db.Migrate(ctx(t), admin, migrations.FS); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	clk := clock.NewManual(time.Date(2026, 12, 24, 9, 0, 0, 0, time.UTC))
	w := &world{t: t, admin: admin, clk: clk, ids: &failingIDs{inner: ids.New(clk, nil)}, adm: map[string]*pgxpool.Pool{}, trust: map[string]*pgxpool.Pool{}, exec: map[string]*pgxpool.Pool{}}
	w.store = &settings.Store{Appender: &chain.Appender{Clock: clk, IDs: w.ids, Signers: recordsig.All(t, admin, "settings", nil)}}
	for _, id := range []string{tenantA, tenantB} {
		if _, err := admin.Exec(ctx(t), `INSERT INTO tenant (tenant_id, name) VALUES ($1, 'Synthetic')`, id); err != nil {
			t.Fatal(err)
		}
		w.adm[id] = testpg.EmitterLogin(t, admin, dsn, id, "admin")
		w.trust[id] = testpg.TenantLogin(t, admin, dsn, "trust_rw", id)
		w.exec[id] = testpg.TenantLogin(t, admin, dsn, "execution_rw", id)
	}
	return w
}

func request(t testing.TB, capability string, expected int64, choice string) contracts.HandoffSettingChangeRequestV1 {
	t.Helper()
	r, err := settings.Parse([]byte(fmt.Sprintf(`{"schema_version":"1.0","capability_id":%q,"expected_version":%d,%s}`, capability, expected, choice)))
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func (w *world) set(login, tenant, operator string, r contracts.HandoffSettingChangeRequestV1) (s settings.Setting, err error) {
	c := ctx(w.t)
	tx, err := w.adm[login].Begin(c)
	if err != nil {
		return s, err
	}
	defer tx.Rollback(c) //nolint:errcheck // a commit makes it a no-op
	if s, err = w.store.Set(c, tx, tenant, operator, corr, r); err != nil {
		return s, err
	}
	return s, tx.Commit(c)
}

func (w *world) want(rows int, why string) {
	w.t.Helper()
	var r, e int
	if err := w.admin.QueryRow(ctx(w.t), `SELECT (SELECT count(*) FROM handoff_setting), (SELECT count(*) FROM record_event WHERE event_type = 'CONFIG_CHANGED')`).Scan(&r, &e); err != nil {
		w.t.Fatal(err)
	}
	if r != rows || e != rows {
		w.t.Fatalf("%s: %d rows and %d events; want %d of each", why, r, e, rows)
	}
}

// A1867: each change is a new version with its own Record event that says who, before and after. The capability's own setting wins over the default, and an instant reads the version that held then.
func TestEachChangeIsAVersionOnTheRecord(t *testing.T) {
	w := newWorld(t)
	read := func(capability string, at time.Time) settings.Setting {
		t.Helper()
		var got [2]settings.Setting
		for i, p := range []*pgxpool.Pool{w.trust[tenantA], w.exec[tenantA]} {
			s, err := settings.At(ctx(t), p, capability, at)
			if err != nil {
				t.Fatal(err)
			}
			got[i] = s
		}
		if got[0] != got[1] {
			t.Fatalf("Trust reads %+v, Execution %+v", got[0], got[1])
		}
		return got[0]
	}
	start := w.clk.Now()
	if _, err := settings.At(ctx(t), w.exec[tenantA], capA, start); !errors.Is(err, settings.ErrNone) {
		t.Fatalf("a tenant that chose nothing: %v; want ErrNone", err)
	}
	first, err := w.set(tenantA, tenantA, opOne, request(t, "", 0, console))
	if err != nil {
		t.Fatal(err)
	}
	w.clk.Advance(time.Hour)
	second, err := w.set(tenantA, tenantA, opOne, request(t, "", 1, channel))
	if err != nil {
		t.Fatal(err)
	}
	w.clk.Advance(time.Hour)
	own, err := w.set(tenantA, tenantA, opOne, request(t, capA, 0, console))
	if err != nil {
		t.Fatal(err)
	}
	if want := (settings.Setting{Version: 2, Destination: settings.Connector, ConnectorID: "synthetic_channel", ChannelRef: "ops_desk", Label: "Operations desk"}); second != want {
		t.Fatalf("stored %+v, want %+v", second, want)
	}
	if first.Version != 1 || own.Version != 1 || own.CapabilityID != capA {
		t.Fatalf("versions: %+v, %+v", first, own)
	}
	now := w.clk.Now()
	for name, c := range map[string]struct {
		capability string
		at         time.Time
		want       settings.Setting
	}{
		"the first hour":                      {capA, start.Add(59 * time.Minute), first},
		"the instant of the change":           {capA, start.Add(time.Hour), second},
		"another capability, now":             {"tst.cap.other_write", now, second},
		"the capability with its own setting": {capA, now, own},
	} {
		if got := read(c.capability, c.at); got != c.want {
			t.Errorf("%s: %+v, want %+v", name, got, c.want)
		}
	}
	if _, err := settings.At(ctx(t), w.exec[tenantA], capA, start.Add(-time.Second)); !errors.Is(err, settings.ErrNone) {
		t.Errorf("before the first setting: %v; want ErrNone", err)
	}
	if _, err := settings.At(ctx(t), w.exec[tenantB], capA, now); !errors.Is(err, settings.ErrNone) {
		t.Errorf("another tenant reads the setting: %v; want ErrNone", err)
	}
	var actor, payload string
	if err := w.admin.QueryRow(ctx(t), `SELECT actor, payload::text FROM record_event WHERE event_type = 'CONFIG_CHANGED' ORDER BY seq OFFSET 1 LIMIT 1`).Scan(&actor, &payload); err != nil {
		t.Fatal(err)
	}
	var p contracts.HandoffSettingChangedPayloadV1
	if err := p.UnmarshalJSON([]byte(payload)); err != nil {
		t.Fatalf("the event is not handoff-setting-changed-payload.v1: %v\n%s", err, payload)
	}
	if actor != opOne || string(p.ChangedBy) != opOne || p.Before == nil || string(p.Before.Destination) != "CONSOLE_ONLY" || string(p.After.Destination) != "CONNECTOR" {
		t.Fatalf("event of %s: %s", actor, payload)
	}
	w.want(3, "after three changes")
}

// Two operators who read the same version: one change is stored, the other is told that it is stale.
func TestTwoOperatorsNeverOverwriteEachOther(t *testing.T) {
	w := newWorld(t)
	r := request(t, "", 0, console)
	c := ctx(t)
	errs := make(chan error, 6)
	for i := 0; i < cap(errs); i++ {
		go func() {
			tx, err := w.adm[tenantA].Begin(c)
			if err == nil {
				if _, err = w.store.Set(c, tx, tenantA, opOne, corr, r); err == nil {
					err = tx.Commit(c)
				}
				tx.Rollback(c) //nolint:errcheck // a commit makes it a no-op
			}
			errs <- err
		}()
	}
	ok := 0
	for i := 0; i < cap(errs); i++ {
		if err := <-errs; err == nil {
			ok++
		} else if !errors.Is(err, settings.ErrStale) {
			t.Errorf("a losing change: %v; want ErrStale", err)
		}
	}
	if ok != 1 {
		t.Fatalf("%d changes were stored; want 1", ok)
	}
	w.want(1, "after the race")
}

func TestWhatIsNoRequest(t *testing.T) {
	const head = `{"schema_version":"1.0","capability_id":"","expected_version":0,`
	for name, body := range map[string]string{
		"empty": ``, "a list": `[]`, "names a tenant": head + console + `,"tenant_id":"ten_bb"}`, "names a person": head + console + `,"changed_by":"operator:x"}`, "carries a credential": head + channel + `,"token":"x"}`,
		"a connector with no channel": head + `"destination":"CONNECTOR","connector_id":"synthetic_channel","label":"x"}`, "a connector with no id": head + `"destination":"CONNECTOR","channel_ref":"ops","label":"x"}`,
		"the console with a connector": head + console + `,"connector_id":"synthetic_channel"}`, "the console with a channel": head + console + `,"channel_ref":"ops"}`, "an unknown destination": head + `"destination":"EMAIL","label":"x"}`,
		"a mention in the label": head + `"destination":"CONSOLE_ONLY","label":"<!channel>"}`, "no version": `{"schema_version":"1.0","capability_id":"",` + console + `}`, "a connector id with a dot": head + `"destination":"CONNECTOR","connector_id":"a.b","channel_ref":"ops","label":"x"}`, "a capability with a space": `{"schema_version":"1.0","capability_id":"tst cap","expected_version":0,` + console + `}`, "a negative version": `{"schema_version":"1.0","capability_id":"","expected_version":-1,` + console + `}`,
	} {
		if _, err := settings.Parse([]byte(body)); !errors.Is(err, settings.ErrInvalid) {
			t.Errorf("%s: %v; want ErrInvalid", name, err)
		}
	}
}

// REQ-SEC-004, INV-12, EC-E16: what is refused writes nothing.
func TestARefusedChangeWritesNothing(t *testing.T) {
	w := newWorld(t)
	good := request(t, "", 0, channel)
	halved := good
	halved.ChannelRef = nil
	for name, c := range map[string]struct {
		login, tenant, operator string
		r                       contracts.HandoffSettingChangeRequestV1
		want                    error
	}{
		"another tenant's login":  {tenantB, tenantA, opOne, good, settings.ErrNotTenant},
		"another tenant named":    {tenantA, tenantB, opOne, good, settings.ErrNotTenant},
		"a stale version":         {tenantA, tenantA, opOne, request(t, "", 1, console), settings.ErrStale},
		"a service":               {tenantA, tenantA, "admin", good, settings.ErrInvalid},
		"no operator":             {tenantA, tenantA, "", good, settings.ErrInvalid},
		"a half-named connector":  {tenantA, tenantA, opOne, halved, settings.ErrInvalid},
		"the zero request":        {tenantA, tenantA, opOne, contracts.HandoffSettingChangeRequestV1{}, settings.ErrInvalid},
		"an address as a channel": {tenantA, tenantA, opOne, withChannel(good, "https://example.invalid"), settings.ErrInvalid},
	} {
		if _, err := w.set(c.login, c.tenant, c.operator, c.r); !errors.Is(err, c.want) {
			t.Errorf("%s: %v; want %v", name, err, c.want)
		}
	}
	w.ids.set(true)
	if _, err := w.set(tenantA, tenantA, opOne, good); err == nil {
		t.Error("stored without its Record event")
	}
	w.ids.set(false)
	if _, err := (&settings.Store{}).Set(ctx(t), nil, tenantA, opOne, corr, good); !errors.Is(err, settings.ErrConfig) {
		t.Errorf("no appender: %v", err)
	}
	w.want(0, "after every refusal")
}

func withChannel(r contracts.HandoffSettingChangeRequestV1, ref string) contracts.HandoffSettingChangeRequestV1 {
	c := contracts.HandoffSettingV1ChannelRef(ref)
	r.ChannelRef = &c
	return r
}

// The database keeps the rules on its own.
func TestTheDatabaseKeepsTheSetting(t *testing.T) {
	w := newWorld(t)
	if _, err := w.set(tenantA, tenantA, opOne, request(t, "", 0, channel)); err != nil {
		t.Fatal(err)
	}
	var event string
	var at time.Time
	if err := w.admin.QueryRow(ctx(t), `SELECT event_id, changed_at FROM handoff_setting`).Scan(&event, &at); err != nil {
		t.Fatal(err)
	}
	if _, err := w.admin.Exec(ctx(t), `GRANT CREATE ON SCHEMA public TO record_append;
		CREATE FUNCTION test_setting_insert(v bigint, c text, l text, b text, a timestamptz, e text) RETURNS void LANGUAGE sql SECURITY DEFINER AS $$
		  INSERT INTO handoff_setting (tenant_id, capability_id, config_version, destination, connector_id, channel_ref, label, changed_by, changed_at, event_id) VALUES ('ten_aa', '', v, 'CONNECTOR', 'synthetic_channel', c, l, b, a, e) $$;
		ALTER FUNCTION test_setting_insert(bigint, text, text, text, timestamptz, text) OWNER TO record_append; REVOKE CREATE ON SCHEMA public FROM record_append;
		GRANT EXECUTE ON FUNCTION test_setting_insert(bigint, text, text, text, timestamptz, text) TO record_emitter`); err != nil {
		t.Fatal(err)
	}
	// The event of a second version, committed and not applied, so that a row that agrees with it would be the next version.
	c := ctx(t)
	tx, err := w.adm[tenantA].Begin(c)
	if err != nil {
		t.Fatal(err)
	}
	ev, err := w.store.Appender.Append(c, tx, chain.Event{TenantID: tenantA, CorrelationID: corr, WrittenBy: "admin", Actor: opOne, EventType: "CONFIG_CHANGED", ObjectRef: tenantA, Payload: map[string]any{"schema_version": "1.0",
		"config": "HANDOFF_SETTING", "capability_id": "", "changed_by": opOne, "after": map[string]any{"config_version": 2, "destination": "CONNECTOR", "connector_id": "synthetic_channel", "channel_ref": "ops_desk", "label": "Operations desk"}}})
	if err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(c); err != nil {
		t.Fatal(err)
	}
	next := ev.EventID
	const insert = `SELECT test_setting_insert($1, $2, $3, $4, $5, $6)`
	code := func(p *pgxpool.Pool, sql string, args ...any) string {
		t.Helper()
		_, err := p.Exec(ctx(t), sql, args...)
		var pg *pgconn.PgError
		if errors.As(err, &pg) {
			return pg.Code
		}
		if err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
		return "ok"
	}
	for name, c := range map[string]struct{ got, want string }{
		"trust locks":                      {code(w.trust[tenantA], `SELECT * FROM handoff_setting_lock_t('')`), "42501"},
		"execution applies":                {code(w.exec[tenantA], `SELECT handoff_setting_apply_t($1)`, event), "42501"},
		"another tenant applies the event": {code(w.adm[tenantB], `SELECT handoff_setting_apply_t($1)`, event), "23000"},
		"the event is applied twice":       {code(w.adm[tenantA], `SELECT handoff_setting_apply_t($1)`, event), "23000"},
		"the admin login writes the table": {code(w.adm[tenantA], `INSERT INTO handoff_setting SELECT * FROM handoff_setting`), "42501"},
		"a row with another channel":       {code(w.adm[tenantA], insert, 2, "elsewhere", "Operations desk", opOne, at, next), "23000"},
		"a row with another label":         {code(w.adm[tenantA], insert, 2, "ops_desk", "Elsewhere", opOne, at, next), "23000"},
		"a row with another version":       {code(w.adm[tenantA], insert, 1, "ops_desk", "Operations desk", opOne, at, next), "23000"},
		"a row by another operator":        {code(w.adm[tenantA], insert, 2, "ops_desk", "Operations desk", "operator:x", at, next), "23000"},
		"a row at another time":            {code(w.adm[tenantA], insert, 2, "ops_desk", "Operations desk", opOne, at.Add(time.Second), next), "23000"},
		"the row is edited":                {code(w.admin, `UPDATE handoff_setting SET channel_ref = 'elsewhere'`), "23000"},
		"the row is deleted":               {code(w.admin, `DELETE FROM handoff_setting`), "23000"},
		"the table is truncated":           {code(w.admin, `TRUNCATE handoff_setting`), "23000"},
	} {
		if c.got != c.want {
			t.Errorf("%s: %s, want %s", name, c.got, c.want)
		}
	}
	// An event written past the store that skips a version, or that another CONFIG_CHANGED would use, stores nothing.
	for name, p := range map[string]map[string]any{
		"a skipped version": {"schema_version": "1.0", "config": "HANDOFF_SETTING", "capability_id": "", "changed_by": opOne, "after": map[string]any{"config_version": 3, "destination": "CONSOLE_ONLY", "label": "x"}},
		"another config":    {"schema_version": "1.0", "config": "OTHER", "capability_id": "", "changed_by": opOne, "after": map[string]any{"config_version": 2, "destination": "CONSOLE_ONLY", "label": "x"}},
	} {
		c := ctx(t)
		tx, err := w.adm[tenantA].Begin(c)
		if err != nil {
			t.Fatal(err)
		}
		ev, err := w.store.Appender.Append(c, tx, chain.Event{TenantID: tenantA, CorrelationID: corr, WrittenBy: "admin", Actor: opOne, EventType: "CONFIG_CHANGED", ObjectRef: tenantA, Payload: p})
		if err != nil {
			t.Fatal(err)
		}
		_, err = tx.Exec(c, `SELECT handoff_setting_apply_t($1)`, ev.EventID)
		var pg *pgconn.PgError
		if !errors.As(err, &pg) || pg.Code != "23000" {
			t.Errorf("%s: %v; want 23000", name, err)
		}
		tx.Rollback(c) //nolint:errcheck // the case is over
	}
	if got := code(w.adm[tenantA], insert, 2, "ops_desk", "Operations desk", opOne, at, next); got != "ok" {
		t.Errorf("a row that says what its event says: %s, want ok (the cases above were refused for another reason)", got)
	}
	w.want(2, "after every attempt")
}
