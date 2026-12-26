package slotsettle_test

// EXE-14 slice 4 (A1113, A985, A944; REQ-EXE-009, REQ-VER-006; INV-37, INV-38, INV-11, INV-07, AGENT-07, AGENT-21). Execution settles its own slot when it receives Outcome's verdict, and only then: a
// FOUND finding of the slot under an ACHIEVED verdict takes a DISPATCHED slot to APPLIED, a verdict that says the outcome is UNKNOWN takes it to UNKNOWN, and each move is written with its Record event in
// one transaction. Silence, a receipt, a NOT_YET_KNOWN answer or an absence move nothing. All data is SYNTHETIC.

import (
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"sort"
	"sync"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/execution/slotsettle"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

const (
	answerFound  = contracts.RecordEventV4EffectFindingPayloadFindingAnswerFOUND
	answerAbsent = contracts.RecordEventV4EffectFindingPayloadFindingAnswerABSENTAUTHORITATIVE
	answerNYK    = contracts.RecordEventV4EffectFindingPayloadFindingAnswerNOTYETKNOWN
)

func chainVerifies(t *testing.T, tn *tenantWorld) {
	t.Helper()
	if _, err := chain.Verify(ctx(t), tn.w.admin, tn.id); err != nil {
		t.Fatalf("chain.Verify: %v", err)
	}
}

// versionIsTheTables: an event carries the minor version that defines its payload, from the one contract table (A1136, D8; REQ-AUD-001; AGENT-15). Both the stored column and the version inside the signed body
// (the bytes that are hashed) are checked against contracts.EventMinor, never against a literal of this package.
func versionIsTheTables(t *testing.T, row chain.Row) {
	t.Helper()
	want, ok := contracts.EventMinor(row.EventType)
	if !ok || want == "" {
		t.Fatalf("event type %s is not in the contract table", row.EventType)
	}
	var body struct {
		SchemaVersion string `json:"schema_version"`
	}
	if err := json.Unmarshal([]byte(row.Body), &body); err != nil {
		t.Fatalf("the signed body of %s does not decode: %v", row.EventType, err)
	}
	if row.SchemaVersion != want || body.SchemaVersion != want {
		t.Fatalf("%s carries schema_version column %q, signed body %q; the table says %q (A1136)", row.EventType, row.SchemaVersion, body.SchemaVersion, want)
	}
}

func keysOf(raw *string, t *testing.T) []string {
	t.Helper()
	var m map[string]json.RawMessage
	if raw == nil || json.Unmarshal([]byte(*raw), &m) != nil {
		t.Fatalf("the payload is not an object: %v", raw)
	}
	var ks []string
	for k := range m {
		ks = append(ks, k)
	}
	sort.Strings(ks)
	return ks
}

// A FOUND finding of the slot under an ACHIEVED verdict takes a DISPATCHED slot to APPLIED, and EFFECT_SLOT_APPLIED is written by core-execution with the contract's payload (REQ-EXE-009, INV-37,
// A985, A1113).
func TestAFoundFindingUnderAnAchievedVerdictAppliesTheSlotAndWritesItsEvent(t *testing.T) {
	w := newWorld(t)
	a := w.tenant(t, "ten_ssa1")
	s := a.newSlot(t)
	a.receipt(t, s)
	finding := a.finding(t, s, s.Corr, answerFound)
	a.verdict(t, s.Corr, s.Receipt, contracts.EnumsV3VerdictACHIEVED)

	res, err := a.settler().Settle(ctx(t), s.Corr)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Moves) != 1 || res.Moves[0].To != slotsettle.ToApplied || res.Moves[0].SlotKey != s.Key || res.Moves[0].GrantID != s.Grant || res.Moves[0].FindingID != finding || res.Moves[0].EventID == "" {
		t.Fatalf("result %+v, want the one move to APPLIED on the finding %s", res, finding)
	}
	if st := a.state(t, s); st != "APPLIED" {
		t.Fatalf("the slot is %s, want APPLIED", st)
	}
	row := a.eventRow(t, slotsettle.EventApplied, s.Corr)
	if row.EventID != res.Moves[0].EventID || row.WrittenBy != "core-execution" || row.Actor != "core-execution" || row.ObjectRef != s.Grant {
		t.Fatalf("event %+v, want core-execution, object_ref the grant", row)
	}
	versionIsTheTables(t, row)
	var p contracts.RecordEventV4EffectSlotAppliedPayload
	if err := json.Unmarshal([]byte(*row.Payload), &p); err != nil {
		t.Fatalf("the payload does not decode as the generated type: %v", err)
	}
	want := contracts.RecordEventV4EffectSlotAppliedPayload{SlotKey: contracts.CommonV2SlotKey(s.Key), SlotEpoch: 1, GrantId: contracts.CommonV1GrantId(s.Grant), CapabilityId: capability, FindingId: contracts.CommonV1Id(finding)}
	if !reflect.DeepEqual(p, want) {
		t.Fatalf("payload %+v, want %+v", p, want)
	}
	if got, wantKeys := keysOf(row.Payload, t), []string{"capability_id", "finding_id", "grant_id", "slot_epoch", "slot_key"}; !reflect.DeepEqual(got, wantKeys) {
		t.Fatalf("payload members %v, want exactly %v (the closed object of the contract)", got, wantKeys)
	}
	// the slot move and the event are one transaction: the same transaction id wrote the slot's row version and the event's row
	var same bool
	if err := w.admin.QueryRow(ctx(t), `SELECT (SELECT xmin::text FROM effect_slot WHERE tenant_id = $1 AND slot_key = $2) = (SELECT xmin::text FROM record_event WHERE tenant_id = $1 AND event_id = $3)`, a.id, s.Key, row.EventID).Scan(&same); err != nil || !same {
		t.Fatalf("the slot move and its event are not one transaction (same xmin %v, %v)", same, err)
	}
	chainVerifies(t, a)
}

