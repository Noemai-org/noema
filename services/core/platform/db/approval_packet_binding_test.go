package db_test

// CON-12 follow-up for migration 0053 (A1012; SR findings on #1200; REQ-TRU-015, REQ-AUD-001, REQ-SEC-004; SoT 43.2a; INV-11, INV-25). An ACCEPT is the approver's answer to the packet the
// approver was shown, so an ACCEPT of a request that has no stored packet is refused (P2 4) and the answer records the hash of the packet that was stored (the database fills it from the one
// stored packet; a caller cannot name another). The other cases pin what the trigger compares: a member that is absent, null or of the wrong type is a refusal (P2 1), `recorded_at` is the
// database's (P2 2), and the correlation id is compared (P2 3). All data is SYNTHETIC.

import (
	"errors"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
)

const apAnswerWithHash = `INSERT INTO confirmation_answer (tenant_id, confirmation_event_id, confirmation_request_id, response, approver_id, approver_roles, packet_hash)
	VALUES ($1, $2, $3, $4, 'prn_2', ARRAY['reviewer'], $5)`

func apStore(t *testing.T, w *cfWorld, id string) (hash string) {
	t.Helper()
	b, exp := apOpen(t, w, id)
	text, hash := apJSON(t, apDoc("ten_a", id, b, exp))
	if err := w.packet(w.trustA, "ten_a", id, hash, text); err != nil {
		t.Fatal(err)
	}
	return hash
}

// P2 4: an ACCEPT of a request with no stored packet is an integrity violation (class 23), so no approval is recorded for a packet nobody was shown.
func TestAnAcceptOfARequestWithNoStoredPacketIsRefused(t *testing.T) {
	w := newCfWorld(t)
	apOpen(t, w, "cfr_a1")
	wantState(t, w.answerNoPacket(w.trustA, "ten_a", "cfe_a1", "cfr_a1", "prn_2", "ACCEPT"), "23")
	if n := countRows(t, w.admin, "confirmation_answer"); n != 0 {
		t.Fatalf("%d answers after the refusal", n)
	}
}

// A DECLINE needs no packet: refusing is always possible, and a request whose packet could not be assembled is still declined.
func TestADeclineOfARequestWithNoStoredPacketIsRecorded(t *testing.T) {
	w := newCfWorld(t)
	apOpen(t, w, "cfr_a1")
	if err := w.answer(w.trustA, "ten_a", "cfe_a1", "cfr_a1", "prn_2", "DECLINE"); err != nil {
		t.Fatal(err)
	}
	var h *string
	if err := w.admin.QueryRow(ctx(t), `SELECT packet_hash FROM confirmation_answer WHERE confirmation_request_id = 'cfr_a1'`).Scan(&h); err != nil || h != nil {
		t.Fatalf("a decline holds packet_hash %v (%v), want none", h, err)
	}
}

// P2 4, INV-25: an ACCEPT records the hash of the packet that was stored for the request, with no caller naming it.
func TestAnAcceptRecordsTheHashOfTheStoredPacket(t *testing.T) {
	w := newCfWorld(t)
	want := apStore(t, w, "cfr_a1")
	if err := w.answer(w.trustA, "ten_a", "cfe_a1", "cfr_a1", "prn_2", "ACCEPT"); err != nil {
		t.Fatal(err)
	}
	var got string
	if err := w.admin.QueryRow(ctx(t), `SELECT packet_hash FROM confirmation_answer WHERE confirmation_request_id = 'cfr_a1'`).Scan(&got); err != nil || got != want {
		t.Fatalf("the answer holds %q (%v), want the stored packet's %q", got, err, want)
	}
}

// P2 4: a caller that names a hash other than the stored packet's is refused; the one that names the stored hash is the same as naming none.
func TestAnAnswerThatNamesAnotherPacketHashIsRefused(t *testing.T) {
	w := newCfWorld(t)
	want := apStore(t, w, "cfr_a1")
	c, cancel := cfCtx()
	defer cancel()
	wrong := "sha256:" + strings.Repeat("0", 64)
	_, err := w.trustA.Exec(c, apAnswerWithHash, "ten_a", "cfe_a1", "cfr_a1", "ACCEPT", wrong)
	wantState(t, err, "23")
	if _, err := w.trustA.Exec(c, apAnswerWithHash, "ten_a", "cfe_a1", "cfr_a1", "ACCEPT", want); err != nil {
		t.Fatalf("the stored hash named by the caller: %v", err)
	}
	// a DECLINE names no packet
	apStore(t, w, "cfr_a2")
	_, err = w.trustA.Exec(c, apAnswerWithHash, "ten_a", "cfe_a2", "cfr_a2", "DECLINE", want)
	wantState(t, err, "23")
}

