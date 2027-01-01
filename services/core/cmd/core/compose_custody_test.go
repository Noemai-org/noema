package main

// SEC-24 composition (A2017, A2131, A2402; REQ-SEC-005, REQ-TRU-017, REQ-AUD-007; INV-03, INV-12, INV-29): the key custody and its alert are composed from settings that have no default in code, from the
// signers the process composed, from the signing_key rows read on the Trust login's own transaction, and from the Record. All data is SYNTHETIC (AGENT-25). Written before the code and seen failing.

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/internal/recordsig"
	"github.com/Noemai-org/noema/services/core/internal/testpg"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/modegate"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/ids"
	"github.com/Noemai-org/noema/services/core/platform/signer"
	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/trust/keycustody"
)

// custodyEnv is a full set of SYNTHETIC settings. The values are the test's, not the Founder's: nothing in code holds one (A2402, AGENT-16).
func custodyEnv(over map[string]string) Env {
	m := envMap{EnvCustodyIdentities: "core-trust,core-execution", EnvCustodyRotationDays: "60", EnvCustodyKeyCeilingDays: "90", EnvCustodyAnchorIntervalS: "3600", EnvCustodyAnchorToleranceS: "7200",
		EnvCustodyStatusTimeoutMS: "1500"}
	for k, v := range over {
		if v == "<unset>" {
			delete(m, k)
			continue
		}
		m[k] = v
	}
	return Env{Getenv: m.get}
}

func alertPayload(t *testing.T, r chain.Row) map[string]any {
	t.Helper()
	var p map[string]any
	if r.Payload == nil || json.Unmarshal([]byte(*r.Payload), &p) != nil {
		t.Fatalf("the event %s has no payload", r.EventID)
	}
	return p
}

func TestNoKeyCustodySettingHasADefaultInCode(t *testing.T) {
	if _, err := loadCustodySettings(Env{Getenv: func(string) string { return "" }}); !errors.Is(err, errCustodyUnset) {
		t.Fatalf("nothing set: %v; want errCustodyUnset", err)
	}
	all := []string{EnvCustodyIdentities, EnvCustodyRotationDays, EnvCustodyKeyCeilingDays, EnvCustodyAnchorIntervalS, EnvCustodyAnchorToleranceS, EnvCustodyStatusTimeoutMS}
	for _, name := range all {
		_, err := loadCustodySettings(custodyEnv(map[string]string{name: "<unset>"}))
		if err == nil || errors.Is(err, errCustodyUnset) || !strings.Contains(err.Error(), name) {
			t.Errorf("%s unset while the others are set: %v; want an error that names it", name, err)
		}
	}
	s, err := loadCustodySettings(custodyEnv(nil))
	if err != nil {
		t.Fatal(err)
	}
	if s.Rotation != 60*24*time.Hour || s.KeyCeiling != 90*24*time.Hour || s.AnchorInterval != time.Hour || s.AnchorTolerance != 2*time.Hour || s.StatusTimeout != 1500*time.Millisecond ||
		strings.Join(s.Identities, ",") != "core-trust,core-execution" {
		t.Errorf("the settings read: %+v", s)
	}
}

