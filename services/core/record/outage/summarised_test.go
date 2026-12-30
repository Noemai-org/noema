package outage_test

// SEC-24, A2390a (REQ-AUD-001, REQ-SEC-001, REQ-SEC-004; INV-07, INV-12, INV-29). The function that marks an outage as summarised: it needs the summary event to exist in the tenant's Record, takes the
// tenant from the login and never from an argument, and only the orchestrator's login may call it. Real PostgreSQL, real chain; the logins are the deployment's own groups.

import (
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/internal/testpg"
	"github.com/Noemai-org/noema/services/core/platform/signoutage"
	"github.com/Noemai-org/noema/services/core/record/outage"
)

func sqlState(err error) string {
	var pg *pgconn.PgError
	if errors.As(err, &pg) {
		return pg.Code
	}
	return ""
}

// endedOutage makes one ended outage that has no summary yet, and returns its identifier.
func endedOutage(t *testing.T, tn *tenantWorld) string {
	t.Helper()
	tr := tn.tracker()
	refuse(t, tr, tn.id, 1, signoutage.GrantIssuance)
	if err := tr.Recovered(ctx(t), tn.id, signoutage.GrantIssuance); err != nil {
		t.Fatal(err)
	}
	var id string
	if err := tn.w.admin.QueryRow(ctx(t), `SELECT outage_id FROM signing_outage WHERE tenant_id = $1 AND ended_at IS NOT NULL AND summary_event_id IS NULL`, tn.id).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func summaryOf(t *testing.T, tn *tenantWorld, outageID string) *string {
	t.Helper()
	var s *string
	if err := tn.w.admin.QueryRow(ctx(t), `SELECT summary_event_id FROM signing_outage WHERE tenant_id = $1 AND outage_id = $2`, tn.id, outageID).Scan(&s); err != nil {
		t.Fatal(err)
	}
	return s
}

// A summary that names an event that is not in the Record is refused, and the outage stays unsummarised (REQ-AUD-001: no outage is marked as reported when nothing reported it).
func TestSummarisedRefusesAnEventThatIsNotInTheRecord(t *testing.T) {
	w := newWorld(t)
	tn := w.tenant(t, tenantA)
	id := endedOutage(t, tn)
	_, err := tn.exec.Exec(ctx(t), `SELECT signing_outage_summarised_t($1, $2)`, id, "recev_nothere01")
	if sqlState(err) != "P0002" {
		t.Fatalf("an event that does not exist was taken as the summary: %v", err)
	}
	if s := summaryOf(t, tn, id); s != nil {
		t.Fatalf("the outage took the identifier %s of an event that does not exist", *s)
	}
}

// An event that exists but is not this outage's summary is refused: another type, another outage, another tenant's.
func TestSummarisedRefusesAnEventThatIsNotThisOutagesSummary(t *testing.T) {
	w := newWorld(t)
	a, b := w.tenant(t, tenantA), w.tenant(t, tenantB)
	idA, _ := endedOutage(t, a), endedOutage(t, b)

	tx, err := a.exec.Begin(ctx(t))
	if err != nil {
		t.Fatal(err)
	}
	other, err := a.appender(nil).Append(ctx(t), tx, appendEvent())
	if err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(ctx(t)); err != nil {
		t.Fatal(err)
	}
	if _, err := a.exec.Exec(ctx(t), `SELECT signing_outage_summarised_t($1, $2)`, idA, other.EventID); sqlState(err) != "P0002" {
		t.Fatalf("an event of another type was taken as the summary: %v", err)
	}

	if n, err := b.tracker().Settle(ctx(t), tenantB); err != nil || n != 1 {
		t.Fatalf("B settled %d (%v)", n, err)
	}
	bEvent := b.events(t)[0].EventID
	if _, err := a.exec.Exec(ctx(t), `SELECT signing_outage_summarised_t($1, $2)`, idA, bEvent); sqlState(err) != "P0002" {
		t.Fatalf("another tenant's summary event was taken for A's outage: %v", err)
	}
	if _, err := b.exec.Exec(ctx(t), `SELECT signing_outage_summarised_t($1, $2)`, idA, bEvent); sqlState(err) != "P0002" {
		t.Fatalf("B's login summarised A's outage: %v", err)
	}
	if summaryOf(t, a, idA) != nil {
		t.Fatal("A's outage was marked summarised by an event that is not its own")
	}
	if n, err := a.tracker().Settle(ctx(t), tenantA); err != nil || n != 1 || len(a.events(t)) != 1 || summaryOf(t, a, idA) == nil {
		t.Fatalf("the genuine summary was not written after the refusals: %d, %v", n, err)
	}
}

// The tenant is the login's: the function has no tenant argument, and a call that names one does not resolve (REQ-SEC-004, INV-12).
func TestSummarisedTakesNoTenantArgument(t *testing.T) {
	w := newWorld(t)
	tn := w.tenant(t, tenantA)
	id := endedOutage(t, tn)
	var nargs int
	var names []string
	if err := w.admin.QueryRow(ctx(t), `SELECT pronargs, coalesce(proargnames, '{}') FROM pg_proc WHERE proname = 'signing_outage_summarised_t'`).Scan(&nargs, &names); err != nil {
		t.Fatal(err)
	}
	if nargs != 2 {
		t.Fatalf("signing_outage_summarised_t has %d arguments, want 2 (the outage and its event)", nargs)
	}
	for _, n := range names {
		if strings.Contains(n, "tenant") {
			t.Fatalf("an argument is named %q: the tenant is the login's", n)
		}
	}
	if _, err := tn.exec.Exec(ctx(t), `SELECT signing_outage_summarised_t($1, $2, $3)`, tenantA, id, "recev_nothere01"); sqlState(err) != "42883" {
		t.Fatalf("a call that names a tenant resolved: %v", err)
	}
}

var fiveFunctions = []string{
	"signing_outage_refused_t(text, text, text, timestamptz)", "signing_outage_recovered_t(text, text, timestamptz)", "signing_outage_waiting_t(text)",
	"signing_outage_next_t(text)", "signing_outage_summarised_t(text, text)",
}

// Only the orchestrator's login may call the signing-outage functions (A2390a, INV-29): not another power's, not an emitter's, not a reader's, not PUBLIC.
func TestOnlyTheOrchestratorLoginMayCallTheOutageFunctions(t *testing.T) {
	w := newWorld(t)
	tn := w.tenant(t, tenantA)
	id := endedOutage(t, tn)
	logins := map[string]*pgxpool.Pool{"record_read": tn.reader}
	for _, g := range []string{"trust_rw", "execution_rw", "outcome_rw", "evidence_rw"} {
		logins[g] = testpg.TenantLogin(t, w.admin, w.dsn, g, tenantA)
	}
	logins["record_emitter (core-edge)"] = testpg.EmitterLogin(t, w.admin, w.dsn, tenantA, "core-edge")
	calls := []string{`SELECT signing_outage_summarised_t('` + id + `', 'recev_nothere01')`, `SELECT signing_outage_waiting_t('` + tenantA + `')`,
		`SELECT signing_outage_next_t('` + tenantA + `')`, `SELECT signing_outage_recovered_t('` + tenantA + `', 'GRANT_ISSUANCE', now())`,
		`SELECT signing_outage_refused_t('` + tenantA + `', 'sgo_01ARZ3NDEKTSV4RRFFQ69G5FAV', 'GRANT_ISSUANCE', now())`}
	for name, p := range logins {
		for _, q := range calls {
			if _, err := p.Exec(ctx(t), q); sqlState(err) != "42501" {
				t.Errorf("%s: %s: want permission denied (42501), got %v", name, q, err)
			}
		}
	}
	// the catalogue: the only grantees of the five functions are the orchestrator group and the owner; nobody holds it through PUBLIC. A role that is a member of the owner (record_append) holds the owner's
	// rights by membership: the migrating roles of this cluster, noema_migrator and the per-database migration logins the platform/db tests create while other packages run, are such members and are the
	// owner's side, not a grantee. The query is over the whole cluster, so without this the result would depend on which other packages run at the same time.
	// A migration login of another package's test lives in the same cluster and is a member of the owner (what the platform/db tests make): it must not decide this test either way.
	member := "zz_outage_owner_member_" + strings.ToLower(strings.ReplaceAll(t.Name(), "/", "_"))
	if _, err := w.admin.Exec(ctx(t), `CREATE ROLE `+member+` NOLOGIN IN ROLE record_append`); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = w.admin.Exec(ctx(t), `DROP ROLE `+member) })
	for _, f := range fiveFunctions {
		rows, err := w.admin.Query(ctx(t), `SELECT r.rolname FROM pg_roles r WHERE r.rolname NOT IN ('record_append') AND NOT r.rolsuper AND NOT pg_has_role(r.oid, 'record_append', 'MEMBER') AND has_function_privilege(r.oid, $1::regprocedure, 'EXECUTE') ORDER BY 1`, "public."+f)
		if err != nil {
			t.Fatal(err)
		}
		got, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			t.Fatal(err)
		}
		for _, r := range got {
			if r != "orchestrator_rw" && !strings.HasPrefix(r, "orchestrator_rw__") {
				t.Errorf("%s can execute %s", r, f)
			}
		}
		var pub bool
		if err := w.admin.QueryRow(ctx(t), `SELECT has_function_privilege('public', $1::regprocedure, 'EXECUTE')`, "public."+f).Scan(&pub); err != nil || pub {
			t.Errorf("PUBLIC can execute %s (%v)", f, err)
		}
	}
}

