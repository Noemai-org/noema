package outcomee2e_test

// One governed write through the real controller (E1 to E11) over a real PostgreSQL to the real ledger, and every way a second one could happen. REQ-EXE-001 to REQ-EXE-008, REQ-AUD-001,
// REQ-VER-004; INV-03, INV-04, INV-17, INV-27, INV-31; US-19; EC-E05, EC-E06, EC-E11. A receipt says "the target acknowledged", never "it worked": that verdict is Outcome's. All data is SYNTHETIC.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Noemai-org/noema/services/core/execution/controller"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/outcome/effectfinding"
	"github.com/Noemai-org/noema/services/core/outcome/verifier"
	"github.com/Noemai-org/noema/services/core/platform/connectorsdk/conformance/wire"
	"github.com/Noemai-org/noema/services/core/platform/slotkey"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

// issued is one new grant for the debit.
func (s *stack) issued(t *testing.T, w write) string {
	t.Helper()
	g, err := s.trust.issue(bg(t), w)
	if err != nil {
		t.Fatal(err)
	}
	return g
}

func execute(t *testing.T, ctl *controller.Controller, grant string) controller.Outcome {
	t.Helper()
	out, err := ctl.Execute(bg(t), tenant, grant)
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	return out
}

// wantCounts checks counts in the database, one query each.
func (s *stack) wantCounts(t *testing.T, want map[string]int) {
	t.Helper()
	for q, n := range want {
		if got := s.count(t, q); got != n {
			t.Errorf("%s = %d, want %d", q, got, n)
		}
	}
}

// applyAs is another writer of the same target: one write by the connector alone, bound to the version the target holds now.
func (s *stack) applyAs(t testing.TB, req contracts.ActionConnectorV1ApplyRequest) contracts.ActionConnectorV1ApplyResponse {
	t.Helper()
	token, err := s.conn.VersionToken(within(t, time.Minute), tenant, string(req.SubjectRef))
	if err != nil {
		t.Fatal(err)
	}
	req.ExpectedVersion = token
	return s.conn.Apply(within(t, time.Minute), req)
}

// applyRequest is a reversal of a record under a key, without the version it is bound to.
func (s *stack) applyRequest(t testing.TB, key, record string, params map[string]any) contracts.ActionConnectorV1ApplyRequest {
	t.Helper()
	ref := "fin.transaction:" + record
	req := contracts.ActionConnectorV1ApplyRequest{SchemaVersion: "1.0", Operation: "apply", Kind: "request", TenantId: tenant, SubjectRef: contracts.CommonV1ResourceRef(ref), Command: s.trust.step.ConnectorCommand,
		IdempotencyKey: contracts.CommonV1IdempotencyKeyId(key), SlotKey: slotOf(t, slotFamily, ref), Params: map[string]contracts.ActionConnectorV1ApplyRequestParamsValue{}}
	for name, v := range params {
		raw, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		req.Params[name] = contracts.ActionConnectorV1ApplyRequestParamsValue(raw)
	}
	return req
}

func slotOf(t testing.TB, family, ref string) string {
	t.Helper()
	slot, err := slotkey.Derive(family, ref)
	if err != nil {
		t.Fatal(err)
	}
	return slot
}

// applied is what one answer of the contract says, whichever of its options it is.
type applied struct {
	Result   string `json:"result"`
	Code     string `json:"code"`
	Effect   effectOf
	Existing effectOf
}

type effectOf struct {
	EffectRef string `json:"effect_ref"`
}

func readApplied(t testing.TB, raw contracts.ActionConnectorV1ApplyResponse) applied {
	t.Helper()
	var a applied
	if err := json.Unmarshal(raw, &a); err != nil {
		t.Fatalf("the answer %s: %v", raw, err)
	}
	return a
}

// otherKey is an idempotency key in the form of PERD 27.2 that belongs to no grant of these tests: another writer's.
func otherKey(n int) string { return fmt.Sprintf("idk_v1_%064x", n) }

