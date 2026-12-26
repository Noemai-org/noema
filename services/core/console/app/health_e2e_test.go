package app

// UI-08 console slice 6, screen 7 (REQ-UI-003, REQ-SEC-001, REQ-SEC-004, REQ-AUD-003; INV-03, INV-12, INV-25, AGENT-21; A1901, A1903, A2028): the System health screen end to end, through the real
// console process, the real console_read login on a migrated database and the real sign-in against the SYNTHETIC provider. The failovers are appended to the Record by the interpreter's own
// recorder, the keys are registered by the database's own function, and the tests count what the database holds, so a page that says something proves something. SYNTHETIC.

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/internal/testpg"
	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/understanding"
	"github.com/Noemai-org/noema/services/core/understanding/interpreter"
)

func (w *world) healthSeed(t *testing.T) {
	t.Helper()
	ctx := context.Background()
	qual := func(tenant, connector, command, tier, from, until string) {
		rec := `{"command":"` + command + `","connector_id":"` + connector + `","qualified_at":"` + from + `","tier":"` + tier + `","valid_until":"` + until + `"}`
		if _, err := w.admin.Exec(ctx, `INSERT INTO connector_qualification (tenant_id, connector_id, command, tier, qualified_at, valid_until, record, record_sha256)
			VALUES ($1,$2,$3,$4,$5::timestamptz,$6::timestamptz,convert_to($7,'UTF8'),'sha256:' || encode(sha256(convert_to($7,'UTF8')),'hex'))`, tenant, connector, command, tier, from, until, rec); err != nil {
			t.Fatal(err)
		}
	}
	qual("ten_aa", "bench-conn", "demo.cap.write", "A", "2026-12-20T08:00:00Z", "2099-01-20T08:00:00Z")
	qual("ten_aa", "bench-conn", "demo.cap.old", "B", "2026-11-02T08:00:00Z", "2026-12-02T08:00:00Z")
	qual("ten_bb", "secret-conn", "demo.cap.secret", "C", "2026-12-20T08:00:00Z", "2099-01-20T08:00:00Z")
	rec := w.appender(t) // registers the Record's signing keys, which are the keys this screen shows
	for tenant, n := range map[string]int{"ten_aa": 1, "ten_bb": 3} {
		pool := testpg.TenantLogin(t, w.admin, w.baseDSN, "orchestrator_rw", tenant)
		r := &interpreter.RecordRecorder{Pool: pool, Appender: rec, Timeout: 10 * time.Second}
		for i := 0; i < n; i++ {
			s := interpreter.Subject{TenantID: tenant, Actor: chain.StoredKind(chain.KindEndUser) + ":usr_synth1", CorrelationID: "corr_hf" + tenant[4:] + string(rune('a'+i))}
			if err := r.Failover(ctx, s, understanding.Failover{FromProvider: "alpha", ToProvider: "beta", Reason: "TIMEOUT"}); err != nil {
				t.Fatalf("failover: %v", err)
			}
		}
	}
}

func (b *consoleBrowser) health() (int, contracts.ConsoleHealthV1, string) {
	b.t.Helper()
	status, body := b.get("/console/v1/health")
	var out contracts.ConsoleHealthV1
	if status == 200 {
		dec := json.NewDecoder(strings.NewReader(body))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&out); err != nil {
			b.t.Fatalf("%v: %s", err, body)
		}
	}
	return status, out, body
}