// INV-29: the deployment creates no login for the model service in the database, and no migration creates one; the orchestrator's logins are the core's own.
func TestNoModelServiceLoginExistsInTheDatabase(t *testing.T) {
	init, err := os.ReadFile("../../../../deploy/compose/postgres/init.sh")
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range strings.Split(string(init), "\n") {
		if strings.Contains(line, "CREATE ROLE") && strings.Contains(strings.ToLower(line), "model") {
			t.Errorf("init.sh creates a role for the model service: %s", line)
		}
	}
	w := newWorld(t)
	var n int
	if err := w.admin.QueryRow(ctx(t), `SELECT count(*) FROM pg_roles WHERE rolname ILIKE '%model%'`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("a role named for the model service exists (%d, %v)", n, err)
	}
}

// look returns an event of the tenant's own Record that looks like a summary in all but one respect: the type, the object it is about, or the tenant that holds it.
func (tn *tenantWorld) look(t *testing.T, eventType, objectRef string) string {
	t.Helper()
	tx, err := tn.exec.Begin(ctx(t))
	if err != nil {
		t.Fatal(err)
	}
	ev := appendEvent()
	ev.TenantID, ev.EventType, ev.ObjectRef = tn.id, eventType, objectRef
	if eventType == outage.EventType {
		ev.SchemaVersion = "4.18"
		ev.Payload = map[string]any{"outage_id": objectRef, "started_at": "2026-12-25T10:00:00.000Z", "ended_at": "2026-12-25T10:01:00.000Z", "refused": map[string]any{"GRANT_ISSUANCE": 1}}
	}
	st, err := tn.appender(nil).Append(ctx(t), tx, ev)
	if err != nil {
		t.Fatalf("append %s: %v", eventType, err)
	}
	if err := tx.Commit(ctx(t)); err != nil {
		t.Fatal(err)
	}
	return st.EventID
}

