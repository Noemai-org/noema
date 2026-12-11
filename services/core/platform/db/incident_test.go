package db_test

import (
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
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

// lateRemedy is a remedy with its watch open and its INCIDENT_OPENED event appended: what Outcome has when a late success is found. No exposure entry is needed (A1134: the incident records the full
// realised magnitude, and the reservation may already be released).
func (w *prwWorld) lateRemedy(t *testing.T, n int) (remedy, string) {
	t.Helper()
	r := w.remedy(t, n)
	w.mustOpen(t, r)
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
	// A1134: the magnitude is 1 to 2^53-1 (an incident of nothing is no incident, and the largest integer the contracts carry is the largest)
	r2, ev2 := w.lateRemedy(t, 2)
	wantState(t, w.openIncident(w.outA, t, "inc_2", r2.decision, r2.slot, 1, prwUnit, 0, ev2), "23")
	if err := w.openIncident(w.outA, t, "inc_2", r2.decision, r2.slot, 1, prwUnit, 9007199254740991, ev2); err != nil {
		t.Fatalf("a magnitude of 2^53-1: %v", err)
	}
	r3, ev3 := w.lateRemedy(t, 3)
	if err := w.openIncident(w.outA, t, "inc_3", r3.decision, r3.slot, 1, prwUnit, 1, ev3); err != nil {
		t.Fatalf("a magnitude of 1: %v", err)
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

// INV-37, A1134: an incident is of a remedy under watch, in a unit of the right shape (the database checks the shape and never which units a pack declares, INV-14), and of a magnitude that is an
// integer from 1 to 2^53-1.
func TestAnIncidentNeedsAnOpenWatchAndABoundedMagnitude(t *testing.T) {
	w := newPRWWorld(t)
	r, ev := w.lateRemedy(t, 1)
	open := func(id, decision, slot string, epoch int, unit string, magnitude int64) error {
		return w.openIncident(w.outA, t, id, decision, slot, epoch, unit, magnitude, ev)
	}
	for name, err := range map[string]error{
		"another decision":        open("inc_x", "dec_2", r.slot, 1, prwUnit, 7),
		"another slot":            open("inc_x", r.decision, "slot_missing", 1, prwUnit, 7),
		"another epoch":           open("inc_x", r.decision, r.slot, 2, prwUnit, 7),
		"a unit that is no unit":  open("inc_x", r.decision, r.slot, 1, "items", 7),
		"a magnitude of nothing":  open("inc_x", r.decision, r.slot, 1, prwUnit, 0),
		"a negative magnitude":    open("inc_x", r.decision, r.slot, 1, prwUnit, -1),
		"a magnitude past 2^53-1": open("inc_x", r.decision, r.slot, 1, prwUnit, 9007199254740992),
		"a malformed id":          open("inc x", r.decision, r.slot, 1, prwUnit, 7),
	} {
		if err == nil {
			t.Fatalf("%s: the incident opened", name)
		}
		wantState(t, err, "23")
	}
	// a remedy whose watch is closed has no late success to find: the finding is escalated, not absorbed
	closing := w.event(t, w.outA, "ten_a", "core-outcome", "POST_REMEDY_WATCH_CLOSED", r.closes)
	if err := w.closeWatch(w.outA, t, r.watch, "NO_LATE_SUCCESS", "", closing); err != nil {
		t.Fatal(err)
	}
	wantState(t, open("inc_late", r.decision, r.slot, 1, prwUnit, 7), "23")
	// a remedy with no watch
	r3 := w.remedy(t, 3)
	ev3 := w.event(t, w.outA, "ten_a", "core-outcome", "INCIDENT_OPENED", prwBase)
	wantState(t, w.openIncident(w.outA, t, "inc_3", r3.decision, r3.slot, 1, prwUnit, 7, ev3), "23")
	if n := countRows(t, w.admin, "incident"); n != 0 {
		t.Fatalf("%d incidents stored after refusals", n)
	}
}

// A1134 (D6): a real effect is never refused from the Record. The incident records the FULL realised magnitude and needs no exposure entry, no reserved magnitude and no magnitude bound by the
// reservation: with no entry at all, in a unit no envelope exists for (the unit is an opaque pack code, only its shape is checked), and with an entry that was released already, for more than the entry held.
func TestAnIncidentOpensWithNoExposureEntryAndWithAReleasedOne(t *testing.T) {
	w := newPRWWorld(t)
	r1, ev1 := w.lateRemedy(t, 1)
	if n := countRows(t, w.admin, "exposure_entry"); n != 0 {
		t.Fatalf("%d exposure entries before the test starts", n)
	}
	if err := w.openIncident(w.outA, t, "inc_1", r1.decision, r1.slot, 1, "syn.unit.seen_by_no_envelope", 41, ev1); err != nil {
		t.Fatalf("an incident with no exposure entry: %v", err)
	}
	if got := w.incident(t, "inc_1"); got.Unit != "syn.unit.seen_by_no_envelope" || got.Magnitude != 41 {
		t.Fatalf("incident: %+v", got)
	}

	r2 := w.remedy(t, 2)
	w.mustOpen(t, r2)
	w.reserveExposure(t, r2.decision, prwUnit, 5)
	if _, err := w.trustA.Exec(ctx(t), `SELECT * FROM exposure_release($1, 'WATCH_CLOSED')`, r2.decision); err != nil {
		t.Fatalf("release the reservation: %v", err)
	}
	ev2 := w.event(t, w.outA, "ten_a", "core-outcome", "INCIDENT_OPENED", r2.opens.Add(10*time.Minute))
	if err := w.openIncident(w.outA, t, "inc_2", r2.decision, r2.slot, 1, prwUnit, 12, ev2); err != nil {
		t.Fatalf("an incident of a decision whose reservation was released, for more than it held: %v", err)
	}
	if got := w.incident(t, "inc_2"); got.Magnitude != 12 || got.Unit != prwUnit {
		t.Fatalf("incident: %+v", got)
	}
	var kept int
	if err := w.admin.QueryRow(ctx(t), `SELECT count(*) FROM exposure_entry`).Scan(&kept); err != nil || kept != 1 {
		t.Fatalf("exposure entries: %d (%v): opening an incident writes none", kept, err)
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

// INV-37, REQ-AUD-001 (EL's read of noema#1487, nit 3): a LATE_SUCCESS close comes after the INCIDENT_OPENED event of the incident it names, in the chain and in time, as a close with no late
// success comes after the opening event of its watch. A closing event written before the incident's event, or stamped earlier, is refused.
func TestALateSuccessClosesOnlyAfterItsIncidentEvent(t *testing.T) {
	for name, tc := range map[string]struct {
		closingFirst bool          // the closing event is appended before the incident's event (a lower place in the chain)
		closingAt    time.Duration // the closing event's instant after the window opened
	}{
		"closing event earlier in the chain": {closingFirst: true, closingAt: 20 * time.Minute},
		"closing event stamped earlier":      {closingFirst: false, closingAt: 5 * time.Minute},
	} {
		t.Run(name, func(t *testing.T) {
			w := newPRWWorld(t)
			r := w.remedy(t, 1)
			w.mustOpen(t, r)
			var closing, ev string
			if tc.closingFirst {
				closing = w.event(t, w.outA, "ten_a", "core-outcome", "POST_REMEDY_WATCH_CLOSED", r.opens.Add(tc.closingAt))
				ev = w.event(t, w.outA, "ten_a", "core-outcome", "INCIDENT_OPENED", r.opens.Add(10*time.Minute))
			} else {
				ev = w.event(t, w.outA, "ten_a", "core-outcome", "INCIDENT_OPENED", r.opens.Add(10*time.Minute))
				closing = w.event(t, w.outA, "ten_a", "core-outcome", "POST_REMEDY_WATCH_CLOSED", r.opens.Add(tc.closingAt))
			}
			if err := w.openIncident(w.outA, t, "inc_1", r.decision, r.slot, 1, prwUnit, 7, ev); err != nil {
				t.Fatal(err)
			}
			wantState(t, w.closeWatchH(w.outA, t, r.watch, "LATE_SUCCESS", "inc_1", prwHash, closing), "23")
			w.mustStayOpen(t, r.watch)
		})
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

// rawWriters installs two test-only SECURITY DEFINER functions of the administrator (a superuser, which row security does not bind) that write the tables directly, as a future function or a mistake
// might, and returns them as callers run by a mapped Outcome login: a raw close of a watch (watch, result, incident, event, instant; the hash a late success needs is added) and a raw incident insert.
func (w *prwWorld) rawWriters(t *testing.T) (closeRaw func(pool *pgxpool.Pool, watch, result, incident, event string, at time.Time) error, incidentRaw func(pool *pgxpool.Pool, id, decision, slot string, event string) error) {
	t.Helper()
	for _, stmt := range []string{
		`CREATE FUNCTION prw_raw_close(p_watch text, p_result text, p_incident text, p_hash text, p_event text, p_at timestamptz) RETURNS void LANGUAGE sql SECURITY DEFINER AS
		 $$ UPDATE post_remedy_watch SET state = 'CLOSED', result = p_result, incident_id = p_incident, evidence_hash = p_hash, closed_event_id = p_event, closed_at = p_at WHERE post_remedy_watch_id = p_watch $$`,
		`CREATE FUNCTION prw_raw_incident(p_id text, p_decision text, p_slot text, p_event text) RETURNS void LANGUAGE sql SECURITY DEFINER AS
		 $$ INSERT INTO incident (incident_id, tenant_id, decision_id, slot_key, slot_epoch, unit, magnitude, kind, state, opened_at, opened_event_id)
		    SELECT p_id, 'ten_a', p_decision, p_slot, 1, 'syn.unit.items', 3, 'LATE_SUCCESS', 'OPEN', now(), p_event $$`,
		`GRANT EXECUTE ON FUNCTION prw_raw_close(text, text, text, text, text, timestamptz) TO outcome_rw`,
		`GRANT EXECUTE ON FUNCTION prw_raw_incident(text, text, text, text) TO outcome_rw`,
	} {
		if _, err := w.admin.Exec(ctx(t), stmt); err != nil {
			t.Fatalf("install a raw writer: %v", err)
		}
	}
	t.Cleanup(func() {
		_, _ = w.admin.Exec(ctx(t), `DROP FUNCTION IF EXISTS prw_raw_close(text, text, text, text, text, timestamptz)`)
		_, _ = w.admin.Exec(ctx(t), `DROP FUNCTION IF EXISTS prw_raw_incident(text, text, text, text)`)
	})
	closeRaw = func(pool *pgxpool.Pool, watch, result, incident, event string, at time.Time) error {
		_, err := pool.Exec(ctx(t), `SELECT prw_raw_close($1, $2, NULLIF($3, ''), NULLIF($4, ''), $5, $6)`, watch, result, incident, hashFor(result), event, at)
		return err
	}
	incidentRaw = func(pool *pgxpool.Pool, id, decision, slot, event string) error {
		_, err := pool.Exec(ctx(t), `SELECT prw_raw_incident($1, $2, $3, $4)`, id, decision, slot, event)
		return err
	}
	return closeRaw, incidentRaw
}

// A1129 (SR's bug, blocking), INV-37: a watch that has an incident never closes with NO_LATE_SUCCESS, whenever it is tried and by whatever path. The converse: it closes only with LATE_SUCCESS,
// naming that incident. Both rules are on the table, so a writer that skips the functions meets them too.
func TestAWatchThatHasAnIncidentNeverClosesWithNoLateSuccess(t *testing.T) {
	w := newPRWWorld(t)
	closeRaw, _ := w.rawWriters(t)
	r, ev := w.lateRemedy(t, 1)
	if err := w.openIncident(w.outA, t, "inc_1", r.decision, r.slot, 1, prwUnit, 7, ev); err != nil {
		t.Fatal(err)
	}
	late := w.event(t, w.outA, "ten_a", "core-outcome", "POST_REMEDY_WATCH_CLOSED", r.closes.Add(time.Minute)) // the window is over: the one ground for a close with no late success
	for name, err := range map[string]error{
		"the close function":                      w.closeWatch(w.outA, t, r.watch, "NO_LATE_SUCCESS", "", late),
		"the close function, naming the incident": w.closeWatch(w.outA, t, r.watch, "NO_LATE_SUCCESS", "inc_1", late),
		"a writer that skips the function":        closeRaw(w.outA, r.watch, "NO_LATE_SUCCESS", "", late, r.closes.Add(time.Minute)),
	} {
		if err == nil {
			t.Fatalf("%s: the watch closed with no late success although an incident exists on it", name)
		}
		wantState(t, err, "23")
		w.mustStayOpen(t, r.watch)
	}
	// and the owner's own statement
	if _, err := w.admin.Exec(ctx(t), `UPDATE post_remedy_watch SET state = 'CLOSED', result = 'NO_LATE_SUCCESS', closed_event_id = $1, closed_at = $2`, late, r.closes.Add(time.Minute)); err == nil {
		t.Fatal("the owner closed the watch with no late success although an incident exists on it")
	}
	w.mustStayOpen(t, r.watch)
	// the converse: it closes only on a late success naming that incident
	wantState(t, w.closeWatch(w.outA, t, r.watch, "LATE_SUCCESS", "", late), "23")         // a late success naming no incident
	wantState(t, w.closeWatch(w.outA, t, r.watch, "LATE_SUCCESS", "inc_none", late), "23") // a late success naming an incident that is not
	w.mustStayOpen(t, r.watch)
	if err := w.closeWatch(w.outA, t, r.watch, "LATE_SUCCESS", "inc_1", late); err != nil {
		t.Fatalf("the close that names its incident: %v", err)
	}
	if got := w.row(t, r.watch); got.Result != "LATE_SUCCESS" || got.Incident != "inc_1" {
		t.Fatalf("watch: %+v", got)
	}
}

// A1129: the incident side of the same rule, on the table: an incident is inserted only inside an OPEN watch of its own remedy and slot, whoever writes it. A watch that closed with no late success
// takes no incident afterwards, and a remedy with no watch takes none.
func TestTheTableRefusesAnIncidentOutsideAnOpenWatch(t *testing.T) {
	w := newPRWWorld(t)
	_, incidentRaw := w.rawWriters(t)
	r, ev := w.lateRemedy(t, 1)
	r2 := w.remedy(t, 2) // dispatched, no watch
	ev2 := w.event(t, w.outA, "ten_a", "core-outcome", "INCIDENT_OPENED", prwBase)
	wantState(t, incidentRaw(w.outA, "inc_nowatch", r2.decision, r2.slot, ev2), "23")
	wantState(t, incidentRaw(w.outA, "inc_wrongslot", r.decision, "slot_other", ev), "23")
	closing := w.event(t, w.outA, "ten_a", "core-outcome", "POST_REMEDY_WATCH_CLOSED", r.closes)
	if err := w.closeWatch(w.outA, t, r.watch, "NO_LATE_SUCCESS", "", closing); err != nil {
		t.Fatal(err)
	}
	wantState(t, incidentRaw(w.outA, "inc_afterclose", r.decision, r.slot, ev), "23")
	if n := countRows(t, w.admin, "incident"); n != 0 {
		t.Fatalf("%d incidents stored after refusals", n)
	}
	// one incident per decision holds for a writer that skips the function as well
	r3, ev3 := w.lateRemedy(t, 3)
	if err := incidentRaw(w.outA, "inc_3", r3.decision, r3.slot, ev3); err != nil {
		t.Fatalf("a raw incident inside an open watch: %v", err)
	}
	ev3b := w.event(t, w.outA, "ten_a", "core-outcome", "INCIDENT_OPENED", prwBase)
	wantSQLState(t, incidentRaw(w.outA, "inc_3b", r3.decision, r3.slot, ev3b), "23505")
}

// waitForLockWait polls until a statement whose text matches `like` is waiting on a lock held by another transaction: the deterministic point at which a concurrent writer is known to be queued
// behind the first (no sleep of a fixed length decides it).
func (w *prwWorld) waitForLockWait(t *testing.T, like string) {
	t.Helper()
	for range 3000 { // at most 30 seconds, counted in polls (a test reads no wall clock)
		var n int
		if err := w.admin.QueryRow(ctx(t), `SELECT count(*) FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock' AND query LIKE $1`, like).Scan(&n); err != nil {
			t.Fatal(err)
		}
		if n > 0 {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("no statement like %q ever waited on a lock", like)
}

// A1129: open-incident and close-watch serialise, from both orders, with two real concurrent transactions on two connections. Exactly one wins, and a NO_LATE_SUCCESS close never coexists with an
// incident. `how` is the writer: the functions (they lock the watch row, re-check inside the lock), or a writer that skips them (the guard triggers on the tables take the same lock).
func TestOpeningAnIncidentAndClosingTheWatchSerialise(t *testing.T) {
	for _, how := range []string{"functions", "raw writers"} {
		for _, incidentFirst := range []bool{true, false} {
			name := how + ", the incident first"
			if !incidentFirst {
				name = how + ", the close first"
			}
			t.Run(name, func(t *testing.T) {
				w := newPRWWorld(t)
				w.rawWriters(t)
				r, ev := w.lateRemedy(t, 1)
				closing := w.event(t, w.outA, "ten_a", "core-outcome", "POST_REMEDY_WATCH_CLOSED", r.closes.Add(time.Minute)) // after the window
				doIncident := func(tx pgx.Tx) error {
					if how == "functions" {
						_, err := tx.Exec(ctx(t), `SELECT incident_open('inc_1', $1, $2, 1, $3, 7, $4)`, r.decision, r.slot, prwUnit, ev)
						return err
					}
					_, err := tx.Exec(ctx(t), `SELECT prw_raw_incident('inc_1', $1, $2, $3)`, r.decision, r.slot, ev)
					return err
				}
				doClose := func(tx pgx.Tx) error {
					if how == "functions" {
						_, err := tx.Exec(ctx(t), `SELECT post_remedy_watch_close($1, 'NO_LATE_SUCCESS', NULL, NULL, $2)`, r.watch, closing)
						return err
					}
					_, err := tx.Exec(ctx(t), `SELECT prw_raw_close($1, 'NO_LATE_SUCCESS', NULL, NULL, $2, $3)`, r.watch, closing, r.closes.Add(time.Minute))
					return err
				}
				first, err := w.outA.Begin(ctx(t))
				if err != nil {
					t.Fatal(err)
				}
				defer func() { _ = first.Rollback(ctx(t)) }()
				second, err := w.outA.Begin(ctx(t))
				if err != nil {
					t.Fatal(err)
				}
				defer func() { _ = second.Rollback(ctx(t)) }()
				var firstErr, secondErr error
				var queued string
				if incidentFirst {
					firstErr = doIncident(first)
					queued = "%post_remedy_watch_close%"
					if how == "raw writers" {
						queued = "%prw_raw_close%"
					}
				} else {
					firstErr = doClose(first)
					queued = "%incident_open%"
					if how == "raw writers" {
						queued = "%prw_raw_incident%"
					}
				}
				if firstErr != nil {
					t.Fatalf("the first writer, alone: %v", firstErr)
				}
				done := make(chan error, 1)
				go func() {
					if incidentFirst {
						done <- doClose(second)
					} else {
						done <- doIncident(second)
					}
				}()
				w.waitForLockWait(t, queued) // the second writer is queued behind the first's lock on the watch row
				if err := first.Commit(ctx(t)); err != nil {
					t.Fatalf("commit the first writer: %v", err)
				}
				secondErr = <-done
				if secondErr == nil {
					t.Fatalf("both writers went through: an incident and a NO_LATE_SUCCESS close of the same watch")
				}
				wantState(t, secondErr, "23")
				_ = second.Rollback(ctx(t))
				incidents := countRows(t, w.admin, "incident")
				got := w.row(t, r.watch)
				switch {
				case incidentFirst && (incidents != 1 || got.State != "OPEN"):
					t.Fatalf("the incident won: %d incidents, watch %+v", incidents, got)
				case !incidentFirst && (incidents != 0 || got.State != "CLOSED" || got.Result != "NO_LATE_SUCCESS"):
					t.Fatalf("the close won: %d incidents, watch %+v", incidents, got)
				}
				if incidents > 0 && got.Result == "NO_LATE_SUCCESS" {
					t.Fatal("a NO_LATE_SUCCESS close coexists with an incident")
				}
			})
		}
	}
}

// hasIncident reads the watch's flag as the administrator (a superuser, which row security does not bind).
func (w *prwWorld) hasIncident(t testing.TB, watch string) bool {
	t.Helper()
	var f bool
	if err := w.admin.QueryRow(ctx(t), `SELECT has_incident FROM post_remedy_watch WHERE post_remedy_watch_id = $1`, watch).Scan(&f); err != nil {
		t.Fatalf("read has_incident of %s: %v", watch, err)
	}
	return f
}

// A1168 (SR's condition, adopted in full), REQ-VER-007, INV-37: opening an incident also writes `has_incident = true` on the watch row, in the same transaction, under the watch-row lock, by every
// writer (the function, and a writer that skips it: the guard trigger does it). The flag never goes back, and it changes nothing else of the watch.
func TestOpeningAnIncidentSetsTheFlagOnTheWatchRow(t *testing.T) {
	for _, how := range []string{"function", "raw writer"} {
		t.Run(how, func(t *testing.T) {
			w := newPRWWorld(t)
			_, incidentRaw := w.rawWriters(t)
			r, ev := w.lateRemedy(t, 1)
			if w.hasIncident(t, r.watch) {
				t.Fatal("a watch with no incident has the flag set")
			}
			var err error
			if how == "function" {
				err = w.openIncident(w.outA, t, "inc_1", r.decision, r.slot, 1, prwUnit, 7, ev)
			} else {
				err = incidentRaw(w.outA, "inc_1", r.decision, r.slot, ev)
			}
			if err != nil {
				t.Fatal(err)
			}
			if !w.hasIncident(t, r.watch) {
				t.Fatal("an incident was opened and the watch row does not say so")
			}
			w.mustStayOpen(t, r.watch) // the flag is the only change: no result, no closing event, no incident named
			for name, stmt := range map[string]string{
				"clear the flag": `UPDATE post_remedy_watch SET has_incident = false`,
				"clear it and close with no late success": `UPDATE post_remedy_watch SET has_incident = false, state = 'CLOSED', result = 'NO_LATE_SUCCESS'`,
			} {
				if _, err := w.admin.Exec(ctx(t), stmt); err == nil {
					t.Fatalf("%s: the statement went through", name)
				}
				if !w.hasIncident(t, r.watch) {
					t.Fatalf("%s: the flag went back", name)
				}
			}
		})
	}
}

// A1168: the CHECK on the watch row refuses a NO_LATE_SUCCESS result when the flag is set, so that a flagged watch cannot hold that result in any row.
func TestTheWatchRowRefusesNoLateSuccessWhenItsFlagIsSet(t *testing.T) {
	w := newPRWWorld(t)
	var def string
	if err := w.admin.QueryRow(ctx(t), `SELECT coalesce(string_agg(pg_get_constraintdef(oid), ' '), '') FROM pg_constraint WHERE conrelid = 'public.post_remedy_watch'::regclass AND contype = 'c' AND conname = 'post_remedy_watch_no_late_success_with_incident'`).Scan(&def); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(def, "has_incident") || !strings.Contains(def, "NO_LATE_SUCCESS") {
		t.Fatalf("the CHECK post_remedy_watch_no_late_success_with_incident is missing or does not name the flag and the result: %q", def)
	}
	// The guard triggers fire before a CHECK and refuse the same close first, so no statement reaches the constraint while they are on (they are ENABLE ALWAYS). It is read from the catalogue, and the
	// behaviour it adds is the one TestAMistakenCloseIsRefusedAtEveryIsolationLevel shows: a closer that began before the incident cannot land the close.
}

// A1168, A1129 (SR's P1 and the isolation-level condition): a closer that took its snapshot BEFORE an incident committed is refused at READ COMMITTED, REPEATABLE READ and SERIALIZABLE. The refusal is
// not an isolation-level guard: at READ COMMITTED the closer re-reads the watch row and meets the flag; at the two older-snapshot levels both writers update the same row, so the closer gets a
// serialisation failure (40001) instead of closing. The close with no late success never lands, the watch stays OPEN, and the incident stays.
func TestAMistakenCloseIsRefusedAtEveryIsolationLevel(t *testing.T) {
	for _, level := range []pgx.TxIsoLevel{pgx.ReadCommitted, pgx.RepeatableRead, pgx.Serializable} {
		t.Run(string(level), func(t *testing.T) {
			w := newPRWWorld(t)
			r, ev := w.lateRemedy(t, 1)
			closing := w.event(t, w.outA, "ten_a", "core-outcome", "POST_REMEDY_WATCH_CLOSED", r.closes.Add(time.Minute))
			tx, err := w.outA.BeginTx(ctx(t), pgx.TxOptions{IsoLevel: level})
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = tx.Rollback(ctx(t)) }()
			var n int
			if err := tx.QueryRow(ctx(t), `SELECT count(*) FROM post_remedy_watch_read($1)`, r.watch).Scan(&n); err != nil || n != 1 { // the closer's snapshot is taken here, before the incident
				t.Fatalf("read: %d (%v)", n, err)
			}
			if err := w.openIncident(w.outA, t, "inc_1", r.decision, r.slot, 1, prwUnit, 7, ev); err != nil { // committed by another transaction after that snapshot
				t.Fatal(err)
			}
			_, err = tx.Exec(ctx(t), `SELECT post_remedy_watch_close($1, 'NO_LATE_SUCCESS', NULL, NULL, $2)`, r.watch, closing)
			if err == nil {
				t.Fatalf("%s: a close with no late success went through in a transaction that began before the incident", level)
			}
			if level == pgx.ReadCommitted {
				wantState(t, err, "23")
			} else {
				wantSQLState(t, err, "40001")
			}
			_ = tx.Rollback(ctx(t))
			w.mustStayOpen(t, r.watch)
			if got := countRows(t, w.admin, "incident"); got != 1 {
				t.Fatalf("%d incidents, want 1", got)
			}
		})
	}
}

// A1147 (a), A1132, A1133: a remedy that was UNKNOWN and is then confirmed by the finding path of migration 0059 (EFFECT_CONFIRMED, then the settle: UNKNOWN to APPLIED) has its watch opened at
// that moment, and an incident can be opened on the watch in the same transaction as the open, which the Outcome code does when the original's late success has already happened. The watch of a
// slot that is still UNKNOWN opens too (any state but RESERVED and RELEASED).
func TestAWatchOpenedAtALateAchievedTakesAnIncidentInTheSameTransaction(t *testing.T) {
	w := newPRWWorld(t)
	r := w.remedy(t, 1)
	if err := w.advance(w.execA, t, r.slot, 1, "UNKNOWN"); err != nil {
		t.Fatal(err)
	}
	w.mustEffectFinding(t, "fnd_c1", r.slot, 1, "EFFECT_CONFIRMED")
	if err := w.settle(w.outA, t, r.slot, 1, "fnd_c1"); err != nil {
		t.Fatalf("settle the remedy: %v", err)
	}
	if st := w.state(t, r.slot, 1); st != "APPLIED" {
		t.Fatalf("the remedy's slot is %s, want APPLIED", st)
	}
	findings := w.countFindings(t)
	incidentEvent := w.event(t, w.outA, "ten_a", "core-outcome", "INCIDENT_OPENED", r.opens)
	tx, err := w.outA.Begin(ctx(t))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx(t)) }()
	if _, err := tx.Exec(ctx(t), `SELECT post_remedy_watch_open($1, $2, $3, 1, $4, $5, $6)`, r.watch, r.decision, r.slot, r.grant, r.closes.Sub(r.opens).Milliseconds(), r.opened); err != nil {
		t.Fatalf("open the watch of an APPLIED remedy: %v", err)
	}
	if _, err := tx.Exec(ctx(t), `SELECT incident_open('inc_1', $1, $2, 1, $3, 9, $4)`, r.decision, r.slot, prwUnit, incidentEvent); err != nil {
		t.Fatalf("open the incident in the same transaction as the watch: %v", err)
	}
	if err := tx.Commit(ctx(t)); err != nil {
		t.Fatal(err)
	}
	w.mustStayOpen(t, r.watch)
	if got := w.incident(t, "inc_1"); got.State != "OPEN" || got.Magnitude != 9 {
		t.Fatalf("incident: %+v", got)
	}
	closing := w.event(t, w.outA, "ten_a", "core-outcome", "POST_REMEDY_WATCH_CLOSED", r.opens.Add(time.Minute))
	wantState(t, w.closeWatch(w.outA, t, r.watch, "NO_LATE_SUCCESS", "", closing), "23")
	if err := w.closeWatch(w.outA, t, r.watch, "LATE_SUCCESS", "inc_1", closing); err != nil {
		t.Fatalf("close on the late success: %v", err)
	}
	if n := w.countFindings(t); n != findings {
		t.Fatalf("the watch and the incident wrote %d finding rows (A1133)", n-findings)
	}
	if st := w.state(t, r.slot, 1); st != "APPLIED" {
		t.Fatalf("the slot moved to %s: the watch functions never touch a slot", st)
	}

	// a slot that is still UNKNOWN: the watch opens (the late success of the original is then found against it, with no slot move)
	r2 := w.remedy(t, 2)
	if err := w.advance(w.execA, t, r2.slot, 1, "UNKNOWN"); err != nil {
		t.Fatal(err)
	}
	w.mustOpen(t, r2)
	w.mustStayOpen(t, r2.watch)
	// the states that have nothing to watch stay refused: RESERVED and RELEASED
	r3 := w.remedy(t, 3)
	if err := w.advance(w.execA, t, r3.slot, 1, "UNKNOWN"); err != nil {
		t.Fatal(err)
	}
	w.released(t, r3.slot, 1, "fnd_a3", "dec_n3", "grt_n3")
	wantState(t, w.open(w.outA, t, r3), "23")
}