// P2 4: a hash is the contract's form or is refused by the column; the stored hash cannot be rewritten.
func TestTheAnswersPacketHashIsOfTheContractsFormAndNeverEdited(t *testing.T) {
	w := newCfWorld(t)
	apStore(t, w, "cfr_a1")
	c, cancel := cfCtx()
	defer cancel()
	_, err := w.trustA.Exec(c, apAnswerWithHash, "ten_a", "cfe_a1", "cfr_a1", "ACCEPT", "sha256:XYZ")
	wantState(t, err, "23")
	if err := w.answer(w.trustA, "ten_a", "cfe_a2", "cfr_a1", "prn_2", "ACCEPT"); err != nil {
		t.Fatal(err)
	}
	if _, err := w.admin.Exec(ctx(t), `UPDATE confirmation_answer SET packet_hash = 'sha256:`+strings.Repeat("1", 64)+`'`); err == nil {
		t.Fatal("the recorded packet hash was edited")
	}
}

// P2 1: each member the trigger compares is refused when it is absent, a JSON null, or of the wrong type (a number or an object where a string stands), and an empty document is refused.
func TestAPacketMissingNullOrMistypedInAComparedMemberIsRefused(t *testing.T) {
	w := newCfWorld(t)
	b, exp := apOpen(t, w, "cfr_a1")
	members := [][]string{{"tenant_id"}, {"confirmation_request_id"}, {"correlation_id"}, {"action", "capability_id"}, {"policy", "policy_version"}, {"hashes", "intent_hash"}, {"hashes", "params_hash"},
		{"hashes", "plan_hash"}, {"hashes", "evidence_set_hash"}, {"eligibility", "evidence_set_hash"}}
	set := func(d map[string]any, path []string, v any, remove bool) {
		for _, k := range path[:len(path)-1] {
			d = d[k].(map[string]any)
		}
		if remove {
			delete(d, path[len(path)-1])
			return
		}
		d[path[len(path)-1]] = v
	}
	for _, m := range members {
		name := strings.Join(m, ".")
		for kind, mutate := range map[string]func(map[string]any){
			"absent": func(d map[string]any) { set(d, m, nil, true) },
			"null":   func(d map[string]any) { set(d, m, nil, false) },
			"number": func(d map[string]any) { set(d, m, 7, false) },
			"object": func(d map[string]any) { set(d, m, map[string]any{"x": 1}, false) },
		} {
			doc := apDoc("ten_a", "cfr_a1", b, exp)
			mutate(doc)
			text, hash := apJSON(t, doc)
			if err := w.packet(w.trustA, "ten_a", "cfr_a1", hash, text); err == nil {
				t.Errorf("%s %s: accepted", name, kind)
			} else {
				wantState(t, err, "23")
			}
		}
	}
	empty := map[string]any{"expires_at": exp.UTC().Format("2006-01-02T15:04:05Z")}
	text, hash := apJSON(t, empty)
	wantState(t, w.packet(w.trustA, "ten_a", "cfr_a1", hash, text), "23")
	if n := countRows(t, w.admin, "approval_packet"); n != 0 {
		t.Fatalf("%d rows after the refusals", n)
	}
}

// P2 2: recorded_at is the database's now(), whatever the caller supplies.
func TestAPacketsRecordedAtIsTheDatabasesClock(t *testing.T) {
	w := newCfWorld(t)
	b, exp := apOpen(t, w, "cfr_a1")
	text, hash := apJSON(t, apDoc("ten_a", "cfr_a1", b, exp))
	c, cancel := cfCtx()
	defer cancel()
	if _, err := w.trustA.Exec(c, `INSERT INTO approval_packet (tenant_id, confirmation_request_id, packet_hash, packet_json, recorded_at) VALUES ('ten_a', 'cfr_a1', $1, $2, '2000-01-01T00:00:00Z')`,
		hash, text); err != nil {
		t.Fatal(err)
	}
	var recent bool
	if err := w.admin.QueryRow(ctx(t), `SELECT recorded_at > now() - interval '1 minute' AND recorded_at <= now() FROM approval_packet WHERE confirmation_request_id = 'cfr_a1'`).Scan(&recent); err != nil || !recent {
		t.Fatalf("recorded_at is not the database's now() (%v): the caller's value was kept", err)
	}
}