// A verdict that says the outcome is UNKNOWN takes a DISPATCHED slot to UNKNOWN through the holder's own advance, with EFFECT_SLOT_UNKNOWN and no finding named (INV-07, INV-37, A944).
func TestAnUnknownVerdictMovesTheSlotToUnknownAndWritesItsEvent(t *testing.T) {
	w := newWorld(t)
	a := w.tenant(t, "ten_ssa1")
	s := a.newSlot(t)
	a.receipt(t, s)
	a.verdict(t, s.Corr, s.Receipt, contracts.EnumsV3VerdictUNKNOWN)

	res, err := a.settler().Settle(ctx(t), s.Corr)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Moves) != 1 || res.Moves[0].To != slotsettle.ToUnknown || res.Moves[0].FindingID != "" {
		t.Fatalf("result %+v, want the one move to UNKNOWN", res)
	}
	if st := a.state(t, s); st != "UNKNOWN" {
		t.Fatalf("the slot is %s, want UNKNOWN", st)
	}
	row := a.eventRow(t, slotsettle.EventUnknown, s.Corr)
	if row.WrittenBy != "core-execution" || row.ObjectRef != s.Grant {
		t.Fatalf("event %+v, want core-execution, object_ref the grant", row)
	}
	versionIsTheTables(t, row)
	var p contracts.RecordEventV4EffectSlotUnknownPayload
	if err := json.Unmarshal([]byte(*row.Payload), &p); err != nil {
		t.Fatalf("the payload does not decode as the generated type: %v", err)
	}
	want := contracts.RecordEventV4EffectSlotUnknownPayload{SlotKey: contracts.CommonV2SlotKey(s.Key), SlotEpoch: 1, GrantId: contracts.CommonV1GrantId(s.Grant), CapabilityId: capability}
	if !reflect.DeepEqual(p, want) {
		t.Fatalf("payload %+v, want %+v", p, want)
	}
	if got, wantKeys := keysOf(row.Payload, t), []string{"capability_id", "grant_id", "slot_epoch", "slot_key"}; !reflect.DeepEqual(got, wantKeys) {
		t.Fatalf("payload members %v, want exactly %v", got, wantKeys)
	}
	chainVerifies(t, a)
}

