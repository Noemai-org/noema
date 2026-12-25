package trustport

// TRU-11, ruling A1675 (REQ-TRU-012; INV-12, INV-21; A1490 (e); SYNTHETIC): T11's per-principal rate is hard. The transaction that issues the grants holds a
// transaction-scoped advisory lock keyed by the tenant, the principal and the capability, and counts the principal's grants again before it commits; writes
// recorded at once cannot take the principal past the rate, whatever T11's earlier count read. The lock is the principal's for the capability: another principal or another
// capability does not wait on it. The tests use testpg and run in CI.

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"math/rand"
	"sync"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/internal/testpg"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/ids"
	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/trust/decide"
	"github.com/Noemai-org/noema/services/core/trust/grants"
	"github.com/Noemai-org/noema/services/core/trust/intake"
	"github.com/Noemai-org/noema/services/core/trust/recorder"
)

// rateLimitsStub is a SYNTHETIC TenantRateLimits: recCap declares limit when declared is set; every other capability declares none.
type rateLimitsStub struct {
	limit    int
	declared bool
}

func (s rateLimitsStub) RateOf(_, capabilityID string) (int, bool, error) {
	if capabilityID != recCap || !s.declared {
		return 0, false, nil
	}
	return s.limit, true, nil
}

// noRateLimits declares no limit for any capability: the tests that are not about the rate.
var noRateLimits = rateLimitsStub{}

// ordinaryRateRequest is recRequest with one write step, evaluated over its own sealed snapshot (another input, A186, so another decision and another grant). The world holds no
// handoff plan, so it names no disposition.
func ordinaryRateRequest(t *testing.T, i int) intake.RecordRequest {
	t.Helper()
	r := recRequest(t, 1)
	b := recBuilderAt(t, fmt.Sprintf("evs_01RATE%c", 'A'+i))
	res, ok := decide.Admit(decide.IntentView{Version: 2}).Resolved()
	if !ok {
		t.Fatal("not resolved")
	}
	d, err := res.Allow(decide.Authority{Technical: decide.Pass, Policy: decide.Pass, Business: decide.Pass})
	if err != nil {
		t.Fatal(err)
	}
	if d, err = b.Attach(d); err != nil {
		t.Fatal(err)
	}
	digest, err := b.Digest()
	if err != nil {
		t.Fatal(err)
	}
	r.Decision, r.Evaluated, r.BasisDigest, r.DispositionDecisionID = d, b.Sealed(), digest, ""
	return r
}

func rateWorld(t *testing.T, limit int) *recWorld {
	t.Helper()
	return newRecWorldLimits(t, recorder.NewEscalationSet(), rateLimitsStub{limit: limit, declared: true})
}

// A1675: limit + 3 writes of one person for one rate-limited capability are recorded at once. Exactly limit grants are issued; every other Record is refused with
// ErrRateLimited and writes nothing. A retry of a decision already stored is answered with the stored decision, never refused: the count is of what the transaction issues.
func TestParallelWritesOfOnePersonCannotExceedTheRate(t *testing.T) {
	const limit = 2
	const k = limit + 3
	w := rateWorld(t, limit)
	reqs := make([]intake.RecordRequest, k)
	for i := range reqs {
		reqs[i] = ordinaryRateRequest(t, i)
	}
	got, errs := make([]intake.RecordResult, k), make([]error, k)
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := 0; i < k; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			got[i], errs[i] = w.a.Record(recCtx(t), reqs[i])
		}()
	}
	close(start)
	wg.Wait()
	issued := -1
	for i := 0; i < k; i++ {
		switch {
		case errs[i] == nil:
			if issued < 0 {
				issued = i
			}
		case !errors.Is(errs[i], ErrRateLimited):
			t.Fatalf("record %d: %v; want a grant or ErrRateLimited", i, errs[i])
		}
	}
	if gr := w.count(t, `SELECT count(*) FROM decision_grant`); gr != limit {
		t.Fatalf("%d writes of one person at once issued %d grants for a capability whose rate is %d", k, gr, limit)
	}
	if rec := w.count(t, `SELECT count(*) FROM decision_record`); rec != limit {
		t.Fatalf("%d decisions stored; a refused Record wrote its decision", rec)
	}
	again, err := w.a.Record(recCtx(t), reqs[issued])
	if err != nil || again.DecisionID != got[issued].DecisionID {
		t.Fatalf("a retry of a stored decision at the rate: %+v %v; want the stored decision %s", again, err, got[issued].DecisionID)
	}
}