// raceDispatcher lets another writer act after revalidation (E7) and before the dispatch (E8): the window E7 cannot close.
type raceDispatcher struct {
	inner controller.Dispatcher
	rival func()
}

func (r raceDispatcher) Dispatch(ctx context.Context, req controller.DispatchRequest) controller.TransportResult {
	r.rival()
	return r.inner.Dispatch(ctx, req)
}

// The whole of one write: the idempotency key of PERD 27.2, one effect at the target under it, one signed receipt, one Record chain that verifies, and one message for Outcome. Nothing says succeeded.
func TestOneGrantWritesOnceThroughTheControllerAndEveryStepIsOnTheRecord(t *testing.T) {
	s := newStack(t)
	grant := s.issued(t, write{})
	out := execute(t, s.ctl, grant)
	if out.Void != "" || out.Receipt == nil || out.Receipt.State != controller.StateAcknowledged || out.Receipt.TransportResult != "ACK_2XX" || out.Receipt.IdempotencyKey != theKey() ||
		out.Receipt.ExternalAck == nil || out.Receipt.Attempt != 1 {
		t.Fatalf("execute: %+v (receipt %+v), want ACKNOWLEDGED under %s at the first attempt", out, out.Receipt, theKey())
	}
	held := s.tg.effects(t)
	if len(held) != 1 || held[0].IdempotencyKey != theKey() || held[0].Subject != txRecord || held[0].Command != capReverse {
		t.Fatalf("the target holds %+v, want one reversal of the debit under the key", held)
	}
	answer, err := s.conn.FindEffect(bg(t), effectfinding.Query{TenantID: tenant, SubjectRef: txRef, IdempotencyKey: theKey()})
	if err != nil || answer.Effect == nil || answer.Effect.EffectRef != *out.Receipt.ExternalAck { // the acknowledgement names the effect the target holds
		t.Fatalf("find_effect by key: %+v, %v; want the acknowledged effect %s", answer, err, *out.Receipt.ExternalAck)
	}
	wantEvents(t, "of one write", s.eventCounts(t), map[string]int{"REVALIDATION_PASSED": 1, "GRANT_SPENT": 1, "EFFECT_SLOT_DISPATCHED": 1, "DISPATCH_ATTEMPTED": 1, "RECEIPT": 1, "GRANT_VOIDED": 0, "VERDICT": 0})
	s.wantCounts(t, map[string]int{
		`SELECT count(*) FROM grant_spend`:                                              1,
		`SELECT count(*) FROM decision_grant WHERE status = 'SPENT'`:                    1,
		`SELECT count(*) FROM execution_receipt WHERE execution_state = 'ACKNOWLEDGED'`: 1,
		`SELECT count(*) FROM idempotency_record WHERE status = 'RECEIPTED'`:            1,
		`SELECT count(*) FROM outbox_event WHERE topic = 'outcome.verify'`:              1,
		`SELECT count(*) FROM recovery_request`:                                         0,
	})
	s.chainClean(t)
}

// EC-E05, REQ-EXE-001: the same grant executed again writes nothing, the grant stays SPENT (a spent grant is never marked void) and no RecoveryRequest is raised.
func TestASpentGrantExecutedAgainMakesNoSecondWrite(t *testing.T) {
	s := newStack(t)
	grant := s.issued(t, write{})
	first := execute(t, s.ctl, grant)
	again := execute(t, s.ctl, grant)
	if again.Receipt != nil && again.Receipt.ReceiptID != first.Receipt.ReceiptID {
		t.Fatalf("the spent grant produced another receipt: %+v", again)
	}
	if r, c := s.tg.writes(t); r != 1 || c != 1 {
		t.Fatalf("the target received %d writes and committed %d, want 1 and 1", r, c)
	}
	s.wantCounts(t, map[string]int{`SELECT count(*) FROM grant_spend`: 1, `SELECT count(*) FROM decision_grant WHERE status = 'SPENT'`: 1, `SELECT count(*) FROM recovery_request`: 0,
		`SELECT count(*) FROM execution_receipt`: 1})
}