func TestEveryKeyCustodySettingIsStrictAndNeverEchoesAValue(t *testing.T) {
	bad := map[string][]string{
		EnvCustodyRotationDays:     {"0", "-1", "01", "6.5", " 60", "60 ", "sixty", "99999", "٦٠"},
		EnvCustodyKeyCeilingDays:   {"0", "-90", "090", "9e1", "90d", ""},
		EnvCustodyAnchorIntervalS:  {"0", "-1", "1.5", "0x10", "99999999999999999999"},
		EnvCustodyAnchorToleranceS: {"0", "-1", "1.5", "+5"},
		EnvCustodyStatusTimeoutMS:  {"0", "-1", "1.5", "1e3"},
		EnvCustodyIdentities:       {",", "core-trust,", ",core-trust", "core-trust,core-trust", "Core-Trust", "core trust", "core-trust;admin", "core-trust,,admin"},
	}
	for name, values := range bad {
		for _, v := range values {
			_, err := loadCustodySettings(custodyEnv(map[string]string{name: v}))
			if v == "" {
				if err == nil {
					t.Errorf("%s empty: accepted", name)
				}
				continue
			}
			if err == nil {
				t.Errorf("%s=%q was accepted", name, v)
				continue
			}
			if !strings.Contains(err.Error(), name) || (len(v) > 2 && strings.Contains(err.Error(), v)) {
				t.Errorf("%s=%q: the error %q must name the setting and never the value", name, v, err)
			}
		}
	}
	// a rotation longer than the ceiling is no rotation at all: a key would reach the ceiling before it is rotated
	if _, err := loadCustodySettings(custodyEnv(map[string]string{EnvCustodyRotationDays: "91"})); err == nil {
		t.Error("a rotation interval above the ceiling was accepted")
	}
	if _, err := loadCustodySettings(custodyEnv(map[string]string{EnvCustodyRotationDays: "90"})); err != nil {
		t.Errorf("a rotation interval equal to the ceiling: %v", err)
	}
}

type managedDouble struct{ id string }

func (m managedDouble) KeyID() string   { return m.id }
func (managedDouble) Algorithm() string { return "ED25519" }
func (managedDouble) Backend() string   { return "managed" }
func (managedDouble) Sign(context.Context, []byte) (string, error) {
	return "", errors.New("SYNTHETIC: a double that does not sign")
}

type fileDouble struct{ managedDouble }

func (fileDouble) Backend() string { return "file" }

// The custody the process composes: the identities of the settings, the signers it was given (an identity with none is not managed), the creation time read from signing_key on the caller's transaction.
func TestTheKeyCustodyIsComposedFromTheSettingsTheSignersAndTheDatabase(t *testing.T) {
	admin, dsn := migratedDatabase(t)
	if _, err := admin.Exec(tiDeadline(t), `INSERT INTO tenant (tenant_id, name) VALUES ('ten_cust', 'Synthetic')`); err != nil {
		t.Fatal(err)
	}
	recordsig.All(t, admin, "custody", nil) // a key of every identity, registered now
	login := testpg.TenantLogin(t, admin, dsn, "trust_rw", "ten_cust")
	clk := clock.NewManual(clock.System{}.Now())
	both := map[string]signer.Signer{"core-trust": managedDouble{"core-trust.ed25519.1"}, "core-execution": managedDouble{"core-execution.ed25519.1"}}
	facts := func(sig map[string]signer.Signer, env Env) *modegate.KeyCustody {
		t.Helper()
		f, err := custodyFactsOf(custodyIn{Env: env, Clock: clk, Signers: sig})
		if err != nil || f == nil {
			t.Fatalf("composed: %v %v", f, err)
		}
		return f
	}
	read := func(f *modegate.KeyCustody) (keycustody.Inputs, error) {
		t.Helper()
		tx, err := login.Begin(tiDeadline(t))
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = tx.Rollback(tiDeadline(t)) }()
		return f.Facts(tiDeadline(t), tx, "ten_cust")
	}
	in, err := read(facts(both, custodyEnv(nil)))
	if err != nil {
		t.Fatal(err)
	}
	if in.RotationInterval != 90*24*time.Hour || in.AnchorInterval != time.Hour || in.AnchorTolerance != 2*time.Hour || len(in.Identities) != 2 || in.Now != clk.Now() {
		t.Errorf("the facts carry the settings wrongly: %+v", in)
	}
	if in.RotationAlertAfter != 60*24*time.Hour { // the rotation interval is the alert, the key ceiling is the one hard lapse (the Architect's ruling of 31 Dec 2026, item 4)
		t.Errorf("the rotation alert is read as %v, want the 60-day interval of the settings", in.RotationAlertAfter)
	}
	for _, id := range in.Identities {
		created, ok := in.ActiveKeyCreated[id]
		if !ok || created.After(clk.Now().Add(time.Minute)) || clk.Now().Sub(created) > time.Minute {
			t.Errorf("%s: the creation of the newest active key was read as %v (found %v)", id, created, ok)
		}
		if keycustody.BackendOf(in.Signers[id]) != keycustody.Managed {
			t.Errorf("%s: the composed signer is not read as managed", id)
		}
	}
	// an identity with no composed signer is not managed (never a pass), and a signer that is a key file is not managed
	if in, _ = read(facts(map[string]signer.Signer{"core-trust": managedDouble{"core-trust.ed25519.1"}}, custodyEnv(nil))); keycustody.BackendOf(in.Signers["core-execution"]) == keycustody.Managed {
		t.Error("an identity with no composed signer reads as managed")
	}
	if in, _ = read(facts(map[string]signer.Signer{"core-trust": fileDouble{managedDouble{"core-trust.ed25519.1"}}, "core-execution": managedDouble{"core-execution.ed25519.1"}}, custodyEnv(nil))); keycustody.BackendOf(in.Signers["core-trust"]) == keycustody.Managed {
		t.Error("a key-file signer reads as managed")
	}
	// an identity with no key in signing_key has no creation time: no rotation
	in, _ = read(facts(both, custodyEnv(map[string]string{EnvCustodyIdentities: "core-trust,core-nobody"})))
	if _, ok := in.ActiveKeyCreated["core-nobody"]; ok {
		t.Error("an identity with no key has a creation time")
	}
	// settings that are all unset compose nothing: the gate then has no facts, and a real tenant's GOVERNED stays ASSISTED
	if f, err := custodyFactsOf(custodyIn{Env: Env{Getenv: func(string) string { return "" }}, Clock: clk, Signers: both}); f != nil || !errors.Is(err, errCustodyUnset) {
		t.Errorf("no settings: %v %v", f, err)
	}
	if _, err := custodyFactsOf(custodyIn{Env: custodyEnv(nil), Signers: both}); err == nil {
		t.Error("composed without a clock")
	}
}