// The slot move and the event are one transaction, in both directions (PERD 32.4, EC-E16). A failed append leaves the slot where it was; a failed slot move, after the append, leaves no event; a retry
// afterwards settles once.
func TestAFailedAppendLeavesTheSlotAndAFailedMoveLeavesNoEvent(t *testing.T) {
	w := newWorld(t)
	a := w.tenant(t, "ten_ssa1")
	s := a.newSlot(t)
	a.receipt(t, s)
	a.finding(t, s, s.Corr, answerFound)
	a.verdict(t, s.Corr, s.Receipt, contracts.EnumsV3VerdictACHIEVED)

	// the Record cannot be appended to: no signing key for core-execution
	noKey := a.settler()
	noKey.Rec = w.appender(map[string]chain.Signer{})
	if _, err := noKey.Settle(ctx(t), s.Corr); err == nil {
		t.Fatal("Settle returned no error when the event could not be appended")
	}
	if st := a.state(t, s); st != "DISPATCHED" || a.slotEvents(t, s.Corr) != 0 {
		t.Fatalf("after a failed append the slot is %s with %d events, want DISPATCHED and none", st, a.slotEvents(t, s.Corr))
	}

	// the slot cannot be moved after the event is appended: a trigger of the test database refuses every update of the table
	if _, err := w.admin.Exec(ctx(t), `CREATE FUNCTION a_ss_fault() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'synthetic fault' USING ERRCODE = 'integrity_constraint_violation'; END $$`); err != nil {
		t.Fatal(err)
	}
	if _, err := w.admin.Exec(ctx(t), `CREATE TRIGGER a_ss_fault BEFORE UPDATE ON effect_slot FOR EACH ROW EXECUTE FUNCTION a_ss_fault()`); err != nil {
		t.Fatal(err)
	}
	if _, err := a.settler().Settle(ctx(t), s.Corr); err == nil {
		t.Fatal("Settle returned no error when the slot could not be moved")
	}
	if st := a.state(t, s); st != "DISPATCHED" || a.slotEvents(t, s.Corr) != 0 {
		t.Fatalf("after a failed move the slot is %s with %d events, want DISPATCHED and no event kept", st, a.slotEvents(t, s.Corr))
	}
	if _, err := w.admin.Exec(ctx(t), `DROP TRIGGER a_ss_fault ON effect_slot`); err != nil {
		t.Fatal(err)
	}
	if res, err := a.settler().Settle(ctx(t), s.Corr); err != nil || len(res.Moves) != 1 {
		t.Fatalf("the retry: %+v, %v; want the one move", res, err)
	}
	if st := a.state(t, s); st != "APPLIED" || a.events(t, slotsettle.EventApplied, s.Corr) != 1 {
		t.Fatalf("after the retry the slot is %s with %d events, want APPLIED and one", st, a.events(t, slotsettle.EventApplied, s.Corr))
	}
	chainVerifies(t, a)
}

// Silence is never an outcome (AGENT-07, AGENT-21, INV-04, INV-37): with no verdict, with a receipt only, with a NOT_YET_KNOWN answer, with a verdict that is neither of the two, or with a FOUND finding
// and no verdict, the slot stays DISPATCHED and nothing is written.
func TestSilenceAndAnythingShortOfAVerdictMoveNothing(t *testing.T) {
	w := newWorld(t)
	a := w.tenant(t, "ten_ssa1")
	cases := []struct {
		name  string
		setup func(s slot)
		why   slotsettle.Reason
	}{
		{"nothing on the Record at all", func(slot) {}, ""},
		{"a receipt alone (a transport success is not an outcome)", func(s slot) { a.receipt(t, s) }, slotsettle.ReasonNoVerdict},
		{"a NOT_YET_KNOWN answer and no verdict", func(s slot) { a.receipt(t, s); a.finding(t, s, s.Corr, answerNYK) }, slotsettle.ReasonNoVerdict},
		{"a NOT_YET_KNOWN answer under a PENDING_EXTERNAL verdict", func(s slot) {
			a.receipt(t, s)
			a.finding(t, s, s.Corr, answerNYK)
			a.verdict(t, s.Corr, s.Receipt, contracts.EnumsV3VerdictPENDINGEXTERNAL)
		}, slotsettle.ReasonVerdictNotSettling},
		{"a FOUND finding and no verdict", func(s slot) { a.receipt(t, s); a.finding(t, s, s.Corr, answerFound) }, slotsettle.ReasonNoVerdict},
		{"an ACHIEVED verdict and no finding of the slot", func(s slot) { a.receipt(t, s); a.verdict(t, s.Corr, s.Receipt, contracts.EnumsV3VerdictACHIEVED) }, slotsettle.ReasonNoFoundFinding},
		{"an ACHIEVED verdict and a NOT_YET_KNOWN answer only", func(s slot) {
			a.receipt(t, s)
			a.finding(t, s, s.Corr, answerNYK)
			a.verdict(t, s.Corr, s.Receipt, contracts.EnumsV3VerdictACHIEVED)
		}, slotsettle.ReasonNoFoundFinding},
		{"a FOUND finding under a NOT_ACHIEVED verdict", func(s slot) {
			a.receipt(t, s)
			a.finding(t, s, s.Corr, answerFound)
			a.verdict(t, s.Corr, s.Receipt, contracts.EnumsV3VerdictNOTACHIEVED)
		}, slotsettle.ReasonVerdictNotSettling},
		{"a verdict, and no receipt tying it to the slot's grant", func(s slot) {
			a.finding(t, s, s.Corr, answerFound)
			a.verdict(t, s.Corr, s.Receipt, contracts.EnumsV3VerdictACHIEVED)
		}, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := a.newSlot(t)
			c.setup(s)
			res, err := a.settler().Settle(ctx(t), s.Corr)
			if err != nil || len(res.Moves) != 0 {
				t.Fatalf("result %+v, %v; want nothing moved", res, err)
			}
			if c.why != "" && (len(res.Skips) != 1 || res.Skips[0].Reason != c.why || res.Skips[0].SlotKey != s.Key) {
				t.Fatalf("skips %+v, want one with the reason %s", res.Skips, c.why)
			}
			if st := a.state(t, s); st != "DISPATCHED" || a.slotEvents(t, s.Corr) != 0 {
				t.Fatalf("the slot is %s with %d events, want DISPATCHED and none", st, a.slotEvents(t, s.Corr))
			}
		})
	}
}

