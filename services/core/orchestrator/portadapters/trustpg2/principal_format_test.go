package trustpg2_test

// TRU-RELEASE-2 (REQ-TRU-017, REQ-SEC-004, REQ-AUD-001; INV-12; A761, A1836; the C2 read of 0100 and 0101): ONE principal id format. The Record carries a principal only as <kind>:<id>, so one grammar
// (platform/principalid) is what migration 0032's tables (confirmation_request.principal_id and requester_id, confirmation_answer.approver_id, tightened by migration 0102), migration 0100
// (principal_suspension) and migration 0101 (confirmation_refusal_noted) all accept, and what the store's answer and refusal entries accept. Before this, 0032 and 0100 took a colon and '@' and up to 128
// characters, and 0101 took '@' but no colon, so one principal was a valid suspension and an invalid refusal. SYNTHETIC ids only.

import (
	"errors"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trustpg2"
	"github.com/Noemai-org/noema/services/core/platform/principalid"
	"github.com/Noemai-org/noema/services/core/trust/confirm"
)

var principalForms = []struct {
	name string
	id   string
	ok   bool
}{
	{"a usr id", "usr_01ARZ3NDEKTSV4RRFFQ69G5FAV", true},
	{"a short id", "prn_2", true},
	{"one character", "a", true},
	{"every allowed punctuation", "a.b-c_d", true},
	{"64 characters", "a" + strings.Repeat("b", 63), true},
	{"65 characters", "a" + strings.Repeat("b", 64), false},
	{"a colon", "a:b", false},
	{"a kind-and-id", "approver:prn_2", false},
	{"an at sign", "a@b.example", false},
	{"a leading underscore", "_x", false},
	{"a leading dot", ".x", false},
	{"a leading hyphen", "-x", false},
	{"a space", "a b", false},
	{"a trailing newline", "a\n", false},
	{"a leading newline", "\na", false},
	{"a non-ASCII letter", "é", false},
	{"empty", "", false},
	{"128 characters (the old bound)", "a" + strings.Repeat("b", 127), false},
}

func TestOnePrincipalIDFormatAcrossTheThreeMigrations(t *testing.T) {
	w := newReqWorld(t)
	for _, f := range principalForms {
		if principalid.Valid(f.id) != f.ok {
			t.Errorf("%s (%q): principalid.Valid = %v, want %v", f.name, f.id, !f.ok, f.ok)
		}
		// each table, as the superuser with the triggers off (the CHECKs still apply): the CHECK alone decides
		for _, tbl := range []struct{ name, sql string }{
			{"0032 confirmation_request.principal_id", `INSERT INTO confirmation_request (tenant_id, confirmation_request_id, correlation_id, intent_id, intent_version, principal_id, intent_hash, capability_id,
				target_ref, params_hash, evidence_set_hash, plan_hash, policy_version, binding_hash, requirement, requester_id, expires_at)
				SELECT 'ten_aa', 'cfr_fmt', 'cor_1', 'int_1', 1, $1, 'i', 'c', 't', 'p', 'e', 'l', 'v',
				  'sha256:' || encode(sha256(convert_to('{"capability_id":"c","evidence_set_hash":"e","intent_hash":"i","params_hash":"p","plan_hash":"l","policy_version":"v","principal_id":"' || $1 || '","target_ref":"t"}', 'UTF8')), 'hex'),
				  'SELF', 'prn_1', now() + interval '1 hour'`},
			{"0032 confirmation_request.requester_id", `INSERT INTO confirmation_request (tenant_id, confirmation_request_id, correlation_id, intent_id, intent_version, principal_id, intent_hash, capability_id,
				target_ref, params_hash, evidence_set_hash, plan_hash, policy_version, binding_hash, requirement, requester_id, expires_at)
				SELECT 'ten_aa', 'cfr_fmt', 'cor_1', 'int_1', 1, 'prn_1', 'i', 'c', 't', 'p', 'e', 'l', 'v',
				  'sha256:' || encode(sha256(convert_to('{"capability_id":"c","evidence_set_hash":"e","intent_hash":"i","params_hash":"p","plan_hash":"l","policy_version":"v","principal_id":"prn_1","target_ref":"t"}', 'UTF8')), 'hex'),
				  'SELF', $1, now() + interval '1 hour'`},
			{"0032 confirmation_answer.approver_id", `INSERT INTO confirmation_answer (tenant_id, confirmation_event_id, confirmation_request_id, response, approver_id, approver_roles) VALUES ('ten_aa', 'cfe_fmt', 'cfr_fmt', 'DECLINE', $1, '{}')`},
			{"0100 principal_suspension", `INSERT INTO principal_suspension (tenant_id, principal_id, suspended_by, suspended_at) VALUES ('ten_aa', $1, 'login', now())`},
			{"0101 confirmation_refusal_noted", `INSERT INTO confirmation_refusal_noted (tenant_id, confirmation_request_id, principal_id) VALUES ('ten_aa', 'cfr_fmt', $1)`},
		} {
			tx, err := w.admin.Begin(reqCtx(t))
			if err != nil {
				t.Fatal(err)
			}
			if _, err := tx.Exec(reqCtx(t), `SET LOCAL session_replication_role = replica`); err != nil {
				t.Fatal(err)
			}
			_, err = tx.Exec(reqCtx(t), tbl.sql, f.id)
			_ = tx.Rollback(reqCtx(t))
			var pe *pgconn.PgError
			switch {
			case f.ok && err != nil:
				t.Errorf("%s: %s (%q) was refused: %v", tbl.name, f.name, f.id, err)
			case !f.ok && !(errors.As(err, &pe) && pe.Code == "23514"):
				t.Errorf("%s: %s (%q) was not refused by a CHECK: %v", tbl.name, f.name, f.id, err)
			}
		}
	}
}