// Each of the three things a summary event must be is checked on its own, so that dropping one is caught: the type, the outage it is about, and the tenant whose Record holds it.
func TestSummarisedChecksTheTypeTheOutageAndTheTenantOfTheEventEachOnItsOwn(t *testing.T) {
	w := newWorld(t)
	a, b := w.tenant(t, tenantA), w.tenant(t, tenantB)
	id := endedOutage(t, a)
	for name, ev := range map[string]string{
		"another type, about this outage":             a.look(t, "GRANT_SPENT", id),
		"the right type, about another outage":        a.look(t, outage.EventType, "sgo_01ARZ3NDEKTSV4RRFFQ69G5FAV"),
		"the right type and outage, another's Record": b.look(t, outage.EventType, id),
	} {
		if _, err := a.exec.Exec(ctx(t), `SELECT signing_outage_summarised_t($1, $2)`, id, ev); sqlState(err) != "P0002" {
			t.Errorf("%s: taken as the summary: %v", name, err)
		}
	}
	if summaryOf(t, a, id) != nil {
		t.Fatal("the outage was marked summarised by an event that is not its summary")
	}
	good := a.look(t, outage.EventType, id)
	if _, err := a.exec.Exec(ctx(t), `SELECT signing_outage_summarised_t($1, $2)`, id, good); err != nil {
		t.Fatalf("a genuine summary event of the outage was refused: %v", err)
	}
	if s := summaryOf(t, a, id); s == nil || *s != good {
		t.Fatalf("the outage did not take its summary event: %v", s)
	}
}