// A replay writes nothing twice: the same verdict, settled again and by concurrent callers, gives one move and one event (REQ-EXE-009, idempotence).
func TestAReplayOfTheSameVerdictSettlesOnce(t *testing.T) {
	w := newWorld(t)
	a := w.tenant(t, "ten_ssa1")
	for _, verdict := range []contracts.EnumsV3Verdict{contracts.EnumsV3VerdictACHIEVED, contracts.EnumsV3VerdictUNKNOWN} {
		s := a.newSlot(t)
		a.receipt(t, s)
		if verdict == contracts.EnumsV3VerdictACHIEVED {
			a.finding(t, s, s.Corr, answerFound)
		}
		a.verdict(t, s.Corr, s.Receipt, verdict)
		first, err := a.settler().Settle(ctx(t), s.Corr)
		if err != nil || len(first.Moves) != 1 {
			t.Fatalf("%s: first %+v, %v", verdict, first, err)
		}
		again, err := a.settler().Settle(ctx(t), s.Corr)
		if err != nil || len(again.Moves) != 0 {
			t.Fatalf("%s: replay %+v, %v; want nothing moved", verdict, again, err)
		}
		if n := a.slotEvents(t, s.Corr); n != 1 {
			t.Fatalf("%s: %d slot events after a replay, want 1", verdict, n)
		}
	}

	s := a.newSlot(t)
	a.receipt(t, s)
	a.finding(t, s, s.Corr, answerFound)
	a.verdict(t, s.Corr, s.Receipt, contracts.EnumsV3VerdictACHIEVED)
	const callers = 6
	var wg sync.WaitGroup
	moves := make([]int, callers)
	errs := make([]error, callers)
	start := make(chan struct{})
	for i := 0; i < callers; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			r, err := a.settler().Settle(ctx(t), s.Corr)
			moves[i], errs[i] = len(r.Moves), err
		}(i)
	}
	close(start)
	wg.Wait()
	total := 0
	for i := range moves {
		if errs[i] != nil {
			t.Fatalf("caller %d: %v", i, errs[i])
		}
		total += moves[i]
	}
	if total != 1 || a.events(t, slotsettle.EventApplied, s.Corr) != 1 || a.state(t, s) != "APPLIED" {
		t.Fatalf("%d moves, %d events, state %s; want exactly one of each and APPLIED", total, a.events(t, slotsettle.EventApplied, s.Corr), a.state(t, s))
	}
	chainVerifies(t, a)
}

// Another tenant's verdict, and a verdict of another correlation, are no verdict of this slot (INV-12, INV-38, REQ-SEC-004).
func TestAnotherTenantsVerdictAndAnotherCorrelationsVerdictAreIgnored(t *testing.T) {
	w := newWorld(t)
	a := w.tenant(t, "ten_ssa1")
	b := w.tenant(t, "ten_ssb1")
	sa, sb := a.newSlot(t), b.newSlot(t)
	if sa.Corr != sb.Corr || sa.Receipt != sb.Receipt {
		t.Fatalf("the fixture should give both tenants the same correlation and receipt ids: %+v %+v", sa, sb)
	}
	a.receipt(t, sa)
	b.receipt(t, sb)
	b.finding(t, sb, sb.Corr, answerFound)
	b.verdict(t, sb.Corr, sb.Receipt, contracts.EnumsV3VerdictACHIEVED)

	res, err := a.settler().Settle(ctx(t), sa.Corr)
	if err != nil || len(res.Moves) != 0 || a.state(t, sa) != "DISPATCHED" {
		t.Fatalf("A settled on B's verdict: %+v, %v, state %s", res, err, a.state(t, sa))
	}
	if b.state(t, sb) != "DISPATCHED" {
		t.Fatalf("B's slot moved when A settled: %s", b.state(t, sb))
	}
	// a settler wired to one tenant's name and another tenant's Record does nothing
	crossed := a.settler()
	crossed.Reader = b.reader
	if _, err := crossed.Settle(ctx(t), sa.Corr); !errors.Is(err, slotsettle.ErrRecord) {
		t.Fatalf("a settler reading another tenant's chain: %v, want ErrRecord", err)
	}
	if res, err := b.settler().Settle(ctx(t), sb.Corr); err != nil || len(res.Moves) != 1 || b.state(t, sb) != "APPLIED" {
		t.Fatalf("B settles its own: %+v, %v, state %s", res, err, b.state(t, sb))
	}
	if a.state(t, sa) != "DISPATCHED" || a.slotEvents(t, sa.Corr) != 0 {
		t.Fatalf("A's slot moved when B settled: %s", a.state(t, sa))
	}

	// a verdict and a finding written under another correlation are no verdict of this one
	s1, s2 := a.newSlot(t), a.newSlot(t)
	a.receipt(t, s1)
	a.receipt(t, s2)
	a.finding(t, s1, s2.Corr, answerFound)
	a.verdict(t, s2.Corr, s1.Receipt, contracts.EnumsV3VerdictACHIEVED)
	for _, corr := range []string{s1.Corr, s2.Corr} {
		if res, err := a.settler().Settle(ctx(t), corr); err != nil || len(res.Moves) != 0 {
			t.Fatalf("Settle(%s): %+v, %v; want nothing moved", corr, res, err)
		}
	}
	if a.state(t, s1) != "DISPATCHED" || a.state(t, s2) != "DISPATCHED" {
		t.Fatalf("a slot moved on a verdict of another correlation: %s %s", a.state(t, s1), a.state(t, s2))
	}
}