// The store's entries agree: an approver or a refused principal outside the grammar is the form error before anything is written; one inside it is stored and recorded.
func TestTheStoreEntriesTakeTheSamePrincipalFormat(t *testing.T) {
	for _, f := range principalForms {
		w := newReqWorld(t)
		id := w.openFor(t, "MAKER_CHECKER")
		_, aerr := w.a.Answer(reqCtx(t), answerAs(id, f.id, confirm.Accept))
		_, nerr := w.a.NoteRefusal(reqCtx(t), refusalOf(id, f.id))
		if f.ok && (aerr != nil || nerr != nil) {
			t.Errorf("%s (%q): answer %v, note %v, want both accepted", f.name, f.id, aerr, nerr)
		}
		if !f.ok && (!errors.Is(aerr, trustpg2.ErrRequestForm) || !errors.Is(nerr, trustpg2.ErrRequestForm)) {
			t.Errorf("%s (%q): answer %v, note %v, want ErrRequestForm from both", f.name, f.id, aerr, nerr)
		}
		// a principal id outside the one grammar is its own typed refusal (the route refuses it explicitly and never reports it as an outage); a colon is still ErrPrincipalColon, which is one of them
		if !f.ok && f.id != "" && (!errors.Is(aerr, trustpg2.ErrPrincipalForm) || !errors.Is(nerr, trustpg2.ErrPrincipalForm)) {
			t.Errorf("%s (%q): answer %v, note %v, want ErrPrincipalForm from both", f.name, f.id, aerr, nerr)
		}
		if strings.Contains(f.id, ":") && (!errors.Is(aerr, trustpg2.ErrPrincipalColon) || !errors.Is(nerr, trustpg2.ErrPrincipalColon)) {
			t.Errorf("%s (%q): a colon lost its own typed refusal: %v, %v", f.name, f.id, aerr, nerr)
		}
		if !f.ok && (w.rows(t, "confirmation_answer") != 0 || w.rows(t, "confirmation_refusal_noted") != 0 || len(w.sink.refused) != 0) {
			t.Errorf("%s (%q): something was stored or recorded for a principal outside the grammar", f.name, f.id)
		}
	}
}