// REQ-EXE-003, US-19: a second grant decided before the first write is stopped at revalidation: the record moved, so what was decided no longer holds. Nothing is sent and Trust is asked again.
func TestASecondGrantDecidedBeforeTheFirstWriteIsVoidedAtRevalidation(t *testing.T) {
	s := newStack(t)
	first, second := s.issued(t, write{}), s.issued(t, write{})
	execute(t, s.ctl, first)
	out := execute(t, s.ctl, second)
	if out.Void != controller.VoidStateChanged || out.Receipt != nil {
		t.Fatalf("the second grant: %+v; want it void (STATE_CHANGED) and no receipt", out)
	}
	if r, c := s.tg.writes(t); r != 1 || c != 1 {
		t.Fatalf("the target received %d writes and committed %d, want 1 and 1", r, c)
	}
	if s.count(t, `SELECT count(*) FROM record_event WHERE event_type = 'REVALIDATION_FAILED' AND object_ref = $1`, second) != 1 ||
		s.count(t, `SELECT count(*) FROM recovery_request WHERE reason = 'STATE_CHANGED' AND grant_id = $1`, second) != 1 {
		t.Fatal("no REVALIDATION_FAILED event, or no RecoveryRequest, for the voided grant")
	}
	// A grant decided after the write sees the corrected record, and the effect slot of the first write stops it before the spend.
	third := execute(t, s.ctl, s.issued(t, write{}))
	if third.Receipt != nil || (third.SlotHeld == "" && third.Void == "") {
		t.Fatalf("a grant decided after the write: %+v; want no write", third)
	}
	if r, _ := s.tg.writes(t); r != 1 {
		t.Fatalf("the target received %d writes, want still 1", r)
	}
}

// US-19, EC-E11, REQ-EXE-004, INV-27: another writer changes the record between the revalidation and the write. The write carries the version the grant was bound to, so the real ledger refuses it:
// the receipt is REJECTED_STALE_VERSION, the grant is void with a RecoveryRequest in the same step, the target holds the rival's effect alone, and the grant is never used again.
func TestAWriteRacedByAnotherWriterAfterRevalidationIsRefusedAndTheGrantIsVoided(t *testing.T) {
	s := newStack(t)
	grant := s.issued(t, write{})
	hold := s.applyRequest(t, otherKey(1), txRecord, map[string]any{"original_ref": txRecord, "reason_code": reasonCode})
	hold.Command, hold.SlotKey = "place_dispute_hold", slotOf(t, "fin.slot.transaction_hold", txRef)
	var rival applied
	ctl := *s.ctl
	ctl.Out = raceDispatcher{inner: s.ctl.Out, rival: func() { rival = readApplied(t, s.applyAs(t, hold)) }}
	out := execute(t, &ctl, grant)
	if rival.Result != "APPLIED" {
		t.Fatalf("the rival's write must have won the race: %+v", rival)
	}
	if out.Receipt == nil || out.Receipt.State != controller.StateRejectedStaleVersion || out.Receipt.TransportResult != "VERSION_CONFLICT_409_412" || out.Receipt.ExternalAck != nil {
		t.Fatalf("the raced write: %+v (receipt %+v), want REJECTED_STALE_VERSION and no acknowledgement", out, out.Receipt)
	}
	if held := s.tg.effects(t); len(held) != 1 || held[0].IdempotencyKey != otherKey(1) {
		t.Fatalf("the target holds %+v, want the rival's effect alone", held)
	}
	events := s.eventTypes(t)
	if tail := after(events, "RECEIPT"); len(tail) != 1 || tail[0] != "GRANT_VOIDED" {
		t.Fatalf("the Record ends with %v, want RECEIPT then GRANT_VOIDED", events)
	}
	for q, want := range map[string]int{
		`SELECT count(*) FROM recovery_request WHERE grant_id = $1 AND reason = 'REJECTED_STALE_VERSION' AND status = 'OPEN'`:                                              1,
		`SELECT count(*) FROM execution_receipt WHERE grant_id = $1 AND json->>'transport_result' = 'VERSION_CONFLICT_409_412'`:                                            1,
		`SELECT count(*) FROM decision_grant WHERE grant_id = $1 AND status = 'VOID'`:                                                                                      1,
		`SELECT count(*) FROM record_event WHERE object_ref = $1 AND event_type = 'GRANT_VOIDED' AND payload->>'from_status' = 'SPENT' AND payload->>'to_status' = 'VOID'`: 1,
	} {
		if got := s.count(t, q, grant); got != want {
			t.Errorf("%s = %d, want %d", q, got, want)
		}
	}
	before, _ := s.tg.writes(t)
	if again, err := s.ctl.Execute(bg(t), tenant, grant); err != nil || (again.Receipt != nil && again.Receipt.ReceiptID != out.Receipt.ReceiptID) {
		t.Fatalf("second execution: %+v, %v; want no write and no new receipt", again, err)
	}
	if r, _ := s.tg.writes(t); r != before {
		t.Fatalf("the voided grant reached the target: %d writes, want %d", r, before)
	}
	s.chainClean(t)
}