// An absence never settles a slot, and never releases it here: a release needs a new decision and a new grant (effect_slot_release), which this package does not build (INV-37, AGENT-08, A888).
func TestAnAbsenceDoesNotSettleTheSlot(t *testing.T) {
	w := newWorld(t)
	a := w.tenant(t, "ten_ssa1")

	s := a.newSlot(t)
	a.receipt(t, s)
	a.finding(t, s, s.Corr, answerAbsent)
	a.verdict(t, s.Corr, s.Receipt, contracts.EnumsV3VerdictNOTACHIEVED)
	res, err := a.settler().Settle(ctx(t), s.Corr)
	if err != nil || len(res.Moves) != 0 || len(res.Skips) != 1 || res.Skips[0].Reason != slotsettle.ReasonAbsenceIsNotASettlement {
		t.Fatalf("an absence under NOT_ACHIEVED: %+v, %v; want nothing moved and the absence named", res, err)
	}
	if st := a.state(t, s); st != "DISPATCHED" || a.slotEvents(t, s.Corr) != 0 {
		t.Fatalf("the slot is %s with %d events, want DISPATCHED and none (not APPLIED, not RELEASED)", st, a.slotEvents(t, s.Corr))
	}

	// an absence and a confirmation of the same slot contradict each other: nothing moves, whatever the verdict says
	c := a.newSlot(t)
	a.receipt(t, c)
	a.finding(t, c, c.Corr, answerFound)
	a.finding(t, c, c.Corr, answerAbsent)
	a.verdict(t, c.Corr, c.Receipt, contracts.EnumsV3VerdictACHIEVED)
	res, err = a.settler().Settle(ctx(t), c.Corr)
	if err != nil || len(res.Moves) != 0 || len(res.Skips) != 1 || res.Skips[0].Reason != slotsettle.ReasonContradictoryEvidence || a.state(t, c) != "DISPATCHED" {
		t.Fatalf("contradictory findings: %+v, %v, state %s; want nothing moved", res, err, a.state(t, c))
	}
}

// snapshot is everything a settler could change about an UNKNOWN slot and its tenant: the slot row, as the administrator reads it, and the tenant's chain (its length and its head hash).
func snapshot(t *testing.T, a *tenantWorld, s slot) string {
	t.Helper()
	var row string
	if err := a.w.admin.QueryRow(ctx(t), `SELECT to_jsonb(e)::text FROM effect_slot e WHERE tenant_id = $1 AND slot_key = $2 AND slot_epoch = 1`, a.id, s.Key).Scan(&row); err != nil {
		t.Fatal(err)
	}
	rows := a.rows(t)
	return fmt.Sprintf("%s|%d|%s", row, len(rows), rows[len(rows)-1].Hash)
}

