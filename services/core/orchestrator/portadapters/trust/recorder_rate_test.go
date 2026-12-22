package trustport

// BEN-39 P7, ruling A1675 (REQ-TRU-012; INV-12; SYNTHETIC; no database): the Recorder takes the rate's lock in the grant-issue transaction before the Writer runs, counts the
// principal's grants again in the same transaction after the Writer issued its own, and commits only within the declared rate. The lock is keyed by the tenant, the principal
// and the capability.

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Noemai-org/noema/services/core/trust/intake"
)

// rateTx is a recTx that answers the rate's lock and count, and logs the order of what the adapter does in the transaction.
type rateTx struct {
	*recTx
	log   *[]string
	count int
}

func (x *rateTx) Exec(_ context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	name, _ := args[0].(string)
	*x.log = append(*x.log, "lock "+name)
	return pgconn.CommandTag{}, nil
}

func (x *rateTx) QueryRow(_ context.Context, _ string, _ ...any) pgx.Row {
	*x.log = append(*x.log, "count")
	return countRow(x.count)
}

type countRow int

func (n countRow) Scan(dest ...any) error {
	p, ok := dest[0].(*int)
	if !ok {
		return errors.New("SYNTHETIC: the count scans into an int")
	}
	*p = int(n)
	return nil
}

type rateBegin struct{ tx *rateTx }

func (b rateBegin) Begin(context.Context, string) (pgx.Tx, error) { return b.tx, nil }

func TestTheRecordLocksBeforeTheWriteAndCountsAgainAfterIt(t *testing.T) {
	for _, tc := range []struct {
		count   int
		wantErr error
		commits int
	}{{count: 2, commits: 1}, {count: 3, wantErr: ErrRateLimited}} {
		var log []string
		tx := &rateTx{recTx: &recTx{}, log: &log, count: tc.count}
		w := &recWriter{res: recGrants(1), do: func() { log = append(log, "write") }}
		a := &RecorderAdapter{begin: rateBegin{tx}, facts: newRecFacts(), writer: w, txTimeout: recTxTimeout, rates: rateLimitsStub{limit: 2, declared: true}}
		r := recRequest(t, 1)
		r.Agent = &intake.AgentActor{DelegationRef: "dlg_synthrate"} // an agent's ALLOW: the hard rate is the agent's (A1726)
		_, err := a.Record(recCtx(t), r)
		if !errors.Is(err, tc.wantErr) || (tc.wantErr == nil) != (err == nil) {
			t.Fatalf("count %d against a rate of 2: %v; want %v", tc.count, err, tc.wantErr)
		}
		want := []string{"lock " + rateLockName(recTenant, r.PrincipalID, recCap), "write", "count"}
		if !slices.Equal(log, want) {
			t.Fatalf("the transaction did %q; want the lock, then the write, then the count again", log)
		}
		if tx.commits != tc.commits || tx.commits+tx.rollbacks != 1 {
			t.Fatalf("count %d: %d commits, %d rollbacks; want %d commit(s) and the rest rolled back", tc.count, tx.commits, tx.rollbacks, tc.commits)
		}
	}
}

// A1726 (noema#1590; "a Mode 2 PR does not change Mode 1"; A1675): the grant-issue transaction's rate is the agent's only. A person's ALLOW (no agent on the request)
// takes no rate lock and is not counted again, so a count over the declared rate does not refuse it: Mode 1 writes stay as they were before BEN-39 P7.
func TestA1726APersonsRecordTakesNoRateLockAndIsNotRefused(t *testing.T) {
	var log []string
	tx := &rateTx{recTx: &recTx{}, log: &log, count: 3}
	w := &recWriter{res: recGrants(1), do: func() { log = append(log, "write") }}
	a := &RecorderAdapter{begin: rateBegin{tx}, facts: newRecFacts(), writer: w, txTimeout: recTxTimeout, rates: rateLimitsStub{limit: 2, declared: true}}
	r := recRequest(t, 1)
	if r.Agent != nil {
		t.Fatal("recRequest is a person's request: the test needs one")
	}
	if _, err := a.Record(recCtx(t), r); err != nil {
		t.Fatalf("a person's ALLOW with a count over the rate: %v; want it recorded as before P7 (A1726)", err)
	}
	if !slices.Equal(log, []string{"write"}) || tx.commits != 1 {
		t.Fatalf("the transaction did %q with %d commits; want the write alone, committed", log, tx.commits)
	}
}