// P2 3: the packet's correlation id is the request's. A packet of another correlation shows the approver a request that is not this one's chain.
func TestAPacketOfAnotherCorrelationIsRefused(t *testing.T) {
	w := newCfWorld(t)
	b, exp := apOpen(t, w, "cfr_a1")
	doc := apDoc("ten_a", "cfr_a1", b, exp)
	if doc["correlation_id"] != "cor_1" {
		t.Fatalf("the fixture's correlation id is %v, want the request's cor_1", doc["correlation_id"])
	}
	doc["correlation_id"] = "cor_other"
	text, hash := apJSON(t, doc)
	err := w.packet(w.trustA, "ten_a", "cfr_a1", hash, text)
	var pg *pgconn.PgError
	if !errors.As(err, &pg) {
		t.Fatalf("a packet of another correlation: %v, want a refusal", err)
	}
	wantState(t, err, "23")
}

// P2 3 (nit): another tenant's request and a request that does not exist are refused alike, in code and message, so a packet never reveals that another tenant's request exists.
func TestAPacketForAnotherTenantsRequestAndForNoRequestRefuseAlike(t *testing.T) {
	w := newCfWorld(t)
	b, exp := apOpen(t, w, "cfr_a1") // ten_a's request
	textA, hashA := apJSON(t, apDoc("ten_b", "cfr_a1", b, exp))
	textN, hashN := apJSON(t, apDoc("ten_b", "cfr_none", b, exp))
	errForeign := w.packet(w.trustB, "ten_b", "cfr_a1", hashA, textA)
	errNone := w.packet(w.trustB, "ten_b", "cfr_none", hashN, textN)
	var f, n *pgconn.PgError
	if !errors.As(errForeign, &f) || !errors.As(errNone, &n) {
		t.Fatalf("not refusals: %v, %v", errForeign, errNone)
	}
	if f.Code != n.Code || f.Message != n.Message {
		t.Fatalf("another tenant's request is refused with %s %q, a missing one with %s %q", f.Code, f.Message, n.Code, n.Message)
	}
}

// A1029 (A368 (iv); REQ-TRU-015): the typed refusals of an answer come before the missing-packet refusal. An ACCEPT of a request that has expired is 23E01 and of a request that has a successor is
// 23S01 (the supersession first), whether or not the request has a stored packet; the generic class 23 refusal is for a live request whose packet is missing only. A DECLINE is refused the same
// way, since it needs no packet but needs a live request.
func TestTheTypedRefusalsOfAnAnswerComeBeforeTheMissingPacketRefusal(t *testing.T) {
	w := newCfWorld(t)
	b := cfBinding("tgt_1")
	if err := w.request(t, w.trustA, "ten_a", "cfr_t1", "", b, "SELF", cfShort); err != nil {
		t.Fatal(err)
	}
	w.waitExpired(t, "cfr_t1")
	wantSQLState(t, w.answerNoPacket(w.trustA, "ten_a", "cfe_t1", "cfr_t1", "prn_2", "ACCEPT"), "23E01")
	wantSQLState(t, w.answerNoPacket(w.trustA, "ten_a", "cfe_t2", "cfr_t1", "prn_2", "DECLINE"), "23E01")
	b2 := b
	b2.PlanHash = "sha256:l2"
	if err := w.request(t, w.trustA, "ten_a", "cfr_t3", "cfr_t1", b2, "SELF", cfOpen); err != nil {
		t.Fatal(err)
	}
	wantSQLState(t, w.answerNoPacket(w.trustA, "ten_a", "cfe_t4", "cfr_t1", "prn_2", "ACCEPT"), "23S01")
	// a live request with no packet is still the generic refusal
	wantState(t, w.answerNoPacket(w.trustA, "ten_a", "cfe_t5", "cfr_t3", "prn_2", "ACCEPT"), "23")
	if n := countRows(t, w.admin, "confirmation_answer"); n != 0 {
		t.Errorf("%d answers stored; want none", n)
	}
}
