package handoff_test

// EXE-18 (REQ-TRU-010, REQ-TRU-017, REQ-SEC-004; INV-04; A1855, A1891; SR's finding on noema#1699): only a handoff whose decision names ASSISTED or GOVERNED is verified. No mode, OFF, READ, SHADOW and a word that
// is no mode are not, whatever else is true of the handoff: Outcome does not ask for them, and the database refuses the row. All data is SYNTHETIC.

import (
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/outcome/handoff"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

// openedPast plants a true opening whatever the mode, as if the opening itself had let it through, and returns its event.
func (w *world) openedPast(ref string) (event string) {
	w.t.Helper()
	w.tx(w.adm[tenantA], func(tx pgx.Tx) error {
		version, _ := contracts.EventMinor("HANDOFF_OPENED")
		st, err := w.rec.Append(ctx(w.t), tx, chain.Event{TenantID: tenantA, CorrelationID: corr, WrittenBy: "admin", Actor: operator, EventType: "HANDOFF_OPENED", ObjectRef: ref, SchemaVersion: version, Payload: map[string]any{"handoff_ref": ref}})
		event = st.EventID
		return err
	})
	w.tx(w.admin, func(tx pgx.Tx) error {
		for _, q := range []string{`ALTER TABLE handoff_opened DISABLE TRIGGER handoff_opened_bound`,
			`INSERT INTO handoff_opened (tenant_id, handoff_ref, opened_by, opened_at, event_id) SELECT tenant_id, object_ref, 'operator:op_synthetic_1', at, event_id FROM record_event WHERE event_id = '` + event + `'`,
			`ALTER TABLE handoff_opened ENABLE ALWAYS TRIGGER handoff_opened_bound`} {
			if _, err := tx.Exec(ctx(w.t), q); err != nil {
				return err
			}
		}
		return nil
	})
	return event
}

func TestOnlyALiveModeIsVerified(t *testing.T) {
	for name, c := range map[string]struct {
		mode any
		live bool
	}{
		"NULL": {nil, false}, "empty": {"", false}, "OFF": {"OFF", false}, "READ": {"READ", false}, "SHADOW": {"SHADOW", false}, "a word that is no mode": {"LIVE", false},
		"ASSISTED": {"ASSISTED", true}, "GOVERNED": {"GOVERNED", true},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			v := w.setting(tenantA, console, 0)
			made := func(suffix string) string { return w.escalatedAs(tenantA, suffix, v, map[string]any{"mode": c.mode}) }
			opened, stepped := made("opn1"), made("stp1")
			w.openedPast(opened)
			w.delivered(tenantA, stepped, delivers, "ACHIEVED")
			want := handoff.Report{}
			if c.live {
				want = handoff.Report{Opened: 1, StepVerified: 1}
			}
			if rep := w.sweep(tenantA, 10); rep != want || len(w.verified()) != want.Opened+want.StepVerified { // sweep fails on an error: a row that the database had to refuse was asked for
				t.Errorf("the sweep: %+v, %v; want %+v", rep, w.verified(), want)
			}
			// The database on its own: a row with every other proof in place.
			opened, stepped = made("opn2"), made("stp2")
			opening := w.openedPast(opened)
			for ref, row := range map[string]struct{ basis, event string }{
				opened: {"OPENED", w.append(w.outc[tenantA], tenantA, "core-outcome", "VERDICT", opened, map[string]any{"schema_version": "1.0", "handoff_ref": opened, "basis": "OPENED",
					"verdict": map[string]any{"verdict": "ACHIEVED", "evidence_reads": []string{opening}, "verified_at": "2026-12-24T09:00:00.000Z"}})},
				stepped: {"STEP_VERIFIED", w.delivered(tenantA, stepped, delivers, "ACHIEVED")},
			} {
				_, err := w.outc[tenantA].Exec(ctx(t), `INSERT INTO handoff_verified (tenant_id, handoff_ref, correlation_id, basis, verdict_event_id, verified_at) VALUES ($1, $2, $3, $4, $5, $6)`,
					tenantA, ref, corr, row.basis, row.event, time.Date(2026, 12, 24, 9, 0, 0, 0, time.UTC))
				var pg *pgconn.PgError
				if c.live != (err == nil) || !c.live && (!errors.As(err, &pg) || pg.Code != "23000") {
					t.Errorf("%s in the database: %v; want verified %v", row.basis, err, c.live)
				}
			}
		})
	}
}