func recordCount(t *testing.T, p *pgxpool.Pool) int {
	t.Helper()
	var n int
	if err := p.QueryRow(context.Background(), `SELECT count(*) FROM record_event`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestSystemHealthIsReadThroughTheRealConsoleLoginOfItsOwnTenantAndWritesNothing(t *testing.T) { // REQ-UI-003, INV-12, INV-25
	w := newWorld(t)
	w.healthSeed(t)
	w.start(t)
	before := recordCount(t, w.admin)
	b := w.consoleBrowser(t, "ops-person")
	status, h, body := b.health()
	if status != 200 {
		t.Fatalf("%d %s", status, body)
	}
	if h.Connectors.Status != "SHOWN" || len(h.Connectors.Items) != 2 || h.Connectors.Items[0].CommandLabel != "demo cap old" || h.Connectors.Items[0].Qualification != "EXPIRED" ||
		h.Connectors.Items[1].CommandLabel != "demo cap write" || h.Connectors.Items[1].Qualification != "QUALIFIED" || h.Connectors.Items[1].Tier != "A" {
		t.Errorf("connectors %+v", h.Connectors)
	}
	if f := h.AiProviders.Failovers; f.Status != "SHOWN" || f.RecordedTotal == nil || *f.RecordedTotal != 1 {
		t.Errorf("failovers %+v: tenant A has one; tenant B's three are not A's", f)
	}
	if k := h.Keys; k.Status != "SHOWN" || len(k.Items) < 2 {
		t.Errorf("keys %+v: the Record's signers are registered", k)
	} else {
		for _, it := range k.Items {
			if it.State != "ACTIVE" || it.Age == nil || it.Retired != 0 || it.Revoked != 0 || strings.Contains(string(it.IdentityLabel), "-") || strings.ToUpper(string(it.IdentityLabel)[:1]) != string(it.IdentityLabel)[:1] {
				t.Errorf("key %+v", it)
			}
		}
	}
	if h.Connectors.LastAcknowledged.Status != "NO_DATA" || h.Alerts.Status != "NO_SOURCE" || h.Anchoring.Status != "NO_SOURCE" {
		t.Errorf("last acknowledged %+v, alerts %q, anchoring %q", h.Connectors.LastAcknowledged, h.Alerts.Status, h.Anchoring.Status)
	}
	for _, leak := range []string{"secret-conn", "demo cap secret", "ten_bb", "ten_aa", "alpha", "beta", "TIMEOUT", "usr_"} {
		if strings.Contains(body, leak) {
			t.Errorf("the page carries %q", leak)
		}
	}
	if after := recordCount(t, w.admin); after != before {
		t.Errorf("reading the screen changed the Record: %d events before, %d after", before, after)
	}
}

func TestSystemHealthOfATenantWithNothingStoredSaysNoDataAndNeverZero(t *testing.T) { // A1903
	w := newWorld(t)
	w.start(t)
	status, h, body := w.consoleBrowser(t, "ops-person").health()
	if status != 200 || h.Connectors.Status != "NO_DATA" || h.AiProviders.Failovers.Status != "NO_DATA" || h.AiProviders.Failovers.RecordedTotal != nil || h.Keys.Status != "NO_DATA" {
		t.Errorf("%d %s", status, body)
	}
	if strings.Contains(body, `"recorded_total":0`) {
		t.Error("a zero it did not read")
	}
}

func TestSystemHealthRolesAndTheKillSwitchOfTheSameRead(t *testing.T) { // A1905, design note 7.3
	w := newWorld(t)
	w.healthSeed(t)
	w.start(t)
	if status, _, _ := w.consoleBrowser(t, "audit-person").health(); status != 200 {
		t.Errorf("audit: %d", status)
	}
	ap := w.consoleBrowser(t, "approver-person")
	status, body := ap.get("/console/v1/health")
	unknownStatus, unknown := ap.get("/console/v1/nothing-here")
	if status != 404 || unknownStatus != 404 || stripCorr(body) != stripCorr(unknown) {
		t.Errorf("an approver: %d %s, unknown: %d %s", status, body, unknownStatus, unknown)
	}
	if _, err := w.admin.Exec(context.Background(), `UPDATE tenant SET kill_switch = true WHERE tenant_id = 'ten_aa'`); err != nil {
		t.Fatal(err)
	}
	_, h, _ := w.consoleBrowser(t, "ops-person").health()
	if !h.KillSwitch.On {
		t.Errorf("the stored kill switch is on and the page says %+v", h.KillSwitch)
	}
}

func stripCorr(b string) string {
	var m map[string]map[string]any
	_ = json.Unmarshal([]byte(b), &m)
	delete(m["error"], "correlation_id")
	out, _ := json.Marshal(m)
	return string(out)
}
