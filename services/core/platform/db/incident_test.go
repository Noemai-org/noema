package db_test

import (
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// OUT-07 (ruling A1115; A1113: "EXPOSURE_RECORDED ... on Outcome's late-success finding; the room stays taken until the incident closes"; REQ-VER-007, REQ-AUD-001, REQ-SEC-004; INV-37, INV-11,
// INV-12): the `incident` table. An incident is opened by Outcome on a late success found inside a post-remedy watch, with its INCIDENT_OPENED Record event, and it names the realised
// exposure as an integer magnitude in a unit. No ruling names an event that closes an incident (A1113 lists none), so the table has no closed state, no closing column and no function that
// closes: the only state is OPEN, and nothing updates, deletes or truncates a row. That part is stopped and reported as a CONFLICT (status/OUT-07.md); a later migration adds it when a ruling
// names the event. All data is SYNTHETIC.

// reserveExposure puts a reservation of `magnitude` in prwUnit on ten_a's meter for the decision, as Trust does in the spend transaction (the incident is about that exposure).
func (w *prwWorld) reserveExposure(t *testing.T, decision, unit string, magnitude int64) {
	t.Helper()
	if !w.provisioned {
		if _, err := w.admin.Exec(ctx(t), `SELECT provision_exposure_envelope('ten_a', $1, 1000)`, unit); err != nil {
			t.Fatalf("provision: %v", err)
		}
		w.provisioned = true
	}
	if _, err := w.trustA.Exec(ctx(t), `SELECT * FROM exposure_reserve($1, $2, $3)`, unit, magnitude, decision); err != nil {
		t.Fatalf("reserve exposure: %v", err)
	}
}

func (w *prwWorld) openIncident(pool *pgxpool.Pool, t testing.TB, id, decision, slot string, epoch int, unit string, magnitude int64, event string) error {
	_, err := pool.Exec(ctx(t), `SELECT incident_open($1, $2, $3, $4, $5, $6, $7)`, id, decision, slot, epoch, unit, magnitude, event)
	return err
}

type incidentRow struct {
	Decision, Slot, Unit, Kind, State, Event string
	Epoch                                    int
	Magnitude                                int64
	OpenedAt                                 time.Time
}

func (w *prwWorld) incident(t testing.TB, id string) incidentRow {
	t.Helper()
	var r incidentRow
	if err := w.admin.QueryRow(ctx(t), `SELECT decision_id, slot_key, slot_epoch, unit, magnitude, kind, state, opened_at, opened_event_id FROM incident WHERE incident_id = $1`, id).
		Scan(&r.Decision, &r.Slot, &r.Epoch, &r.Unit, &r.Magnitude, &r.Kind, &r.State, &r.OpenedAt, &r.Event); err != nil {
		t.Fatalf("read incident %s: %v", id, err)
	}
	return r
}

// lateRemedy is a remedy with its watch open, its exposure reserved and its INCIDENT_OPENED event appended: what Outcome has when a late success is found.
func (w *prwWorld) lateRemedy(t *testing.T, n int) (remedy, string) {
	t.Helper()
	r := w.remedy(t, n)
	w.mustOpen(t, r)
	w.reserveExposure(t, r.decision, prwUnit, 5)
	return r, w.event(t, w.outA, "ten_a", "core-outcome", "INCIDENT_OPENED", r.opens.Add(10*time.Minute))
}

// REQ-VER-007, REQ-AUD-001: an incident is created OPEN, inside an open watch, with the realised exposure and its own Record event; `opened_at` is that event's instant. The watch then closes with
// LATE_SUCCESS and names the incident.
func TestAnIncidentIsOpenedByALateSuccessAndTheWatchClosesNamingIt(t *testing.T) {
	w := newPRWWorld(t)
	r, ev := w.lateRemedy(t, 1)
	if err := w.openIncident(w.outA, t, "inc_1", r.decision, r.slot, 1, prwUnit, 7, ev); err != nil {
		t.Fatalf("open incident: %v", err)
	}
	got := w.incident(t, "inc_1")
	if got.Decision != r.decision || got.Slot != r.slot || got.Epoch != 1 || got.Unit != prwUnit || got.Magnitude != 7 || got.Kind != "LATE_SUCCESS" || got.State != "OPEN" || got.Event != ev || !got.OpenedAt.Equal(r.opens.Add(10*time.Minute)) {
		t.Fatalf("incident: %+v", got)
	}
	closing := w.event(t, w.outA, "ten_a", "core-outcome", "POST_REMEDY_WATCH_CLOSED", r.opens.Add(11*time.Minute))
	if err := w.closeWatch(w.outA, t, r.watch, "LATE_SUCCESS", "inc_1", closing); err != nil {
		t.Fatalf("close the watch on a late success, before its window ends: %v", err)
	}
	if row := w.row(t, r.watch); row.State != "CLOSED" || row.Result != "LATE_SUCCESS" || row.Incident != "inc_1" || row.ClosedEvent != closing {
		t.Fatalf("watch: %+v", row)
	}
	if after := w.incident(t, "inc_1"); after.State != "OPEN" {
		t.Fatalf("the incident is %s after the watch closed: it stays open until a ruling names how it closes", after.State)
	}
	// a magnitude of nothing is a magnitude (the column is >= 0), and the largest integer the contracts carry is the largest
	r2, ev2 := w.lateRemedy(t, 2)
	if err := w.openIncident(w.outA, t, "inc_2", r2.decision, r2.slot, 1, prwUnit, 0, ev2); err != nil {
		t.Fatalf("a magnitude of 0: %v", err)
	}
}

// INV-37, REQ-AUD-001: an incident opens only on its own Record event: in this tenant's chain, a INCIDENT_OPENED, written by Outcome, used once.
func TestAnIncidentOpensOnlyOnItsOwnRecordEvent(t *testing.T) {
	w := newPRWWorld(t)
	r, good := w.lateRemedy(t, 1)
	for name, ev := range map[string]string{
		"no event named":              "",
		"an event not in the chain":   "recev_made_up",
		"an event of another type":    w.event(t, w.outA, "ten_a", "core-outcome", "POST_REMEDY_WATCH_OPENED", prwBase),
		"an event of another emitter": w.event(t, w.execA, "ten_a", "core-execution", "INCIDENT_OPENED", prwBase),
		"an event of another tenant":  w.event(t, w.outB, "ten_b", "core-outcome", "INCIDENT_OPENED", prwBase),
	} {
		if err := w.openIncident(w.outA, t, "inc_1", r.decision, r.slot, 1, prwUnit, 7, ev); err == nil {
			t.Fatalf("%s: the incident opened", name)
		}
		if n := countRows(t, w.admin, "incident"); n != 0 {
			t.Fatalf("%s: %d incidents stored", name, n)
		}
	}
	if err := w.openIncident(w.outA, t, "inc_1", r.decision, r.slot, 1, prwUnit, 7, good); err != nil {
		t.Fatal(err)
	}
	// the replay, a second incident of the same remedy, and the same event on another remedy
	wantSQLState(t, w.openIncident(w.outA, t, "inc_1", r.decision, r.slot, 1, prwUnit, 7, good), "23505")
	again := w.event(t, w.outA, "ten_a", "core-outcome", "INCIDENT_OPENED", prwBase)
	wantSQLState(t, w.openIncident(w.outA, t, "inc_again", r.decision, r.slot, 1, prwUnit, 7, again), "23505")
	r2, _ := w.lateRemedy(t, 2)
	wantSQLState(t, w.openIncident(w.outA, t, "inc_2", r2.decision, r2.slot, 1, prwUnit, 7, good), "23505")
	if n := countRows(t, w.admin, "incident"); n != 1 {
		t.Fatalf("%d incidents, want 1", n)
	}
}

// INV-37, REQ-TRU-014: an incident is of a remedy under watch, whose exposure was reserved, in the unit it was reserved in, and of a magnitude that is an integer within the contracts' range.
func TestAnIncidentNeedsAnOpenWatchAReservedExposureAndABoundedMagnitude(t *testing.T) {
	w := newPRWWorld(t)
	r, ev := w.lateRemedy(t, 1)
	open := func(id, decision, slot string, epoch int, unit string, magnitude int64) error {
		return w.openIncident(w.outA, t, id, decision, slot, epoch, unit, magnitude, ev)
	}
	for name, err := range map[string]error{
		"another decision":           open("inc_x", "dec_2", r.slot, 1, prwUnit, 7),
		"another slot":               open("inc_x", r.decision, "slot_missing", 1, prwUnit, 7),
		"another epoch":              open("inc_x", r.decision, r.slot, 2, prwUnit, 7),
		"another unit than reserved": open("inc_x", r.decision, r.slot, 1, "syn.unit.other", 7),
		"a unit that is no unit":     open("inc_x", r.decision, r.slot, 1, "items", 7),
		"a negative magnitude":       open("inc_x", r.decision, r.slot, 1, prwUnit, -1),
		"a magnitude past 2^53-1":    open("inc_x", r.decision, r.slot, 1, prwUnit, 9007199254740992),
		"a malformed id":             open("inc x", r.decision, r.slot, 1, prwUnit, 7),
	} {
		if err == nil {
			t.Fatalf("%s: the incident opened", name)
		}
		wantState(t, err, "23")
	}
	// a remedy whose watch is closed has no late success to find: the finding is escalated, not absorbed (exposure_record_late, 23X05)
	closing := w.event(t, w.outA, "ten_a", "core-outcome", "POST_REMEDY_WATCH_CLOSED", r.closes)
	if err := w.closeWatch(w.outA, t, r.watch, "NO_LATE_SUCCESS", "", closing); err != nil {
		t.Fatal(err)
	}
	wantState(t, open("inc_late", r.decision, r.slot, 1, prwUnit, 7), "23")
	// a remedy with a watch and no exposure reserved
	r2 := w.remedy(t, 2)
	w.mustOpen(t, r2)
	ev2 := w.event(t, w.outA, "ten_a", "core-outcome", "INCIDENT_OPENED", prwBase)
	wantState(t, w.openIncident(w.outA, t, "inc_2", r2.decision, r2.slot, 1, prwUnit, 7, ev2), "23")
	// a remedy with no watch
	r3 := w.remedy(t, 3)
	w.reserveExposure(t, r3.decision, prwUnit, 5)
	ev3 := w.event(t, w.outA, "ten_a", "core-outcome", "INCIDENT_OPENED", prwBase)
	wantState(t, w.openIncident(w.outA, t, "inc_3", r3.decision, r3.slot, 1, prwUnit, 7, ev3), "23")
	if n := countRows(t, w.admin, "incident"); n != 0 {
		t.Fatalf("%d incidents stored after refusals", n)
	}
}

// INV-37 (the watch names its incident): a watch closes with LATE_SUCCESS only naming an incident of its own remedy and slot, in this tenant.
func TestAWatchClosesOnALateSuccessOnlyNamingItsOwnIncident(t *testing.T) {
	w := newPRWWorld(t)
	r1, ev1 := w.lateRemedy(t, 1)
	r2, ev2 := w.lateRemedy(t, 2)
	if err := w.openIncident(w.outA, t, "inc_1", r1.decision, r1.slot, 1, prwUnit, 7, ev1); err != nil {
		t.Fatal(err)
	}
	if err := w.openIncident(w.outA, t, "inc_2", r2.decision, r2.slot, 1, prwUnit, 7, ev2); err != nil {
		t.Fatal(err)
	}
	closing := w.event(t, w.outA, "ten_a", "core-outcome", "POST_REMEDY_WATCH_CLOSED", r1.opens.Add(20*time.Minute))
	for name, incident := range map[string]string{"another remedy's incident": "inc_2", "an incident that does not exist": "inc_none"} {
		if err := w.closeWatch(w.outA, t, r1.watch, "LATE_SUCCESS", incident, closing); err == nil {
			t.Fatalf("%s: the watch closed", name)
		}
		w.mustStayOpen(t, r1.watch)
	}
	if err := w.closeWatch(w.outA, t, r1.watch, "LATE_SUCCESS", "inc_1", closing); err != nil {
		t.Fatalf("close naming its own incident: %v", err)
	}
	if row := w.row(t, r1.watch); row.State != "CLOSED" || row.Incident != "inc_1" {
		t.Fatalf("watch: %+v", row)
	}
}

// REQ-AUD-001, INV-37 (SR's condition 3): no update or delete path exists for an incident. The only state is OPEN (the column's check says so, and there is no closing column), no function
// closes an incident, and the owner too is refused every UPDATE, DELETE and TRUNCATE.
func TestNoPathChangesOrClosesAnIncident(t *testing.T) {
	w := newPRWWorld(t)
	r, ev := w.lateRemedy(t, 1)
	if err := w.openIncident(w.outA, t, "inc_1", r.decision, r.slot, 1, prwUnit, 7, ev); err != nil {
		t.Fatal(err)
	}
	for name, stmt := range map[string]string{
		"close":              `UPDATE incident SET state = 'CLOSED'`,
		"change the amount":  `UPDATE incident SET magnitude = 0`,
		"change the unit":    `UPDATE incident SET unit = 'syn.unit.other'`,
		"change the tenant":  `UPDATE incident SET tenant_id = 'ten_b'`,
		"change the event":   `UPDATE incident SET opened_event_id = 'recev_other'`,
		"touch nothing":      `UPDATE incident SET state = state`,
		"delete":             `DELETE FROM incident`,
		"truncate":           `TRUNCATE incident`,
		"truncate, cascaded": `TRUNCATE incident CASCADE`,
	} {
		if _, err := w.admin.Exec(ctx(t), stmt); err == nil {
			t.Fatalf("%s: the statement went through", name)
		}
	}
	if got := w.incident(t, "inc_1"); got.State != "OPEN" || got.Magnitude != 7 || got.Unit != prwUnit {
		t.Fatalf("incident moved: %+v", got)
	}
	var def string
	if err := w.admin.QueryRow(ctx(t), `SELECT pg_get_constraintdef(oid) FROM pg_constraint WHERE conrelid = 'public.incident'::regclass AND contype = 'c' AND conname = 'incident_state_check'`).Scan(&def); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(def, "'OPEN'") || strings.Contains(def, "CLOSED") {
		t.Fatalf("the state check is %q: the only state is OPEN until a ruling names the event that closes an incident", def)
	}
	var closing int
	if err := w.admin.QueryRow(ctx(t), `SELECT count(*) FROM information_schema.columns WHERE table_schema = 'public' AND table_name = 'incident' AND column_name IN ('closed_at', 'closed_event_id')`).Scan(&closing); err != nil || closing != 0 {
		t.Fatalf("the incident table has %d closing columns (%v)", closing, err)
	}
	var fns []string
	rows, err := w.admin.Query(ctx(t), `SELECT proname FROM pg_proc WHERE pronamespace = 'public'::regnamespace AND proname LIKE '%incident%' AND prokind = 'f' AND prorettype <> 'trigger'::regtype ORDER BY 1`)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			t.Fatal(err)
		}
		fns = append(fns, n)
	}
	rows.Close()
	if strings.Join(fns, ",") != "incident_open,incident_read" {
		t.Fatalf("functions about incidents: %v, want incident_open and incident_read only", fns)
	}
}

