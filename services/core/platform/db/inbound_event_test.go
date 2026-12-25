package db_test

// OUT-04 (migration 0104; REQ-API-008, REQ-SEC-004; INV-12, INV-20): the inbox holds an event once, settles it once and changes nothing else of it; a trigger is never changed; both are the login's tenant's
// alone, and the orchestrator's alone. All data is SYNTHETIC.

import (
	"errors"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/internal/testpg"
)

const inboundInsert = `INSERT INTO inbound_event (tenant_id, inbound_event_id, source, event_id, event_type, occurred_at, received_at, subject_ref, body_hash)
	VALUES ('ten_aa', 'ibe_01', 'syn.src.one', 'evt-1', 'thing.changed', now(), now(), 'syn.thing:A-1', 'sha256:' || repeat('a', 64))`

func inboundWorld(t *testing.T) (admin *pgxpool.Pool, dsn string, own *pgxpool.Pool) {
	t.Helper()
	admin, dsn = migratedDSN(t)
	for _, q := range []string{`INSERT INTO tenant (tenant_id, name) VALUES ('ten_aa', 'Synthetic A'), ('ten_bb', 'Synthetic B')`,
		`INSERT INTO investigation (tenant_id, investigation_id, input_received_ref, correlation_id, state, state_version, principal_ref, principal_role, authn_ref, asserted_by)
		VALUES ('ten_aa', 'inv_01', 'recev_01', 'corr_01', 'RECEIVED', 0, 'usr_a', 'approver', 'ses_' || repeat('a', 32), 'synthetic_idp')`} {
		if _, err := admin.Exec(ctx(t), q); err != nil {
			t.Fatal(err)
		}
	}
	return admin, dsn, testpg.TenantLogin(t, admin, dsn, "orchestrator_rw", "ten_aa")
}

// refused runs the statement and wants an error of the class; "" wants none.
func refused(t *testing.T, p *pgxpool.Pool, class, q string) {
	t.Helper()
	_, err := p.Exec(ctx(t), q)
	var pe *pgconn.PgError
	if class == "" {
		if err != nil {
			t.Errorf("%s: %v", q, err)
		}
		return
	}
	if !errors.As(err, &pe) || !strings.HasPrefix(pe.Code, class) {
		t.Errorf("%s: %v; want class %s", q, err, class)
	}
}

func TestAnInboundEventIsKeptOnceAndSettledOnce(t *testing.T) {
	admin, _, own := inboundWorld(t)
	refused(t, own, violation, strings.Replace(strings.Replace(inboundInsert, "body_hash)", "body_hash, disposition, settled_at)", 1), "repeat('a', 64))", "repeat('a', 64), 'TRIGGERED', now())", 1)) // a new event is open
	refused(t, own, "", inboundInsert)
	refused(t, own, violation, strings.Replace(inboundInsert, "ibe_01", "ibe_02", 1)) // the same source and id
	next := strings.NewReplacer("ibe_01", "ibe_03", "'evt-1'", "'evt-2'").Replace(inboundInsert)
	for _, edit := range [][2]string{{"syn.thing:A-1", "no kind"}, {"'sha256:'", "'md5:'"}, {"ibe_03", "evt_01"}, {"thing.changed", "Thing"}, {"'evt-2'", "''"}, {"syn.src.one", "one two"}} {
		refused(t, own, violation, strings.Replace(next, edit[0], edit[1], 1))
	}
	refused(t, own, violation, `UPDATE inbound_event SET disposition = 'TRIGGERED'`) // without its time
	refused(t, own, denied, `UPDATE inbound_event SET subject_ref = 'syn.thing:B'`)
	refused(t, own, denied, `DELETE FROM inbound_event`)
	refused(t, own, denied, `TRUNCATE inbound_event`)
	refused(t, admin, violation, `UPDATE inbound_event SET subject_ref = 'syn.thing:B', disposition = 'TRIGGERED', settled_at = now()`) // for the owner too
	refused(t, own, "", `UPDATE inbound_event SET disposition = 'NOT_WAITING', settled_at = now()`)
	refused(t, own, violation, `UPDATE inbound_event SET disposition = 'TRIGGERED', settled_at = now()`)
	refused(t, own, violation, `UPDATE inbound_event SET disposition = NULL, settled_at = NULL`)
	refused(t, admin, violation, `DELETE FROM inbound_event`)
	refused(t, admin, violation, `TRUNCATE inbound_event CASCADE`)
}