// A1675: the count runs under the lock of the tenant, the principal and the capability. While another transaction holds it, the Record waits and, past its deadline, writes
// nothing; a holder of another principal's or another capability's lock does not hold it up.
func TestTheRateIsCountedUnderTheLockOfThePrincipalAndTheCapability(t *testing.T) {
	w := rateWorld(t, 5)
	ctx := recCtx(t)
	holder, err := w.trust.Begin(ctx) // one transaction holds every lock of the test, so the pool is never exhausted
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = holder.Rollback(context.Background()) })
	hold := func(name string) {
		if _, err := holder.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, name); err != nil {
			t.Fatal(err)
		}
	}
	r := ordinaryRateRequest(t, 0)
	hold(rateLockName(recTenant, r.PrincipalID, "work.cap.other_capability"))
	hold(rateLockName(recTenant, "usr_SYNTHOTHER", recCap))
	if _, err := w.a.Record(ctx, r); err != nil {
		t.Fatalf("a holder of another capability's or another principal's lock held the Record up: %v", err)
	}
	hold(rateLockName(recTenant, r.PrincipalID, recCap))
	short, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	if _, err := w.a.Record(short, ordinaryRateRequest(t, 1)); err == nil {
		t.Fatal("the rate was counted beside a holder of the principal's lock for the capability")
	}
	if gr := w.count(t, `SELECT count(*) FROM decision_grant`); gr != 1 {
		t.Fatalf("%d grants; the Record that waited on the lock wrote", gr)
	}
}

// A1675: the Recorder is never built without the rates it counts again in the grant-issue transaction (no database is read).
func TestARecorderWithoutRateLimitsIsNotBuilt(t *testing.T) {
	keys, err := grants.NewKeys([]grants.Key{{ID: "k2", Secret: bytes.Repeat([]byte{7}, 32)}})
	if err != nil {
		t.Fatal(err)
	}
	clk := clock.NewManual(recEpoch)
	cfg := RecorderConfig{Begin: &recBegin{}, Facts: newRecFacts(), Keys: keys, Appender: &chain.Appender{}, Clock: clk, IDs: ids.New(clk, rand.New(rand.NewSource(1))),
		Entropy: rand.New(rand.NewSource(2)), GrantLifetime: time.Minute, RecordLifetime: time.Minute, TxTimeout: time.Second}
	if _, err := NewRecorderAdapter(cfg); !errors.Is(err, ErrConfig) {
		t.Fatalf("no RateLimits: %v; want ErrConfig", err)
	}
	var typedNil *rateLimitsStub
	cfg.RateLimits = typedNil
	if _, err := NewRecorderAdapter(cfg); !errors.Is(err, ErrConfig) {
		t.Fatalf("a typed nil RateLimits: %v; want ErrConfig", err)
	}
}