// The same window, and the rival makes the same correction. The target takes one correction of a record, so the grant's write is refused, not a second effect: the receipt is REJECTED_BY_TARGET with the
// refusal kept raw, and it claims no acknowledgement (REQ-EXE-003, REQ-EXE-007, noema#588).
func TestACorrectionRacedByTheSameCorrectionIsRefusedByTheTarget(t *testing.T) {
	s := newStack(t)
	grant := s.issued(t, write{})
	params, _, err := writeParams(txRecord, reasonCode)
	if err != nil {
		t.Fatal(err)
	}
	ctl := *s.ctl
	ctl.Out = raceDispatcher{inner: s.ctl.Out, rival: func() {
		if a := readApplied(t, s.applyAs(t, s.applyRequest(t, otherKey(1), txRecord, params))); a.Result != "APPLIED" {
			t.Errorf("the rival's correction must have won the race: %+v", a)
		}
	}}
	out := execute(t, &ctl, grant)
	if out.Receipt == nil || out.Receipt.State != controller.StateRejectedByTarget || out.Receipt.TransportResult != "REJECTED_4XX" || out.Receipt.RawCode != "REMEDY_SLOT_TAKEN" || out.Receipt.ExternalAck != nil {
		t.Fatalf("the raced correction: %+v (receipt %+v), want REJECTED_BY_TARGET, REMEDY_SLOT_TAKEN and no acknowledgement", out, out.Receipt)
	}
	if held := s.tg.effects(t); len(held) != 1 || held[0].IdempotencyKey != otherKey(1) {
		t.Fatalf("the target holds %+v, want the rival's correction alone", held)
	}
	res, err := s.verify(t, out.Receipt.ReceiptID)
	if err != nil || res.Verdict == verifier.Achieved {
		t.Fatalf("the refused write's verdict: %+v, %v; another writer's correction is never ours", res, err)
	}
	s.chainClean(t)
}

// EC-E06, REQ-EXE-003, INV-03: the target already holds the grant's own idempotency key for another write. It refuses this one; the receipt says so, a SECURITY_EVENT is on the Record, the
// target holds the other effect alone, and nothing claims the grant's own write was made.
func TestAKeyTheTargetHoldsForAnotherPayloadIsRefusedAndRaisesASecurityEvent(t *testing.T) {
	s := newStack(t)
	s.tg.load(t, "TX2")
	params, _, err := writeParams("TX2", reasonCode)
	if err != nil {
		t.Fatal(err)
	}
	other := readApplied(t, s.applyAs(t, s.applyRequest(t, theKey(), "TX2", params)))
	if other.Result != "APPLIED" {
		t.Fatalf("the other write: %+v", other)
	}
	out := execute(t, s.ctl, s.issued(t, write{}))
	if out.Receipt == nil || out.Receipt.State != controller.StateRejectedByTarget || out.Receipt.RawCode != "IDEMPOTENCY_CONFLICT" || out.Receipt.ExternalAck != nil {
		t.Fatalf("the colliding write: %+v (receipt %+v), want REJECTED_BY_TARGET, IDEMPOTENCY_CONFLICT", out, out.Receipt)
	}
	if n := s.count(t, `SELECT count(*) FROM record_event WHERE event_type = 'SECURITY_EVENT'`); n != 1 {
		t.Fatalf("%d SECURITY_EVENT on the Record, want 1 (EC-E06)", n)
	}
	if _, c := s.tg.writes(t); c != 1 {
		t.Fatalf("the target holds %d effects, want the other write's alone", c)
	}
	s.chainClean(t)
}

