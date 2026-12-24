package openstore_test

// EXE-18 (REQ-TRU-010, REQ-TRU-017, REQ-SEC-004; A1855, A1891; SR's finding on noema#1699): only a handoff whose decision names ASSISTED or GOVERNED is opened. No mode, OFF, READ, SHADOW and a word that is no
// mode are refused by the store and by the database, each on its own. All data is SYNTHETIC.

import (
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Noemai-org/noema/services/core/orchestrator/handoff/openstore"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

// absent stands for a decision with no member mode.
type absent struct{}

func TestOnlyALiveModeIsOpened(t *testing.T) {
	w := newWorld(t)
	opened := 0
	for name, c := range map[string]struct {
		mode any
		live bool
	}{
		"01NOMODE": {absent{}, false}, "01NULL": {nil, false}, "01EMPTY": {"", false}, "01OFF": {"OFF", false}, "01READ": {"READ", false}, "01SHADOW": {"SHADOW", false}, "01WORD": {"LIVE", false},
		"01CASE": {"assisted", false}, "01SPACE": {"GOVERNED ", false}, "01ASSISTED": {"ASSISTED", true}, "01GOVERNED": {"GOVERNED", true},
	} {
		decide := func(suffix string) string {
			p := map[string]any{"decision_id": "dec_" + suffix, "decision_outcome": "ESCALATE"}
			if c.mode != (absent{}) {
				p["mode"] = c.mode
			}
			return w.decision(tenantA, suffix, p)
		}
		_, first, err := w.open(tenantA, tenantA, opOne, decide(name))
		if c.live != (err == nil && first) || (c.mode == "SHADOW") != errors.Is(err, openstore.ErrShadow) || (!c.live && c.mode != "SHADOW") != errors.Is(err, openstore.ErrMode) {
			t.Errorf("%s through the store: first %v, %v; want opened %v", name, first, err, c.live)
		}
		// The database on its own: the event is written past the store.
		past := decide(name + "DB")
		err = inTx(ctx(t), w.adm[tenantA], func(tx pgx.Tx) error {
			ev, err := w.app.Append(ctx(t), tx, chain.Event{TenantID: tenantA, CorrelationID: corr, WrittenBy: "admin", Actor: opOne, EventType: "HANDOFF_OPENED", ObjectRef: past, Payload: map[string]any{"handoff_ref": past}})
			if err != nil {
				t.Fatal(err)
			}
			_, err = tx.Exec(ctx(t), `SELECT handoff_open_apply_t($1)`, ev.EventID)
			return err
		})
		var pg *pgconn.PgError
		if c.live != (err == nil) || !c.live && (!errors.As(err, &pg) || pg.Code != "23000") {
			t.Errorf("%s in the database: %v; want opened %v", name, err, c.live)
		}
		if c.live {
			opened += 2
		}
	}
	w.want(opened, opened, "after every mode")
}