// REQ-SEC-004, INV-11, INV-12: a login of tenant B reads and opens nothing of tenant A's incidents; Trust and Execution call nothing; the reader returns tenant A's incident to tenant A.
func TestIncidentsAreTheirTenantsAndOutcomesAlone(t *testing.T) {
	w := newPRWWorld(t)
	r, ev := w.lateRemedy(t, 1)
	if err := w.openIncident(w.outA, t, "inc_1", r.decision, r.slot, 1, prwUnit, 7, ev); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := w.outA.QueryRow(ctx(t), `SELECT count(*) FROM incident_read('inc_1')`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("tenant A reads %d of its incident (%v)", n, err)
	}
	if err := w.outB.QueryRow(ctx(t), `SELECT count(*) FROM incident_read('inc_1')`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("tenant B reads %d of tenant A's incident (%v)", n, err)
	}
	evB := w.event(t, w.outB, "ten_b", "core-outcome", "INCIDENT_OPENED", prwBase)
	wantState(t, w.openIncident(w.outB, t, "inc_b", r.decision, r.slot, 1, prwUnit, 7, evB), "23")
	for _, pool := range []*pgxpool.Pool{w.trustA, w.execA} {
		wantSQLState(t, w.openIncident(pool, t, "inc_x", r.decision, r.slot, 1, prwUnit, 7, ev), denied)
		_, err := pool.Exec(ctx(t), `SELECT * FROM incident_read('inc_1')`)
		wantSQLState(t, err, denied)
	}
	if n := countRows(t, w.admin, "incident"); n != 1 {
		t.Fatalf("%d incidents, want 1", n)
	}
}