// The alert of a lapse is one OPS_ALERT_RAISED on the tenant's own chain, signed by Trust, that names the missing part and no value, and never reaches another tenant's chain.
func TestACustodyLapseIsAlertedOnTheTenantsOwnRecordAndNamesNoValue(t *testing.T) {
	admin, dsn := migratedDatabase(t)
	for _, tn := range []string{"ten_cust", "ten_other"} {
		if _, err := admin.Exec(tiDeadline(t), `INSERT INTO tenant (tenant_id, name) VALUES ($1, 'Synthetic')`, tn); err != nil {
			t.Fatal(err)
		}
	}
	clk := clock.System{}
	app := &chain.Appender{Clock: clk, IDs: ids.New(clk, nil), Signers: recordsig.For(t, admin, "custody-alert", nil, "core-trust")}
	logins := trustBegin{"ten_cust": testpg.TenantLogin(t, admin, dsn, "trust_rw", "ten_cust"), "ten_other": testpg.TenantLogin(t, admin, dsn, "trust_rw", "ten_other")}
	alerts, err := newCustodyAlerts(custodyAlertsIn{Begin: logins, Appender: app, Timeout: 5 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	for _, part := range []error{keycustody.ErrNotManaged, keycustody.ErrNoRotation, keycustody.ErrNotAnchored, modegate.ErrCustodyUnread} {
		alerts.CustodyLapsed(tiDeadline(t), "ten_cust", "cap.synthetic_write", part)
	}
	read := testpg.TenantLogin(t, admin, dsn, "record_read", "ten_cust")
	rows, err := chain.ReadChain(tiDeadline(t), read)
	if err != nil {
		t.Fatal(err)
	}
	var parts []string
	for _, r := range rows {
		if r.EventType != "OPS_ALERT_RAISED" || r.WrittenBy != "core-trust" {
			t.Errorf("an event that is not the alert: %s by %s", r.EventType, r.WrittenBy)
			continue
		}
		p := alertPayload(t, r)
		if p["alert"] != "KEY_CUSTODY_LAPSED" || p["capability_id"] != "cap.synthetic_write" || p["schema_version"] != "1.0" || len(p) != 4 {
			t.Errorf("the payload: %v", p)
		}
		parts = append(parts, p["part"].(string))
	}
	if strings.Join(parts, ",") != "KEYS_NOT_MANAGED,NO_ROTATION_IN_FORCE,CHAIN_NOT_ANCHORED,CUSTODY_UNREAD" {
		t.Errorf("the parts named: %v", parts)
	}
	other, err := chain.ReadChain(tiDeadline(t), testpg.TenantLogin(t, admin, dsn, "record_read", "ten_other"))
	if err != nil || len(other) != 0 {
		t.Errorf("another tenant's chain holds %d events: %v", len(other), err)
	}
	// a rotation that is due is its own alert, on the same chain, naming no value and no key
	alerts.RotationDue(tiDeadline(t), "ten_cust", "cap.synthetic_write")
	rows, _ = chain.ReadChain(tiDeadline(t), read)
	if due := alertPayload(t, rows[len(rows)-1]); due["alert"] != "KEY_ROTATION_DUE" || due["part"] != "ROTATION_DUE" || due["capability_id"] != "cap.synthetic_write" || len(due) != 4 {
		t.Errorf("the rotation alert: %v", due)
	}
	// a tenant with no login, and a part that is not a part of the custody, are never silent and never a panic
	alerts.CustodyLapsed(tiDeadline(t), "ten_unknown", "cap.synthetic_write", keycustody.ErrNotManaged)
	alerts.CustodyLapsed(tiDeadline(t), "ten_cust", "cap.synthetic_write", errors.New("SYNTHETIC 12345 secret-looking value"))
	rows, _ = chain.ReadChain(tiDeadline(t), read)
	if last := alertPayload(t, rows[len(rows)-1]); last["part"] != "CUSTODY_UNREAD" {
		t.Errorf("an unknown part is named %v; it must be the unread part, and never the text of the error", last["part"])
	}
	if _, err := newCustodyAlerts(custodyAlertsIn{Appender: app, Timeout: time.Second}); err == nil {
		t.Error("alerts were built with no login")
	}
	if _, err := newCustodyAlerts(custodyAlertsIn{Begin: logins, Timeout: time.Second}); err == nil {
		t.Error("alerts were built with no appender")
	}
	if _, err := newCustodyAlerts(custodyAlertsIn{Begin: logins, Appender: app}); err == nil {
		t.Error("alerts were built with no deadline")
	}
}

// A2146 through the composition: the ceiling is read from the settings and the creation time from signing_key, so a key registered exactly one ceiling ago stands, one second past does not, and a clock that
// jumps back to before the key was registered is not a fresh key. Another tenant's anchor is no anchor of this one.
func TestTheCeilingIsExactThroughTheCompositionAndAClockJumpIsNoFreshKey(t *testing.T) {
	admin, dsn := migratedDatabase(t)
	for _, tn := range []string{"ten_cust", "ten_other"} {
		if _, err := admin.Exec(tiDeadline(t), `INSERT INTO tenant (tenant_id, name) VALUES ($1, 'Synthetic')`, tn); err != nil {
			t.Fatal(err)
		}
	}
	recordsig.All(t, admin, "ceiling", nil)
	var created time.Time
	if err := admin.QueryRow(tiDeadline(t), `SELECT registered_at FROM signing_key WHERE key_id = 'core-trust.ed25519.1'`).Scan(&created); err != nil {
		t.Fatal(err)
	}
	login := testpg.TenantLogin(t, admin, dsn, "trust_rw", "ten_cust")
	ceiling := 90 * 24 * time.Hour
	plant := func(tenant string, at time.Time) {
		t.Helper()
		if _, err := admin.Exec(tiDeadline(t), `INSERT INTO record_verification_result (tenant_id, verified_at, chain_outcome, events_checked, anchor_outcome, anchors_checked, anchor_findings, newest_anchor_seq, newest_anchor_at)
			VALUES ($1, $2, 'OK', 5, 'OK', 1, 0, 5, $2)`, tenant, at); err != nil {
			t.Fatal(err)
		}
	}
	judge := func(clk clock.Clock) error {
		t.Helper()
		f, err := custodyFactsOf(custodyIn{Env: custodyEnv(map[string]string{EnvCustodyIdentities: "core-trust"}), Clock: clk, Signers: map[string]signer.Signer{"core-trust": managedDouble{"core-trust.ed25519.1"}}})
		if err != nil {
			t.Fatal(err)
		}
		tx, err := login.Begin(tiDeadline(t))
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = tx.Rollback(tiDeadline(t)) }()
		in, err := f.Facts(tiDeadline(t), tx, "ten_cust")
		if err != nil {
			t.Fatal(err)
		}
		return keycustody.Refusal(false, in)
	}
	// ascending, so that the newest verification the status reads is always the one planted for this step
	for _, step := range []struct {
		name string
		age  time.Duration
		held bool
	}{{"the clock jumped back to before the key was registered", -time.Second, false}, {"one second before the ceiling", ceiling - time.Second, true}, {"exactly at the ceiling", ceiling, true},
		{"one second past the ceiling", ceiling + time.Second, false}} {
		clk := clock.NewManual(created.Add(step.age))
		plant("ten_cust", clk.Now().Add(-time.Minute))
		err := judge(clk)
		switch {
		case step.held && err != nil:
			t.Errorf("%s: %v; want GOVERNED to stand", step.name, err)
		case !step.held && !errors.Is(err, keycustody.ErrNoRotation):
			t.Errorf("%s: %v; want ErrNoRotation", step.name, err)
		}
	}
	// wrong tenant: the anchor that is current is another tenant's
	clk := clock.NewManual(created.Add(ceiling + 48*time.Hour))
	plant("ten_other", clk.Now().Add(-time.Minute))
	f, _ := custodyFactsOf(custodyIn{Env: custodyEnv(map[string]string{EnvCustodyIdentities: "core-trust", EnvCustodyKeyCeilingDays: "365"}), Clock: clk, Signers: map[string]signer.Signer{"core-trust": managedDouble{"core-trust.ed25519.1"}}})
	tx, err := login.Begin(tiDeadline(t))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(tiDeadline(t)) }()
	in, err := f.Facts(tiDeadline(t), tx, "ten_cust")
	if err != nil || !errors.Is(keycustody.Refusal(false, in), keycustody.ErrNotAnchored) {
		t.Errorf("another tenant's current anchor held this tenant's custody: %v %v", err, keycustody.Refusal(false, in))
	}
}