// INV-03, A886: a grant for one record whose parameters name another is stopped, and neither record is written.
func TestAGrantWhoseParametersNameAnotherRecordWritesNothing(t *testing.T) {
	s := newStack(t)
	s.tg.load(t, "TX2")
	grant := s.issued(t, write{record: txRecord, subject: "fin.transaction:TX2"})
	out, err := s.ctl.Execute(bg(t), tenant, grant)
	if err != nil || (out.Receipt != nil && out.Receipt.ExternalAck != nil) || (out.Receipt == nil && out.Void == "") {
		t.Fatalf("a grant whose parameters name another record: %+v (receipt %+v), %v; want no acknowledged write", out, out.Receipt, err)
	}
	if r, c := s.tg.writes(t); r != 0 || c != 0 {
		t.Fatalf("the target received %d writes and committed %d, want none", r, c)
	}
}

// REQ-EXE-008: with the tenant's kill switch on, no grant is spent and the target receives nothing.
func TestTheKillSwitchStopsTheWriteBeforeTheSpend(t *testing.T) {
	s := newStack(t)
	if _, err := s.admin.Exec(bg(t), `UPDATE tenant SET kill_switch = true WHERE tenant_id = $1`, tenant); err != nil {
		t.Fatal(err)
	}
	out := execute(t, s.ctl, s.issued(t, write{}))
	if out.Void != controller.VoidWritesDisabled || out.Receipt != nil {
		t.Fatalf("Execute with the kill switch on: %+v; want WRITES_DISABLED", out)
	}
	if r, c := s.tg.writes(t); r != 0 || c != 0 {
		t.Fatalf("the target received %d writes and committed %d, want none", r, c)
	}
	s.wantCounts(t, map[string]int{`SELECT count(*) FROM grant_spend`: 0})
}

// spendDidNotCommit says whether the ledger refused a spend in the way its documentation calls "nothing was spent, the caller may try again": by the database's own code (a serialisation failure, a
// deadlock or a unique violation), never by the wording of the error. The refusal happens before anything is dispatched, so presenting the grant again never makes a second write.
func spendDidNotCommit(err error) bool {
	var pg *pgconn.PgError
	return errors.As(err, &pg) && (pg.Code == "40001" || pg.Code == "40P01" || pg.Code == "23505")
}

// executeAll executes every grant at once, presenting again a spend the database refused to serialise.
func executeAll(t *testing.T, s *stack, ctl *controller.Controller, grants []string) []controller.Outcome {
	t.Helper()
	outs, errs := make([]controller.Outcome, len(grants)), make([]error, len(grants))
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := range grants {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			for try := 0; try < 40; try++ {
				if outs[i], errs[i] = ctl.Execute(bg(t), tenant, grants[i]); !spendDidNotCommit(errs[i]) {
					return
				}
			}
		}()
	}
	close(start)
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("grant %d: %v", i, err)
		}
	}
	return outs
}

