package main

// A841 (interim, relayed; REQ-EXE-001; INV-03, INV-12, INV-16): the intent source of the write path reads the latest intent hash of the grant's decision as the tenant's own Execution
// login, and fails closed. The pool is a fake of the one method used; the SQL is checked against the real schema by the end-to-end suites. All data is SYNTHETIC.

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/execution/controller"
)

type isRow struct {
	hash string
	err  error
}

func (r isRow) Scan(dest ...any) error {
	if r.err != nil {
		return r.err
	}
	*(dest[0].(*string)) = r.hash
	return nil
}

type isPool struct {
	row  isRow
	sql  string
	args []any
}

func (p *isPool) QueryRow(_ context.Context, sql string, args ...any) pgx.Row {
	p.sql, p.args = sql, args
	return p.row
}

func isCtx(t *testing.T) context.Context {
	t.Helper()
	c, cancel := context.WithTimeout(context.Background(), time.Minute)
	t.Cleanup(cancel)
	return c
}

func TestTheLatestIntentHashIsReadForTheGrantsDecisionAsTheTenantsOwnLogin(t *testing.T) {
	a, b := &isPool{row: isRow{hash: "sha256:" + strings.Repeat("a", 64)}}, &isPool{row: isRow{hash: "sha256:" + strings.Repeat("b", 64)}}
	src := storeIntentSource{pools: map[string]rowQuerier{"ten_aa": a, "ten_bb": b}}
	got, err := src.LatestIntentHash(isCtx(t), controller.Grant{TenantID: "ten_bb", DecisionID: "dec_01"})
	if err != nil || got != "sha256:"+strings.Repeat("b", 64) {
		t.Fatalf("hash %q, %v; want the hash of tenant bb's pool", got, err)
	}
	if a.sql != "" || len(b.args) != 2 || b.args[0] != "dec_01" || b.args[1] != "ten_bb" {
		t.Errorf("tenant aa's pool was asked %q, tenant bb's with %v; want only bb's, for the decision and the tenant", a.sql, b.args)
	}
	for _, want := range []string{"decision_record", "admitted_intent", "intent_hash", "ORDER BY", "version DESC", "LIMIT 1"} {
		if !strings.Contains(b.sql, want) {
			t.Errorf("the query does not mention %q: %s", want, b.sql)
		}
	}
}

func TestAGrantThatCannotBeReadIsAnErrorAndNeverAHash(t *testing.T) {
	good := &isPool{row: isRow{hash: "sha256:" + strings.Repeat("a", 64)}}
	src := storeIntentSource{pools: map[string]rowQuerier{"ten_aa": good}}
	noDeadline := func() context.Context { return context.Background() }
	for name, c := range map[string]struct {
		ctx context.Context
		g   controller.Grant
		p   *isPool
	}{
		"a tenant with no login":  {isCtx(t), controller.Grant{TenantID: "ten_zz", DecisionID: "dec_01"}, nil},
		"no tenant":               {isCtx(t), controller.Grant{DecisionID: "dec_01"}, nil},
		"no decision":             {isCtx(t), controller.Grant{TenantID: "ten_aa"}, nil},
		"no deadline":             {noDeadline(), controller.Grant{TenantID: "ten_aa", DecisionID: "dec_01"}, nil},
		"a decision with no row":  {isCtx(t), controller.Grant{TenantID: "ten_aa", DecisionID: "dec_01"}, &isPool{row: isRow{err: pgx.ErrNoRows}}},
		"a read failure":          {isCtx(t), controller.Grant{TenantID: "ten_aa", DecisionID: "dec_01"}, &isPool{row: isRow{err: errors.New("synthetic")}}},
		"a stored hash off shape": {isCtx(t), controller.Grant{TenantID: "ten_aa", DecisionID: "dec_01"}, &isPool{row: isRow{hash: "not-a-hash"}}},
	} {
		s := src
		if c.p != nil {
			s = storeIntentSource{pools: map[string]rowQuerier{"ten_aa": c.p}}
		}
		if h, err := s.LatestIntentHash(c.ctx, c.g); !errors.Is(err, ErrIntentSource) || h != "" {
			t.Errorf("%s: %q, %v; want ErrIntentSource and no hash", name, h, err)
		}
	}
	if good.sql != "" {
		t.Error("an ungrounded grant reached a pool")
	}
}

func TestNoExecutionPoolIsNoIntentSource(t *testing.T) {
	if s := intentSourceOver(nil); s != nil {
		t.Errorf("source %v; want none, so the write path names the gap", s)
	}
	if s := intentSourceOver(map[string]*pgxpool.Pool{}); s != nil {
		t.Errorf("source %v; want none for an empty set", s)
	}
}

func TestTheCompositionFillsTheIntentSourceOnlyWhenNoneWasGiven(t *testing.T) {
	pool, err := pgxpool.New(context.Background(), "postgres://synthetic:synthetic@127.0.0.1:1/synthetic?pool_min_conns=0") // the pool connects lazily: nothing is dialled
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	parts := &executionParts{ExecutionPools: map[string]*pgxpool.Pool{"ten_aa": pool, "ten_nil": nil}}
	given := &isIntentStub{}
	if got := completeWriteSeams(writePathSeams{Intents: given}, parts); got.Intents != given {
		t.Error("a source that was given was replaced")
	}
	if got := completeWriteSeams(writePathSeams{}, nil); got.Intents != nil {
		t.Error("a source was made with no Execution side")
	}
	got := completeWriteSeams(writePathSeams{}, parts)
	if got.Intents == nil {
		t.Fatal("no source was made although the tenant has an Execution login")
	}
	if _, ok := got.Intents.(storeIntentSource).pools["ten_nil"]; ok {
		t.Error("a tenant with no pool got a reader")
	}
}

type isIntentStub struct{}

func (isIntentStub) LatestIntentHash(context.Context, controller.Grant) (string, error) {
	return "", nil
}