// An UNKNOWN slot is never moved by Execution, whatever Outcome has said since (EXE-14, A1146 under A985, A944, A1113; INV-37). It is moved only by the A985 finding, through the table trigger of
// migration 0059. The settler finds it, writes nothing and changes nothing, and that is no error: not the slot, not the chain, not a skip that names a settle Execution cannot make.
func TestAnUnknownSlotIsNeverMovedWrittenOrFlaggedByExecution(t *testing.T) {
	type scenario struct {
		name  string
		setup func(a *tenantWorld, s slot)
	}
	for _, sc := range []scenario{
		{"a FOUND finding under an ACHIEVED verdict", func(a *tenantWorld, s slot) {
			a.finding(t, s, s.Corr, answerFound)
			a.verdict(t, s.Corr, s.Receipt, contracts.EnumsV3VerdictACHIEVED)
		}},
		{"a later UNKNOWN verdict", func(a *tenantWorld, s slot) {
			a.verdict(t, s.Corr, s.Receipt, contracts.EnumsV3VerdictUNKNOWN)
		}},
		{"an absence finding under a NOT_ACHIEVED verdict", func(a *tenantWorld, s slot) {
			a.finding(t, s, s.Corr, answerAbsent)
			a.verdict(t, s.Corr, s.Receipt, contracts.EnumsV3VerdictNOTACHIEVED)
		}},
		{"a FOUND finding and no later verdict", func(a *tenantWorld, s slot) {
			a.finding(t, s, s.Corr, answerFound)
		}},
	} {
		t.Run(sc.name, func(t *testing.T) {
			w := newWorld(t)
			a := w.tenant(t, "ten_ssa1")
			s := a.newSlot(t)
			a.receipt(t, s)
			a.verdict(t, s.Corr, s.Receipt, contracts.EnumsV3VerdictUNKNOWN)
			if res, err := a.settler().Settle(ctx(t), s.Corr); err != nil || len(res.Moves) != 1 || a.state(t, s) != "UNKNOWN" {
				t.Fatalf("the unknown verdict: %+v, %v, state %s", res, err, a.state(t, s))
			}
			time.Sleep(30 * time.Millisecond)
			sc.setup(a, s)
			before := snapshot(t, a, s)
			res, err := a.settler().Settle(ctx(t), s.Corr)
			if err != nil || len(res.Moves) != 0 {
				t.Fatalf("an UNKNOWN slot: %+v, %v; want no move and no error", res, err)
			}
			if len(res.Skips) != 1 || string(res.Skips[0].Reason) != "SLOT_UNKNOWN" {
				t.Fatalf("an UNKNOWN slot: skips %+v; want the one skip SLOT_UNKNOWN", res.Skips)
			}
			if after := snapshot(t, a, s); after != before {
				t.Fatalf("the settler changed an UNKNOWN slot or its chain:\nbefore %s\nafter  %s", before, after)
			}
			if st := a.state(t, s); st != "UNKNOWN" || a.events(t, slotsettle.EventApplied, s.Corr) != 0 || a.slotEvents(t, s.Corr) != 1 {
				t.Fatalf("the slot is %s with %d APPLIED events and %d slot events, want UNKNOWN, none and the first UNKNOWN event only", st, a.events(t, slotsettle.EventApplied, s.Corr), a.slotEvents(t, s.Corr))
			}
			for _, to := range []string{"APPLIED", "RELEASED", "DISPATCHED"} {
				if _, err := a.exec.Exec(ctx(t), `SELECT effect_slot_advance($1, 1, $2, $3)`, s.Key, to, s.Grant); err == nil {
					t.Fatalf("the holder advanced an UNKNOWN slot to %s", to)
				}
			}
			chainVerifies(t, a)
		})
	}
}

