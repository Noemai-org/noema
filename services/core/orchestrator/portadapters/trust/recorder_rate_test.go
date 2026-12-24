package trustport

// TRU-11, ruling A1675 (REQ-TRU-012; INV-12; SYNTHETIC; no database): the Recorder takes the rate's lock in the grant-issue transaction before the Writer runs, counts the
// principal's grants again in the same transaction after the Writer issued its own, and commits only within the declared rate. The lock is keyed by the tenant, the principal
// and the capability.

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Noemai-org/noema/services/core/trust/recorder"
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

// TRU-11, A1726, A1675: a person's ALLOW takes the rate's lock, is counted again after the write and is refused past the declared rate.
func TestA1726APersonsRecordTakesTheRateLockAndIsRefusedPastTheRate(t *testing.T) {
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
		r.DispositionDecisionID = "" // an ordinary write, not a step of a handoff
		if _, err := a.Record(recCtx(t), r); !errors.Is(err, tc.wantErr) || (tc.wantErr == nil) != (err == nil) {
			t.Fatalf("a person's ALLOW, count %d against a rate of 2: %v; want %v", tc.count, err, tc.wantErr)
		}
		if want := []string{"lock " + rateLockName(recTenant, r.PrincipalID, recCap), "write", "count"}; !slices.Equal(log, want) {
			t.Fatalf("the transaction did %q; want the lock, then the write, then the count again", log)
		}
		if tx.commits != tc.commits || tx.commits+tx.rollbacks != 1 {
			t.Fatalf("count %d: %d commits, %d rollbacks; want %d commit(s) and the rest rolled back", tc.count, tx.commits, tx.rollbacks, tc.commits)
		}
	}
}

// TRU-11, REQ-TRU-012: a person's write whose rates are missing, a typed nil included, or cannot be read is refused before the Writer runs (fail closed); a read asks nothing.
func TestAPersonsWriteWithoutUsableRatesIsNotRecordedAndAReadAsksNothing(t *testing.T) {
	cause := errors.New("SYNTHETIC: the tenant's pack cannot answer")
	var typedNil *rateLimitsStub
	for name, tc := range map[string]struct {
		rates TenantRateLimits
		want  error
	}{"no rates": {nil, ErrConfig}, "a typed nil": {typedNil, ErrConfig}, "a limit that cannot be read": {failingLimits{cause}, cause}} {
		for _, steps := range []int{0, 1} {
			var log []string
			tx := &rateTx{recTx: &recTx{}, log: &log}
			w := &recWriter{res: recGrants(steps), do: func() { log = append(log, "write") }}
			a := &RecorderAdapter{begin: rateBegin{tx}, facts: newRecFacts(), writer: w, txTimeout: recTxTimeout, rates: tc.rates}
			_, err := a.Record(recCtx(t), recRequest(t, steps))
			if steps == 0 {
				if err != nil || !slices.Equal(log, []string{"write"}) {
					t.Errorf("%s, a read: %v, %q; want it recorded with no lock and no count", name, err, log)
				}
				continue
			}
			if !errors.Is(err, tc.want) || len(log) != 0 || tx.commits != 0 || tx.rollbacks != 1 {
				t.Errorf("%s, a write: %v, did %q, %d commits; want %v and nothing written", name, err, log, tx.commits, tc.want)
			}
		}
	}
}

// A1968: a step of the handoff plan takes no lock and is not counted, so the hourly limit never blocks a handoff, even when the pack's rates cannot be read. A step outside the plan
// in the same configuration is still held.
func TestA1968AHandoffStepIsNeitherLockedNorCounted(t *testing.T) {
	for name, tc := range map[string]struct {
		plan recorder.EscalationSet
		rate TenantRateLimits
		want []string
	}{
		"a handoff step at the limit":                {recorder.NewEscalationSet(recCap), rateLimitsStub{limit: 1, declared: true}, []string{"write"}},
		"a handoff step, the rates cannot be read":   {recorder.NewEscalationSet(recCap), failingLimits{errors.New("SYNTHETIC")}, []string{"write"}},
		"another write beside a plan of other steps": {recorder.NewEscalationSet("work.cap.synthetic_handoff"), rateLimitsStub{limit: 9, declared: true}, []string{"lock " + rateLockName(recTenant, "usr_88213", recCap), "write", "count"}},
	} {
		var log []string
		tx := &rateTx{recTx: &recTx{}, log: &log, count: 9}
		w := &recWriter{res: recGrants(1), do: func() { log = append(log, "write") }}
		a := &RecorderAdapter{begin: rateBegin{tx}, facts: newRecFacts(), writer: w, txTimeout: recTxTimeout, rates: tc.rate, escalation: tc.plan}
		r := recRequest(t, 1)
		if !tc.plan.Contains(recCap) {
			r.DispositionDecisionID = ""
		}
		if _, err := a.Record(recCtx(t), r); err != nil || !slices.Equal(log, tc.want) || tx.commits != 1 {
			t.Errorf("%s: %v, did %q, %d commits; want %q and one commit", name, err, log, tx.commits, tc.want)
		}
	}
}