// The Architect's ruling of 31 Dec 2026 (items 26 and 7): a rotation that is due is alerted once, and again once for each UTC day while it is still due; never once for each grant issuance.
func TestARotationDueIsAlertedOnceAndThenOnceForEachUTCDayWhileItIsStillDue(t *testing.T) {
	admin, dsn := migratedDatabase(t)
	for _, tn := range []string{"ten_cust", "ten_other"} {
		if _, err := admin.Exec(tiDeadline(t), `INSERT INTO tenant (tenant_id, name) VALUES ($1, 'Synthetic')`, tn); err != nil {
			t.Fatal(err)
		}
	}
	clk := clock.NewManual(time.Date(2026, 12, 31, 10, 0, 0, 0, time.UTC))
	app := &chain.Appender{Clock: clk, IDs: ids.New(clk, nil), Signers: recordsig.For(t, admin, "custody-alert", nil, "core-trust")}
	logins := trustBegin{"ten_cust": testpg.TenantLogin(t, admin, dsn, "trust_rw", "ten_cust"), "ten_other": testpg.TenantLogin(t, admin, dsn, "trust_rw", "ten_other")}
	alerts, err := newCustodyAlerts(custodyAlertsIn{Begin: logins, Appender: app, Timeout: 5 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	read := testpg.TenantLogin(t, admin, dsn, "record_read", "ten_cust")
	count := func() int {
		rows, err := chain.ReadChain(tiDeadline(t), read)
		if err != nil {
			t.Fatal(err)
		}
		return len(rows)
	}
	for i := 0; i < 3; i++ { // three grant issuances on one day: one alert
		alerts.RotationDue(tiDeadline(t), "ten_cust", "cap.synthetic_write")
		clk.Advance(time.Hour)
	}
	if n := count(); n != 1 {
		t.Fatalf("%d alerts for three issuances on one UTC day, want 1", n)
	}
	alerts.RotationDue(tiDeadline(t), "ten_cust", "cap.synthetic_other") // another capability has its own alert
	if n := count(); n != 2 {
		t.Fatalf("%d alerts after another capability's, want 2", n)
	}
	clk.Advance(24 * time.Hour) // the next UTC day, the rotation still due
	alerts.RotationDue(tiDeadline(t), "ten_cust", "cap.synthetic_write")
	alerts.RotationDue(tiDeadline(t), "ten_cust", "cap.synthetic_write")
	if n := count(); n != 3 {
		t.Fatalf("%d alerts on the next UTC day, want 3 (one more)", n)
	}
}

// The Architect's ruling of 31 Dec 2026 (item 26), made persistent (1 Jan 2027): the once-for-each-UTC-day rule survives a restart. A process that starts afresh on the same UTC day, with no memory, does not alert again;
// the next UTC day it does. The day is kept in the database, in the Trust login's own tenant, and a write that failed is not kept.
func TestARestartDoesNotRepeatTodaysRotationAlertButTheNextUTCDayDoes(t *testing.T) {
	admin, dsn := migratedDatabase(t)
	if _, err := admin.Exec(tiDeadline(t), `INSERT INTO tenant (tenant_id, name) VALUES ('ten_cust', 'Synthetic')`); err != nil {
		t.Fatal(err)
	}
	clk := clock.NewManual(time.Date(2026, 12, 31, 10, 0, 0, 0, time.UTC))
	app := &chain.Appender{Clock: clk, IDs: ids.New(clk, nil), Signers: recordsig.For(t, admin, "custody-alert-restart", nil, "core-trust")}
	logins := trustBegin{"ten_cust": testpg.TenantLogin(t, admin, dsn, "trust_rw", "ten_cust")}
	read := testpg.TenantLogin(t, admin, dsn, "record_read", "ten_cust")
	count := func() int {
		rows, err := chain.ReadChain(tiDeadline(t), read)
		if err != nil {
			t.Fatal(err)
		}
		return len(rows)
	}
	process := func() custodyAlerts { // a new process: no memory of any earlier alert
		a, err := newCustodyAlerts(custodyAlertsIn{Begin: logins, Appender: app, Timeout: 5 * time.Second})
		if err != nil {
			t.Fatal(err)
		}
		return a
	}
	process().RotationDue(tiDeadline(t), "ten_cust", "cap.synthetic_write")
	clk.Advance(time.Hour)
	process().RotationDue(tiDeadline(t), "ten_cust", "cap.synthetic_write") // restarted, the same UTC day
	if n := count(); n != 1 {
		t.Fatalf("%d alerts after a restart on the same UTC day, want 1", n)
	}
	clk.Advance(24 * time.Hour)
	process().RotationDue(tiDeadline(t), "ten_cust", "cap.synthetic_write") // restarted, the next UTC day
	if n := count(); n != 2 {
		t.Fatalf("%d alerts on the next UTC day after a restart, want 2", n)
	}
}
