package store_test

// PGE-02 (REQ-PGE-003, REQ-AUD-001, REQ-SEC-004; INV-12; design v3.4 8.3C): the person origin's store over a real PostgreSQL and the real Record. The flow's final step is one transaction:
// the CONNECTION_CHANGED event, the invitation's use, the key's binding and the connection, or none of them. All data is SYNTHETIC.

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/internal/recordsig"
	"github.com/Noemai-org/noema/services/core/internal/testpg"
	"github.com/Noemai-org/noema/services/core/migrations"
	"github.com/Noemai-org/noema/services/core/personpage/connect"
	"github.com/Noemai-org/noema/services/core/personpage/connection"
	"github.com/Noemai-org/noema/services/core/personpage/store"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/db"
	"github.com/Noemai-org/noema/services/core/platform/ids"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

func TestMain(m *testing.M) { testpg.Main(m) }

func ctx(t testing.TB) context.Context {
	t.Helper()
	c, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	t.Cleanup(cancel)
	return c
}

type world struct {
	admin *pgxpool.Pool
	a, b  *store.Store
	clk   *clock.Manual
}

func newWorld(t *testing.T) *world {
	t.Helper()
	admin, dsn := testpg.NewDatabase(t)
	if _, err := db.Migrate(ctx(t), admin, migrations.FS); err != nil {
		t.Fatal(err)
	}
	clk := clock.NewManual(time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC))
	app := &chain.Appender{Clock: clk, IDs: ids.New(clk, nil), Signers: recordsig.All(t, admin, "personstore", nil)}
	w := &world{admin: admin, clk: clk}
	for _, id := range []string{"ten_aa", "ten_bb"} {
		if _, err := admin.Exec(ctx(t), `INSERT INTO tenant (tenant_id, name) VALUES ($1, 'Synthetic')`, id); err != nil {
			t.Fatal(err)
		}
		s := &store.Store{Pool: testpg.EmitterLogin(t, admin, dsn, id, "core-edge"), Appender: app, Clock: clk, Tenant: id, ConsentLifetime: 15 * time.Minute}
		if id == "ten_aa" {
			w.a = s
		} else {
			w.b = s
		}
	}
	return w
}

func conn(ref, person string) connection.Connection {
	return connection.Connection{Ref: ref, Person: person, State: connection.StateActive, Version: 1, Grants: connection.Grants{Look: []string{"a.look.x"}}}
}

func completed(ref, person string) connect.Event {
	return connect.Event{Name: "CONNECTION_COMPLETED", Tenant: "ten_aa", Connection: ref, Who: person, Before: "pending", After: "connected", At: time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)}
}