// The concurrent regression of noema#491 (A185): eight grants for the same effect, executed at once, give exactly one effect and exactly one acknowledgement. With a revalidation that sees nothing the
// window between E7 and E8 is certain instead of waited for, and the answer is the same.
func TestEightConcurrentGrantsForOneEffectWriteItOnce(t *testing.T) {
	for _, tc := range []struct {
		name  string
		blind bool
	}{{"with the revalidation", false}, {"with a revalidation that sees nothing", true}} {
		t.Run(tc.name, func(t *testing.T) {
			s := newStack(t)
			ctl := *s.ctl
			if tc.blind {
				ctl.Reval = blindRevalidator{ctl.Reval}
			}
			var grants []string
			for range 8 {
				grants = append(grants, s.issued(t, write{}))
			}
			acked := 0
			for _, out := range executeAll(t, s, &ctl, grants) {
				switch {
				case out.Receipt != nil && out.Receipt.State == controller.StateAcknowledged:
					acked++
				case out.Receipt != nil:
					t.Errorf("a second grant was dispatched: %+v", out.Receipt)
				case out.Void == "" && out.SlotHeld == "" && !out.BudgetSpent:
					t.Errorf("a second grant was neither voided nor held: %+v", out)
				}
			}
			if r, c := s.tg.writes(t); r != 1 || c != 1 || acked != 1 {
				t.Fatalf("the target received %d writes and committed %d, %d acknowledged; want exactly 1 of each", r, c, acked)
			}
			s.chainClean(t)
		})
	}
}

// blindRevalidator passes every grant: it stands for E7 having read the record just before a rival wrote it. It gives the version the real revalidation read, as the grant's own.
type blindRevalidator struct{ inner controller.Revalidator }

func (b blindRevalidator) Revalidate(ctx context.Context, g controller.Grant, step controller.PlanStep) (controller.Revalidation, error) {
	r, err := b.inner.Revalidate(ctx, g, step)
	r.Passed, r.ChangedFacts = true, nil
	return r, err
}

// REQ-EXE-003, REQ-EXE-004, INV-03: the target's own guard, without the core's. Eight writers send the same reversal under eight keys, each bound to the version it read: one is applied, every other
// is refused and names no effect of its own. The winner's key repeated is its replay; the same key with another payload is a conflict.
func TestTheLedgerAppliesOneOfEightConcurrentWritesOfOneEffect(t *testing.T) {
	s := newStack(t)
	params, _, err := writeParams(txRecord, reasonCode)
	if err != nil {
		t.Fatal(err)
	}
	token, err := s.conn.VersionToken(bg(t), tenant, txRef)
	if err != nil {
		t.Fatal(err)
	}
	const writers = 8
	answers := make([]contracts.ActionConnectorV1ApplyResponse, writers)
	var wg sync.WaitGroup
	for i := range writers {
		req := s.applyRequest(t, otherKey(i), txRecord, params)
		req.ExpectedVersion = token
		wg.Add(1)
		go func() { defer wg.Done(); answers[i] = s.conn.Apply(within(t, time.Minute), req) }()
	}
	wg.Wait()
	winner, ref := -1, ""
	for i, raw := range answers {
		switch a := readApplied(t, raw); a.Result {
		case "APPLIED":
			if winner >= 0 {
				t.Fatalf("writers %d and %d were both applied", winner, i)
			}
			winner, ref = i, a.Effect.EffectRef
		case "REFUSED":
			if a.Code != "REMEDY_SLOT_TAKEN" {
				t.Errorf("writer %d: %s", i, raw)
			}
		default:
			t.Errorf("writer %d: %s", i, raw)
		}
	}
	if held := s.tg.effects(t); winner < 0 || ref == "" || len(held) != 1 || held[0].IdempotencyKey != otherKey(winner) {
		t.Fatalf("the target holds %+v, winner %d; want one effect, the winner's", held, winner)
	}
	key := otherKey(winner)
	if a := readApplied(t, s.applyAs(t, s.applyRequest(t, key, txRecord, params))); a.Result != "DUPLICATE" || a.Existing.EffectRef != ref {
		t.Fatalf("the winner's key repeated: %+v, want its first effect %s", a, ref)
	}
	s.tg.load(t, "TX2")
	other, _, err := writeParams("TX2", reasonCode)
	if err != nil {
		t.Fatal(err)
	}
	if a := readApplied(t, s.applyAs(t, s.applyRequest(t, key, "TX2", other))); a.Result != "REFUSED" || a.Code != "IDEMPOTENCY_CONFLICT" {
		t.Fatalf("the winner's key for another record: %+v, want IDEMPOTENCY_CONFLICT", a)
	}
}