func TestATriggerIsKeptOnceAndNamesItsNotice(t *testing.T) {
	admin, _, own := inboundWorld(t)
	refused(t, own, "", inboundInsert)
	put := func(inv, version, cause, event string) string {
		return `INSERT INTO wait_trigger (tenant_id, investigation_id, state_version, cause, inbound_event_id, triggered_at) VALUES ('ten_aa', '` + inv + `', ` + version + `, '` + cause + `', ` + event + `, now())`
	}
	refused(t, own, violation, put("inv_01", "4", "NOTICE", "NULL"))
	refused(t, own, violation, put("inv_01", "4", "DEADLINE", "'ibe_01'"))
	refused(t, own, violation, put("inv_01", "4", "NOTICE", "'ibe_99'"))
	refused(t, own, violation, put("inv_99", "4", "DEADLINE", "NULL"))
	refused(t, own, violation, put("inv_01", "4", "OTHER", "NULL"))
	refused(t, own, "", put("inv_01", "4", "NOTICE", "'ibe_01'"))
	refused(t, own, violation, put("inv_01", "4", "DEADLINE", "NULL"))
	for _, q := range []string{`UPDATE wait_trigger SET cause = 'DEADLINE'`, `DELETE FROM wait_trigger`, `TRUNCATE wait_trigger`} {
		refused(t, own, denied, q)
		refused(t, admin, violation, q)
	}
}

// The time of a wait is kept once for the version that waits, and never changed.
func TestTheTimeOfAWaitIsKeptOnce(t *testing.T) {
	admin, dsn, own := inboundWorld(t)
	put := func(tenant, inv, version string) string {
		return `INSERT INTO wait_time (tenant_id, investigation_id, state_version, reevaluate_at) VALUES ('` + tenant + `', '` + inv + `', ` + version + `, now())`
	}
	refused(t, own, violation, put("ten_aa", "inv_99", "3"))
	refused(t, own, violation, put("ten_aa", "inv_01", "0"))
	refused(t, own, "", put("ten_aa", "inv_01", "3"))
	refused(t, own, violation, put("ten_aa", "inv_01", "3"))
	refused(t, own, denied, put("ten_bb", "inv_01", "3"))
	for _, q := range []string{`UPDATE wait_time SET reevaluate_at = now()`, `DELETE FROM wait_time`, `TRUNCATE wait_time`} {
		refused(t, own, denied, q)
		refused(t, admin, violation, q)
	}
	for _, role := range []string{"trust_rw", "execution_rw", "outcome_rw", "evidence_rw", "record_read"} {
		refused(t, testpg.TenantLogin(t, admin, dsn, role, "ten_aa"), denied, `SELECT 1 FROM wait_time`)
	}
}

func TestTheInboxIsTheLoginsTenantsAndTheOrchestratorsAlone(t *testing.T) {
	admin, dsn, own := inboundWorld(t)
	refused(t, own, "", inboundInsert)
	refused(t, own, denied, strings.Replace(inboundInsert, "'ten_aa'", "'ten_bb'", 1))
	other := testpg.TenantLogin(t, admin, dsn, "orchestrator_rw", "ten_bb")
	var n int
	if err := other.QueryRow(ctx(t), `SELECT count(*) FROM inbound_event`).Scan(&n); err != nil || n != 0 {
		t.Errorf("another tenant's login sees %d rows, %v", n, err)
	}
	for _, role := range []string{"trust_rw", "execution_rw", "outcome_rw", "evidence_rw", "record_read"} {
		p := testpg.TenantLogin(t, admin, dsn, role, "ten_aa")
		refused(t, p, denied, `SELECT 1 FROM inbound_event`)
		refused(t, p, denied, `SELECT 1 FROM wait_trigger`)
	}
}
