package db_test

// UI-08 console health, the Record's two sections (REQ-UI-003, REQ-AUD-003, REQ-AUD-005, REQ-SEC-004; INV-12, INV-25, A1903; metrics health.record_verification and health.anchoring): what the console
// reads of the stored verification result through its read-only role. One function, executable by console_read only, of the login's OWN tenant, taking no tenant, returning the newest stored result
// (newest by id, the insertion order, never by the stamp) and nothing else of the table. All data is SYNTHETIC.

import (
	"testing"
	"time"
)

type verifyRow struct {
	At                time.Time
	Chain, Anchor     string
	Events            int64
	Anchors, Findings int32
	NewestSeq         *int64
	NewestAt          *time.Time
}

func (w *consoleWorld) seedVerification(t *testing.T) {
	t.Helper()
	ins := func(tenant, at, chain string, events int, anchor string, anchors, findings int, seq string) {
		t.Helper()
		newestSeq, newestAt := "NULL", "NULL"
		if seq != "" {
			newestSeq, newestAt = seq, "'"+at+"'::timestamptz"
		}
		q := `INSERT INTO record_verification_result (tenant_id, verified_at, chain_outcome, events_checked, anchor_outcome, anchors_checked, anchor_findings, newest_anchor_seq, newest_anchor_at)
			VALUES ('` + tenant + `', '` + at + `'::timestamptz, '` + chain + `', ` + itoa(events) + `, '` + anchor + `', ` + itoa(anchors) + `, ` + itoa(findings) + `, ` + newestSeq + `, ` + newestAt + `)`
		if _, err := w.admin.Exec(ctx(t), q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	ins("ten_a", "2026-12-26T08:00:00Z", "BREAK", 90, "FINDINGS", 2, 1, "4")
	ins("ten_a", "2026-12-25T08:00:00Z", "OK", 100, "OK", 3, 0, "7") // inserted LAST, stamped EARLIER (a verifier whose clock jumped back): the newest by id
	ins("ten_b", "2026-12-26T09:00:00Z", "ERROR", 0, "NOT_CHECKED", 0, 0, "")
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	s := ""
	for n > 0 {
		s = string(rune('0'+n%10)) + s
		n /= 10
	}
	return s
}

func (w *consoleWorld) verification(t *testing.T, which string) []verifyRow {
	t.Helper()
	rows, err := w.pool(which).Query(ctx(t), `SELECT o_verified_at, o_chain_outcome, o_events_checked, o_anchor_outcome, o_anchors_checked, o_anchor_findings, o_newest_anchor_seq, o_newest_anchor_at FROM console_health_verification_t()`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []verifyRow
	for rows.Next() {
		var r verifyRow
		if err := rows.Scan(&r.At, &r.Chain, &r.Events, &r.Anchor, &r.Anchors, &r.Findings, &r.NewestSeq, &r.NewestAt); err != nil {
			t.Fatal(err)
		}
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestTheVerificationReadIsTheNewestStoredResultByIdOfTheLoginsOwnTenantOnly(t *testing.T) { // health.record_verification, INV-12
	w := newConsoleWorld(t)
	if got := w.verification(t, "A"); len(got) != 0 {
		t.Fatalf("no result stored reads %+v, want no row (never a zero result)", got)
	}
	w.seedVerification(t)
	a := w.verification(t, "A")
	if len(a) != 1 || a[0].Chain != "OK" || a[0].Events != 100 || a[0].Anchor != "OK" || a[0].Anchors != 3 || a[0].Findings != 0 || a[0].NewestSeq == nil || *a[0].NewestSeq != 7 || a[0].NewestAt == nil {
		t.Fatalf("tenant A reads %+v, want the one newest row by id (chain OK, 100 events, anchors OK 3, newest anchor 7), not the newest stamp", a)
	}
	b := w.verification(t, "B")
	if len(b) != 1 || b[0].Chain != "ERROR" || b[0].Anchor != "NOT_CHECKED" || b[0].NewestSeq != nil || b[0].NewestAt != nil {
		t.Fatalf("tenant B reads %+v, want only its own ERROR result with no anchor named", b)
	}
}

func TestOnlyAConsoleLoginMayCallTheVerificationRead(t *testing.T) { // INV-25
	w := newConsoleWorld(t)
	if _, err := w.trustA.Exec(ctx(t), `SELECT * FROM console_health_verification_t()`); sqlState(err) != "42501" {
		t.Errorf("trust ran the verification read: %v", err)
	}
	if _, err := w.a.Exec(ctx(t), `SELECT * FROM record_verification_result`); sqlState(err) != "42501" {
		t.Errorf("the console login read the result table directly: %v", err)
	}
}

func TestTheVerificationReadAnswersOnlyTheColumnsTheScreenShows(t *testing.T) { // AGENT-13: nothing of the row that is not shown leaves
	w := newConsoleWorld(t)
	rows, err := w.a.Query(ctx(t), `SELECT * FROM console_health_verification_t()`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	want := "o_verified_at,o_chain_outcome,o_events_checked,o_anchor_outcome,o_anchors_checked,o_anchor_findings,o_newest_anchor_seq,o_newest_anchor_at"
	got := ""
	for i, f := range rows.FieldDescriptions() {
		if i > 0 {
			got += ","
		}
		got += f.Name
	}
	if got != want {
		t.Errorf("the verification read answers %q, want %q", got, want)
	}
}