func recorded(t *testing.T, w *world, tenant string) int {
	t.Helper()
	var n int
	if err := w.admin.QueryRow(ctx(t), `SELECT count(*) FROM record_event WHERE tenant_id = $1 AND event_type = 'CONNECTION_CHANGED'`, tenant).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// 8.3C.3: a commit writes the Record event and the store together; a commit that the store refuses leaves no Record event.
func TestACommitWritesTheRecordAndTheStoreTogetherOrNeither(t *testing.T) {
	w := newWorld(t)
	if err := w.a.Commit(ctx(t), completed("cnx_one1", "usr_1"), conn("cnx_one1", "usr_1"), "", "key_1"); err != nil {
		t.Fatal(err)
	}
	if recorded(t, w, "ten_aa") != 1 {
		t.Fatal("the connection was stored without its Record event")
	}
	if err := w.a.Commit(ctx(t), completed("cnx_two2", "usr_2"), conn("cnx_two2", "usr_2"), "", "key_1"); err == nil {
		t.Fatal("a key was bound twice")
	}
	if recorded(t, w, "ten_aa") != 1 {
		t.Fatal("a refused commit left a Record event behind")
	}
	if err := w.b.Commit(ctx(t), connect.Event{Name: "CONNECTION_COMPLETED", Tenant: "ten_bb", Connection: "cnx_thr3", Who: "usr_3", Before: "pending", After: "connected", At: w.clk.Now()}, conn("cnx_thr3", "usr_3"), "", "key_1"); !errors.Is(err, connect.ErrRefused) {
		t.Fatalf("another tenant bound a key bound elsewhere: %v", err)
	}
}

// 8.3C.5: a key bound in another tenant reads as bound, with no person named.
func TestAKeyBoundElsewhereReadsAsBoundWithNoName(t *testing.T) {
	w := newWorld(t)
	if err := w.a.Commit(ctx(t), completed("cnx_one1", "usr_1"), conn("cnx_one1", "usr_1"), "", "key_1"); err != nil {
		t.Fatal(err)
	}
	own, found, err := w.a.KeyOwner(ctx(t), "key_1")
	if err != nil || !found || own != "usr_1" {
		t.Fatalf("%q %v %v", own, found, err)
	}
	other, found, err := w.b.KeyOwner(ctx(t), "key_1")
	if err != nil || !found || other != "" {
		t.Fatalf("another tenant sees %q %v %v", other, found, err)
	}
	if _, found, _ := w.b.KeyOwner(ctx(t), "key_unknown"); found {
		t.Fatal("an unknown key is bound")
	}
}

// 8.3C.6: an invitation is found by the digest of its handle, counts mismatches, and is used once inside the commit.
func TestAnInvitationIsUsedOnceInsideTheCommit(t *testing.T) {
	w := newWorld(t)
	d := connect.Digest("handle-1")
	if err := w.a.IssueInvitation(ctx(t), "inv_one1", d, connect.InvitationBound, "usr_1", w.clk.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	inv, err := w.a.Invitation(ctx(t), d)
	if err != nil || inv == nil || inv.Kind != connect.InvitationBound || inv.Person != "usr_1" || inv.State != connect.InvitationIssued || inv.Tenant != "ten_aa" {
		t.Fatalf("%+v %v", inv, err)
	}
	if none, err := w.b.Invitation(ctx(t), d); err != nil || none != nil {
		t.Fatalf("another tenant found the invitation: %+v %v", none, err)
	}
	if n, err := w.a.CountMismatch(ctx(t), d); err != nil || n != 1 {
		t.Fatalf("%d %v", n, err)
	}
	if err := w.a.Commit(ctx(t), completed("cnx_one1", "usr_2"), conn("cnx_one1", "usr_2"), d, "key_1"); err == nil {
		t.Fatal("a bound invitation was used by another person")
	}
	if err := w.a.Commit(ctx(t), completed("cnx_one1", "usr_1"), conn("cnx_one1", "usr_1"), d, "key_1"); err != nil {
		t.Fatal(err)
	}
	if err := w.a.Commit(ctx(t), completed("cnx_two2", "usr_1"), conn("cnx_two2", "usr_1"), d, "key_2"); err == nil {
		t.Fatal("an invitation was used twice")
	}
}

// 8.3A: a consent kept for the page is one use, for its tenant, and is never stored in the clear.
func TestAConsentIsKeptOnceAndOnlyAsItsDigest(t *testing.T) {
	w := newWorld(t)
	c := connect.Consent{Person: "usr_1", Tenant: "ten_aa", Subject: "sub_1", Entry: connect.EntryAgentFirst, PolicyVersion: "p@1", At: w.clk.Now()}
	tok, err := w.a.Put(ctx(t), c)
	if err != nil || len(tok) < 32 {
		t.Fatalf("%q %v", tok, err)
	}
	var n int
	if err := w.admin.QueryRow(ctx(t), `SELECT count(*) FROM pending_consent WHERE token_digest = $1`, tok).Scan(&n); err != nil || n != 0 {
		t.Fatalf("the token is stored in the clear: %d %v", n, err)
	}
	if _, found, _ := w.b.Take(ctx(t), tok); found {
		t.Fatal("another tenant took the consent")
	}
	got, found, err := w.a.Take(ctx(t), tok)
	if err != nil || !found || got.Subject != "sub_1" || got.Person != "usr_1" {
		t.Fatalf("%+v %v %v", got, found, err)
	}
	if _, found, _ := w.a.Take(ctx(t), tok); found {
		t.Fatal("a consent was taken twice")
	}
	tok2, _ := w.a.Put(ctx(t), c)
	w.clk.Advance(16 * time.Minute)
	if _, found, _ := w.a.Take(ctx(t), tok2); found {
		t.Fatal("an expired consent was taken")
	}
}

// E26, 8.6: connections are listed for a person, and a change applies only to the version the page read.
func TestConnectionsAreListedAndChangedAtTheVersionRead(t *testing.T) {
	w := newWorld(t)
	if err := w.a.Commit(ctx(t), completed("cnx_one1", "usr_1"), conn("cnx_one1", "usr_1"), "", "key_1"); err != nil {
		t.Fatal(err)
	}
	list, err := w.a.ConnectionsOf(ctx(t), "usr_1")
	if err != nil || len(list) != 1 || list[0].Ref != "cnx_one1" || list[0].Version != 1 || list[0].Grants.Look[0] != "a.look.x" {
		t.Fatalf("%+v %v", list, err)
	}
	if other, _ := w.a.ConnectionsOf(ctx(t), "usr_2"); len(other) != 0 {
		t.Fatal("another person's list is not empty")
	}
	c := list[0]
	c.State, c.AlwaysAsk = connection.StatePausedByYou, true
	ev := connect.Event{Name: "CONNECTION_PAUSED", Tenant: "ten_aa", Connection: "cnx_one1", Who: "usr_1", Before: "active", After: "paused_by_you", At: w.clk.Now()}
	if ok, err := w.a.Save(ctx(t), ev, c, 1); err != nil || !ok {
		t.Fatalf("%v %v", ok, err)
	}
	if ok, err := w.a.Save(ctx(t), ev, c, 1); err != nil || ok {
		t.Fatalf("a change applied to a moved version: %v %v", ok, err)
	}
	if recorded(t, w, "ten_aa") != 2 {
		t.Fatalf("each change has its Record event: %d", recorded(t, w, "ten_aa"))
	}
}

// The consent lifetime is a Founder value with no default: unset, a consent is not kept at all.
func TestWithNoConsentLifetimeNothingIsKept(t *testing.T) {
	w := newWorld(t)
	s := *w.a
	s.ConsentLifetime = 0
	if tok, err := s.Put(ctx(t), connect.Consent{Tenant: "ten_aa", Subject: "sub_1"}); err == nil || tok != "" {
		t.Fatalf("a consent was kept with no lifetime: %q %v", tok, err)
	}
}

// 8.3D: the operator's list is every connection of this tenant and of no other.
func TestTheOperatorListIsEveryConnectionOfThisTenantOnly(t *testing.T) {
	w := newWorld(t)
	if err := w.a.Commit(ctx(t), completed("cnx_one1", "usr_1"), conn("cnx_one1", "usr_1"), "", "key_1"); err != nil {
		t.Fatal(err)
	}
	if err := w.a.Commit(ctx(t), completed("cnx_two2", "usr_2"), conn("cnx_two2", "usr_2"), "", "key_2"); err != nil {
		t.Fatal(err)
	}
	if err := w.b.Commit(ctx(t), connect.Event{Name: "CONNECTION_COMPLETED", Tenant: "ten_bb", Connection: "cnx_thr3", Who: "usr_3", Before: "pending", After: "connected", At: w.clk.Now()}, conn("cnx_thr3", "usr_3"), "", "key_3"); err != nil {
		t.Fatal(err)
	}
	all, err := w.a.AllConnections(ctx(t))
	if err != nil || len(all) != 2 || all[0].Person == all[1].Person {
		t.Fatalf("%+v %v", all, err)
	}
}