// INV-12, REQ-SEC-004: a write or a read as another tenant is refused before anything is sent.
func TestTheConnectorSendsNothingForAnotherTenant(t *testing.T) {
	s := newStack(t)
	params, _, err := writeParams(txRecord, reasonCode)
	if err != nil {
		t.Fatal(err)
	}
	req := s.applyRequest(t, otherKey(1), txRecord, params)
	req.TenantId, req.ExpectedVersion = "ten_bb", "v1"
	before := len(s.tg.wire.Entries())
	if a := readApplied(t, s.conn.Apply(bg(t), req)); a.Result != "REFUSED" || a.Code != "TENANT_MISMATCH" {
		t.Fatalf("a write as another tenant: %+v", a)
	}
	if _, err := s.conn.VersionToken(bg(t), "ten_bb", txRef); err == nil {
		t.Fatal("another tenant read this tenant's record")
	}
	if got := len(s.tg.wire.Entries()); got != before {
		t.Fatalf("%d requests reached the wire for another tenant, want none", got-before)
	}
}

// REQ-RCV-002, REQ-VER-001, AGENT-08: the write commits and its answer is lost. The spent grant writes nothing more, a new grant writes nothing more (its revalidation reads the corrected record, or the
// slot is held), and even with the revalidation blind the target is not asked twice. Outcome then finds the one effect by its key.
func TestAWriteTheTargetCommittedButWhoseReplyWasLostIsNeverMadeAgain(t *testing.T) {
	s := newStack(t)
	early := s.issued(t, write{}) // decided before the loss, so its revalidation sees the change
	lost := s.issued(t, write{})
	s.tg.fault(t, onNextWrite(wire.TimeoutAfterCommit))
	first := execute(t, s.ctl, lost)
	if first.Receipt == nil || first.Receipt.State != controller.StateOutcomeUnknown || first.Receipt.ExternalAck != nil {
		t.Fatalf("the receipt of a write whose reply was lost: %+v, want OUTCOME_UNKNOWN and no acknowledgement (INV-07)", first.Receipt)
	}
	s.tg.wire.Wait()
	once := func(when string) {
		t.Helper()
		if r, c := s.tg.writes(t); r != 1 || c != 1 {
			t.Fatalf("%s the target received %d writes and committed %d, want 1 and 1", when, r, c)
		}
	}
	once("after the lost reply")
	if again := execute(t, s.ctl, lost); again.Receipt != nil && again.Receipt.ReceiptID != first.Receipt.ReceiptID {
		t.Fatalf("the spent grant produced another receipt: %+v", again)
	}
	once("after the spent grant was presented again")
	if out := execute(t, s.ctl, early); out.Void != controller.VoidStateChanged || out.Receipt != nil {
		t.Fatalf("a grant decided before the loss: %+v, want it void (STATE_CHANGED)", out)
	}
	once("after the earlier grant")
	blind := *s.ctl
	blind.Reval = blindRevalidator{s.ctl.Reval}
	if out := execute(t, &blind, s.issued(t, write{})); out.Receipt != nil || out.SlotHeld == "" {
		t.Fatalf("a new grant with the revalidation blind: %+v, want the slot held", out)
	}
	once("after a new grant with the revalidation blind")
	res, err := s.verify(t, first.Receipt.ReceiptID)
	if err != nil || res.Verdict != verifier.Achieved {
		t.Fatalf("verification by key: %+v, %v; want ACHIEVED", res, err)
	}
	if _, err := chain.Verify(bg(t), s.admin, tenant); err != nil {
		t.Fatal(err)
	}
}