// APPLIED needs all three: a DISPATCHED slot, a FOUND finding of the slot, and Outcome's verdict ACHIEVED (A1135 as settled by A1146; A985, INV-37). Any other verdict, however many FOUND findings
// stand beside it, never applies the slot; a verdict that is ACHIEVED with no FOUND finding never applies it; an APPLIED slot is not applied twice.
func TestAppliedOnlyOnADispatchedSlotWithAFoundFindingUnderAnAchievedVerdict(t *testing.T) {
	w := newWorld(t)
	a := w.tenant(t, "ten_ssa1")
	for _, v := range []contracts.EnumsV3Verdict{contracts.EnumsV3VerdictNOTACHIEVED, contracts.EnumsV3VerdictPARTIALLYACHIEVED, contracts.EnumsV3VerdictPENDINGEXTERNAL, contracts.EnumsV3VerdictCOMPENSATED} {
		s := a.newSlot(t)
		a.receipt(t, s)
		a.finding(t, s, s.Corr, answerFound)
		a.verdict(t, s.Corr, s.Receipt, v)
		res, err := a.settler().Settle(ctx(t), s.Corr)
		if err != nil || len(res.Moves) != 0 || a.state(t, s) != "DISPATCHED" || a.slotEvents(t, s.Corr) != 0 {
			t.Fatalf("FOUND under %s: %+v, %v, state %s, %d events; want nothing moved", v, res, err, a.state(t, s), a.slotEvents(t, s.Corr))
		}
	}
	n := a.newSlot(t)
	a.receipt(t, n)
	a.verdict(t, n.Corr, n.Receipt, contracts.EnumsV3VerdictACHIEVED)
	if res, err := a.settler().Settle(ctx(t), n.Corr); err != nil || len(res.Moves) != 0 || a.state(t, n) != "DISPATCHED" {
		t.Fatalf("ACHIEVED with no FOUND finding: %+v, %v, state %s; want nothing moved", res, err, a.state(t, n))
	}
	ok := a.newSlot(t)
	a.receipt(t, ok)
	a.finding(t, ok, ok.Corr, answerFound)
	a.verdict(t, ok.Corr, ok.Receipt, contracts.EnumsV3VerdictACHIEVED)
	res, err := a.settler().Settle(ctx(t), ok.Corr)
	if err != nil || len(res.Moves) != 1 || res.Moves[0].To != slotsettle.ToApplied || a.state(t, ok) != "APPLIED" || a.events(t, slotsettle.EventApplied, ok.Corr) != 1 {
		t.Fatalf("FOUND under ACHIEVED on a DISPATCHED slot: %+v, %v, state %s; want the one move to APPLIED", res, err, a.state(t, ok))
	}
	if res, err := a.settler().Settle(ctx(t), ok.Corr); err != nil || len(res.Moves) != 0 || a.events(t, slotsettle.EventApplied, ok.Corr) != 1 {
		t.Fatalf("an APPLIED slot, settled again: %+v, %v; want nothing moved and one event", res, err)
	}
}

// A settled slot stays settled: a later verdict does not move an APPLIED slot, and a RESERVED slot (never sent) is not settled by anything.
func TestAnAppliedSlotIsFinalAndAReservedSlotIsNeverSettled(t *testing.T) {
	w := newWorld(t)
	a := w.tenant(t, "ten_ssa1")
	s := a.newSlot(t)
	a.receipt(t, s)
	a.finding(t, s, s.Corr, answerFound)
	a.verdict(t, s.Corr, s.Receipt, contracts.EnumsV3VerdictACHIEVED)
	if res, err := a.settler().Settle(ctx(t), s.Corr); err != nil || len(res.Moves) != 1 {
		t.Fatalf("settle: %+v, %v", res, err)
	}
	a.verdict(t, s.Corr, s.Receipt, contracts.EnumsV3VerdictUNKNOWN)
	res, err := a.settler().Settle(ctx(t), s.Corr)
	if err != nil || len(res.Moves) != 0 || a.state(t, s) != "APPLIED" || a.slotEvents(t, s.Corr) != 1 {
		t.Fatalf("a later verdict on an APPLIED slot: %+v, %v, state %s, %d events; want nothing moved", res, err, a.state(t, s), a.slotEvents(t, s.Corr))
	}
}

// A VERDICT or a finding of the correlation that does not decode as its contract defines it is an error, never "no verdict" and never a reason to settle (fail closed).
func TestAMalformedVerdictIsAnErrorAndMovesNothing(t *testing.T) {
	w := newWorld(t)
	a := w.tenant(t, "ten_ssa1")
	s := a.newSlot(t)
	a.receipt(t, s)
	a.finding(t, s, s.Corr, answerFound)
	a.append(t, a.out, chain.Event{TenantID: a.id, CorrelationID: s.Corr, WrittenBy: "core-outcome", Actor: "core-outcome", EventType: "VERDICT", ObjectRef: "ver_ssbad1",
		Payload: map[string]any{"verdict": map[string]any{"verdict": "ACHIEVED"}, "reason": "PREDICATE_TRUE", "verification_id": "vfy_ssbad1"}})
	if _, err := a.settler().Settle(ctx(t), s.Corr); !errors.Is(err, slotsettle.ErrRecord) {
		t.Fatalf("a malformed verdict: %v, want ErrRecord", err)
	}
	if st := a.state(t, s); st != "DISPATCHED" || a.slotEvents(t, s.Corr) != 0 {
		t.Fatalf("the slot is %s with %d events, want DISPATCHED and none", st, a.slotEvents(t, s.Corr))
	}
}