// rateGrant stores, as the administrator, one issued grant of a principal for a capability made ageSeconds ago by the database clock (rates_test.go's row; SYNTHETIC).
func rateGrant(t *testing.T, w *recWorld, n int, principal, capability string, ageSeconds int) {
	t.Helper()
	dec := fmt.Sprintf("dec_hold%d", n)
	if _, err := w.admin.Exec(recCtx(t), fmt.Sprintf(`INSERT INTO decision_record (decision_id, tenant_id, json, outcome, intent_hash, policy_versions_json, sig_key_id, sig_value)
		VALUES ('%s', '%s', jsonb_build_object('decision_id', '%[1]s', 'tenant_id', '%[2]s', 'outcome', 'ALLOW', 'sig', jsonb_build_object('key_id', 'k1', 'value', 'aa')) || `+testpg.BoundFieldsSQL+`, 'ALLOW', 'sha256:%064d', '[]', 'k1', 'aa')`,
		dec, recTenant, n+1)); err != nil {
		t.Fatal(err)
	}
	if _, err := w.admin.Exec(recCtx(t), fmt.Sprintf(`INSERT INTO decision_grant (grant_id, tenant_id, decision_id, nonce, json, policy_id, policy_version, expires_at, sig_key_id, sig_value, created_at)
		VALUES ('grt_hold%d', '%s', '%s', 'n_hold%[1]d', jsonb_build_object('decision_id', '%[3]s', 'tenant_id', '%[2]s', 'principal_id', '%[4]s', 'capability_id', '%[5]s') || `+testpg.GrantBoundSQL+`,
		'pol_1', '1', now() + interval '1 hour', 'k1', 'aa', now() - make_interval(secs => %[6]d))`, n, recTenant, dec, principal, capability, ageSeconds)); err != nil {
		t.Fatal(err)
	}
}

// A1675, the count in the grant-issue transaction (no Record append, so it runs without pgsodium too): only the principal's grants for the capability in the last hour of the
// database clock count, and the transaction is refused only past the limit; at the limit it commits (a limit of 2 issues two grants in the hour and refuses the third).
func TestTheGrantIssueCountRefusesOnlyPastTheRate(t *testing.T) {
	const principal = "usr_88213"
	w := rateWorld(t, 2)
	ctx := recCtx(t)
	rateGrant(t, w, 1, principal, recCap, 60)
	rateGrant(t, w, 2, principal, recCap, 3601)             // older than the hour
	rateGrant(t, w, 3, "usr_SYNTHOTHER", recCap, 60)        // another principal
	rateGrant(t, w, 4, principal, "work.cap.other_cap", 60) // another capability
	tx, err := w.trust.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	held, err := holdRates(ctx, tx, rateLimitsStub{limit: 2, declared: true}, recTenant, principal, []string{recCap, "work.cap.other_cap", recCap})
	if err != nil || len(held) != 1 || held[0].capability != recCap || held[0].limit != 2 {
		t.Fatalf("held %+v, %v; want recCap once, at its declared limit (another capability declares none)", held, err)
	}
	if err := withinRates(ctx, tx, recTenant, principal, held); err != nil {
		t.Fatalf("one grant of a rate of two: %v", err)
	}
	rateGrant(t, w, 5, principal, recCap, 0)
	if err := withinRates(ctx, tx, recTenant, principal, held); err != nil {
		t.Fatalf("two grants of a rate of two (at the limit): %v", err)
	}
	rateGrant(t, w, 6, principal, recCap, 0)
	if err := withinRates(ctx, tx, recTenant, principal, held); !errors.Is(err, ErrRateLimited) {
		t.Fatalf("three grants of a rate of two: %v; want ErrRateLimited", err)
	}
}

// A1675: the lock is taken before the count and waits for its holder; a limit that cannot be read, or a declared limit with no principal, is an error, never "not limited".
func TestTheGrantIssueLockWaitsAndFailsClosed(t *testing.T) {
	const principal = "usr_88213"
	w := rateWorld(t, 2)
	ctx := recCtx(t)
	holder, err := w.trust.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = holder.Rollback(context.Background()) }()
	if _, err := holder.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, rateLockName(recTenant, principal, recCap)); err != nil {
		t.Fatal(err)
	}
	tx, err := w.trust.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	short, cancel := context.WithTimeout(ctx, 500*time.Millisecond)
	defer cancel()
	if _, err := holdRates(short, tx, rateLimitsStub{limit: 2, declared: true}, recTenant, principal, []string{recCap}); err == nil {
		t.Fatal("the rate's lock was taken beside its holder")
	}
	cause := errors.New("SYNTHETIC: the tenant's pack cannot answer")
	if _, err := holdRates(ctx, tx, failingLimits{cause}, recTenant, principal, []string{recCap}); !errors.Is(err, cause) {
		t.Fatalf("a limit that cannot be read: %v; want its error", err)
	}
	if _, err := holdRates(ctx, tx, rateLimitsStub{limit: 2, declared: true}, recTenant, "", []string{recCap}); !errors.Is(err, ErrSession) {
		t.Fatalf("a declared limit with no principal: %v; want ErrSession", err)
	}
}

type failingLimits struct{ err error }

func (f failingLimits) RateOf(string, string) (int, bool, error) { return 0, false, f.err }

// A1675: the lock is the principal's for the capability. A holder of the same principal's lock for another capability, or of another principal's lock for the same
// capability, does not hold the count up (no Record append, so it runs without pgsodium too).
func TestTheGrantIssueLockIsThePrincipalsForTheCapability(t *testing.T) {
	const principal = "usr_88213"
	w := rateWorld(t, 2)
	ctx := recCtx(t)
	holder, err := w.trust.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = holder.Rollback(context.Background()) }()
	for _, name := range []string{rateLockName(recTenant, principal, "work.cap.other_cap"), rateLockName(recTenant, "usr_SYNTHOTHER", recCap)} {
		if _, err := holder.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, name); err != nil {
			t.Fatal(err)
		}
	}
	tx, err := w.trust.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	free, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	if held, err := holdRates(free, tx, rateLimitsStub{limit: 2, declared: true}, recTenant, principal, []string{recCap}); err != nil || len(held) != 1 {
		t.Fatalf("held %+v, %v: another capability's or another principal's lock held the principal's count for the capability up", held, err)
	}
}

// A1968: a person at the limit still gets the handoff. The disposition is recorded first; its handoff step is issued one grant although the hour is used up. Two recordings of that step at
// once still issue one grant: there is one handoff.
func TestA1968AHandoffAtTheLimitIsIssuedOnceEvenWithTwoAtOnce(t *testing.T) {
	w := newRecWorldLimits(t, recorder.NewEscalationSet(recCap), rateLimitsStub{limit: 1, declared: true})
	rateGrant(t, w, 1, "usr_88213", recCap, 60)
	rateGrant(t, w, 2, "usr_88213", recCap, 120)
	disp, err := w.a.Record(recCtx(t), escalateDisposition(t, 1))
	if err != nil {
		t.Fatal(err)
	}
	reqs := []intake.RecordRequest{recRequest(t, 1), recRequest(t, 1)}
	got, errs := make([]intake.RecordResult, 2), make([]error, 2)
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := range reqs {
		reqs[i].DispositionDecisionID = disp.DecisionID
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			got[i], errs[i] = w.a.Record(recCtx(t), reqs[i])
		}()
	}
	close(start)
	wg.Wait()
	issued := w.count(t, `SELECT count(*) FROM decision_grant g JOIN decision_record d ON d.decision_id = g.decision_id WHERE d.disposition_decision_id IS NOT NULL`)
	if issued != 1 {
		t.Fatalf("%d grants of the handoff step; want exactly one: %v %v", issued, errs, got)
	}
	for i := range got {
		if errs[i] == nil && (got[i].DecisionID == "" || len(got[i].GrantIDs) != 1) {
			t.Errorf("recording %d: %+v", i, got[i])
		}
		if errors.Is(errs[i], ErrRateLimited) {
			t.Errorf("recording %d was refused by the hourly rate", i)
		}
	}
	if errs[0] != nil && errs[1] != nil {
		t.Fatalf("no handoff: %v", errs)
	}
}