// EXE-18 (A1891): Outcome's verdict that a handoff of the same correlation was opened is about no receipt: it is no malformed verdict, and it settles no slot.
func TestAVerdictAboutAHandoffNeitherStopsNorSettles(t *testing.T) {
	w := newWorld(t)
	a := w.tenant(t, "ten_ssa1")
	s := a.newSlot(t)
	a.receipt(t, s)
	a.append(t, a.out, chain.Event{TenantID: a.id, CorrelationID: s.Corr, WrittenBy: "core-outcome", Actor: "core-outcome", EventType: "VERDICT", ObjectRef: "hof_ssopen1",
		Payload: map[string]any{"schema_version": "1.0", "handoff_ref": "hof_ssopen1", "basis": "OPENED", "verdict": map[string]any{"verdict": "ACHIEVED", "evidence_reads": []string{"recev_ssopen1"}, "verified_at": "2026-12-24T09:00:00.000Z"}}})
	if _, err := a.settler().Settle(ctx(t), s.Corr); err != nil {
		t.Fatalf("the settling stopped at a verdict about a handoff: %v", err)
	}
	if st := a.state(t, s); st != "DISPATCHED" || a.slotEvents(t, s.Corr) != 0 {
		t.Fatalf("the slot is %s with %d events, want DISPATCHED and none", st, a.slotEvents(t, s.Corr))
	}
}

// The wiring and the request are checked before anything is read or written.
func TestAnUnwiredSettlerOrABadRequestDoesNothing(t *testing.T) {
	w := newWorld(t)
	a := w.tenant(t, "ten_ssa1")
	s := a.newSlot(t)
	good := a.settler()
	for name, mod := range map[string]func(*slotsettle.Settler){
		"no tenant": func(x *slotsettle.Settler) { x.TenantID = "" }, "no pool": func(x *slotsettle.Settler) { x.Pool = nil }, "no reader": func(x *slotsettle.Settler) { x.Reader = nil },
		"no appender": func(x *slotsettle.Settler) { x.Rec = nil }, "no rollback timeout": func(x *slotsettle.Settler) { x.RollbackTimeout = 0 },
	} {
		x := *good
		mod(&x)
		if _, err := x.Settle(ctx(t), s.Corr); !errors.Is(err, slotsettle.ErrConfig) {
			t.Errorf("%s: %v, want ErrConfig", name, err)
		}
	}
	if _, err := good.Settle(ctx(t), "not-a-correlation"); !errors.Is(err, slotsettle.ErrRequest) {
		t.Errorf("a bad correlation: %v, want ErrRequest", err)
	}
	if _, err := good.Settle(t.Context(), s.Corr); !errors.Is(err, slotsettle.ErrRequest) {
		t.Errorf("a context with no deadline: %v, want ErrRequest", err)
	}
}

// Only Outcome's own events are Outcome's output (INV-38): a VERDICT that another emitter wrote is no verdict, and a slot finding whose event the verified Record does not hold is no finding.
func TestOnlyOutcomesOwnEventsCount(t *testing.T) {
	w := newWorld(t)
	a := w.tenant(t, "ten_ssa1")

	s := a.newSlot(t)
	a.receipt(t, s)
	a.finding(t, s, s.Corr, answerFound)
	a.append(t, a.exec, chain.Event{TenantID: a.id, CorrelationID: s.Corr, WrittenBy: "core-execution", Actor: "core-execution", EventType: "VERDICT", ObjectRef: "ver_ssfake1",
		Payload: map[string]any{"verdict": map[string]any{"verdict_id": "ver_ssfake1", "receipt_id": s.Receipt, "verdict": "ACHIEVED", "evidence_reads": []string{}, "predicate_result": nil, "verified_at": "2026-12-10T10:00:00.000Z"},
			"reason": "PREDICATE_TRUE", "verification_id": "vfy_ssfake1"}})
	if res, err := a.settler().Settle(ctx(t), s.Corr); err != nil || len(res.Moves) != 0 || a.state(t, s) != "DISPATCHED" {
		t.Fatalf("an ACHIEVED verdict written by Execution itself: %+v, %v, state %s; want nothing moved", res, err, a.state(t, s))
	}

	u := a.newSlot(t)
	a.receipt(t, u)
	if _, err := a.out.Exec(ctx(t), `SELECT effect_slot_record_effect_finding('evr_ssnone1', $1, 1, 'EFFECT_CONFIRMED', now(), 'recev_notonthechain')`, u.Key); err != nil {
		t.Fatal(err)
	}
	a.verdict(t, u.Corr, u.Receipt, contracts.EnumsV3VerdictACHIEVED)
	res, err := a.settler().Settle(ctx(t), u.Corr)
	if err != nil || len(res.Moves) != 0 || len(res.Skips) != 1 || res.Skips[0].Reason != slotsettle.ReasonNoFoundFinding || a.state(t, u) != "DISPATCHED" {
		t.Fatalf("a slot finding with no event on the Record: %+v, %v, state %s; want nothing moved", res, err, a.state(t, u))
	}
}
