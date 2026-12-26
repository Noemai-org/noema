package recovery_test

// RCV-05 (A1047, A888, A945; REQ-VER-008; INV-37, INV-07, AGENT-07): the `Findings` port over the Record. The latest find_effect answer on record for the write a request is about is read from the
// verified rows of the tenant's chain, as the payload record-event.v3 defines (EffectFindingPayload) on a VERIFICATION_READ event; the instant of the latest dispatch of that write is the `at` of its
// DISPATCH_ATTEMPTED event. An answer that cannot be read as the contract defines it is an error, never a proof. All data is SYNTHETIC.

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/execution/recovery"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

type rowsStub struct {
	rows    []chain.Row
	err     error
	tenants []string
}

func (s *rowsStub) Rows(_ context.Context, tenantID string) ([]chain.Row, error) {
	s.tenants = append(s.tenants, tenantID)
	return s.rows, s.err
}

const (
	capCase   = "x.cap.create_escalation_case"
	targetTx  = "x.transaction:txn_synth1"
	corrFind  = "corr_synth01"
	dispatchT = "2026-12-09T10:00:00Z"
)

func dispatchAt(seq int64, corr, cap, target, at string) chain.Row {
	r := dispatchRow(seq, corr, cap, target)
	r.Body = fmt.Sprintf(`{"at":%q,"event_type":"DISPATCH_ATTEMPTED"}`, at)
	return r
}

func findingRow(seq int64, corr, answer, cap, target, asOf string, horizon any) chain.Row {
	p := fmt.Sprintf(`{"finding_answer":%q,"capability":%q,"target_ref":%q,"as_of":%q,"in_flight_horizon_seconds":%v}`, answer, cap, target, asOf, horizon)
	return chain.Row{Seq: seq, EventID: fmt.Sprintf("recev_%d", seq), CorrelationID: corr, EventType: "VERIFICATION_READ", Payload: &p}
}

func findReq() recovery.Request {
	return recovery.Request{TenantID: tenant, CorrelationID: corrFind, RecoveryRequestID: "rrq_1", Reason: "POSTCONDITION_UNVERIFIED", VerdictID: "vrd_1"}
}

func TestTheLatestFindingOfTheWriteIsReadFromTheRecordWithTheLatestDispatchAndTheHorizon(t *testing.T) {
	rows := &rowsStub{rows: []chain.Row{
		dispatchAt(1, corrFind, capCase, targetTx, "2026-12-09T09:00:00Z"),
		dispatchAt(2, corrFind, capCase, targetTx, dispatchT),
		findingRow(3, corrFind, "NOT_YET_KNOWN", capCase, targetTx, "2026-12-09T10:01:00Z", 30),
		findingRow(4, corrFind, "ABSENT_AUTHORITATIVE", capCase, targetTx, "2026-12-09T10:05:00.5Z", 120),
	}}
	got, err := recovery.RecordFindings{Rows: rows}.Latest(context.Background(), findReq())
	if err != nil || got.Ref != "recev_4" || got.Answer != recovery.AbsentAuthoritative || !got.AsOf.Equal(time.Date(2026, 12, 9, 10, 5, 0, 500_000_000, time.UTC)) ||
		!got.LastDispatchAt.Equal(time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC)) || got.InFlightHorizonSeconds == nil || *got.InFlightHorizonSeconds != 120 {
		t.Fatalf("finding %+v, %v; want the latest answer, the latest dispatch's instant and the horizon the read was judged by", got, err)
	}
	if len(rows.tenants) != 1 || rows.tenants[0] != tenant {
		t.Errorf("rows read for %v; want the request's own tenant once", rows.tenants)
	}
}

// No answer on record for the write is a zero Finding, whatever else the chain holds: another correlation's answer, another write's answer, a plain read, and an answer before any dispatch.
func TestAnAnswerOfAnotherCorrelationOrAnotherWriteOrAPlainReadIsNoFinding(t *testing.T) {
	plain := `{"receipt_id":"rcp_1","query":"q","status":200}`
	cases := map[string][]chain.Row{
		"another correlation": {dispatchAt(1, corrFind, capCase, targetTx, dispatchT), findingRow(2, "corr_other", "ABSENT_AUTHORITATIVE", capCase, targetTx, "2026-12-09T10:05:00Z", 30)},
		"another capability":  {dispatchAt(1, corrFind, capCase, targetTx, dispatchT), findingRow(2, corrFind, "ABSENT_AUTHORITATIVE", "x.cap.route_to_internal_owner", targetTx, "2026-12-09T10:05:00Z", 30)},
		"another target":      {dispatchAt(1, corrFind, capCase, targetTx, dispatchT), findingRow(2, corrFind, "ABSENT_AUTHORITATIVE", capCase, "x.transaction:txn_other", "2026-12-09T10:05:00Z", 30)},
		"a plain read":        {dispatchAt(1, corrFind, capCase, targetTx, dispatchT), {Seq: 2, EventType: "VERIFICATION_READ", CorrelationID: corrFind, Payload: &plain}},
		"no dispatch":         {findingRow(1, corrFind, "ABSENT_AUTHORITATIVE", capCase, targetTx, "2026-12-09T10:05:00Z", 30)},
		"no finding":          {dispatchAt(1, corrFind, capCase, targetTx, dispatchT)},
		"nothing":             nil,
	}
	for name, rs := range cases {
		got, err := recovery.RecordFindings{Rows: &rowsStub{rows: rs}}.Latest(context.Background(), findReq())
		if err != nil || got.Answer != "" || got.Ref != "" {
			t.Errorf("%s: finding %+v, %v; want none", name, got, err)
		}
	}
}

// A finding the contract does not define is an error: an unreadable answer is never taken as no answer or as a proof. So is a failed read, a request with no tenant or no rows port.
func TestAFindingThatIsOffTheContractAndAFailedReadAreErrors(t *testing.T) {
	good := []chain.Row{dispatchAt(1, corrFind, capCase, targetTx, dispatchT)}
	for name, bad := range map[string]chain.Row{
		"an unknown answer":          findingRow(2, corrFind, "ABSENT", capCase, targetTx, "2026-12-09T10:05:00Z", 30),
		"a negative horizon":         findingRow(2, corrFind, "ABSENT_AUTHORITATIVE", capCase, targetTx, "2026-12-09T10:05:00Z", -1),
		"a fractional horizon":       findingRow(2, corrFind, "ABSENT_AUTHORITATIVE", capCase, targetTx, "2026-12-09T10:05:00Z", "1.5"),
		"an instant with no zone":    findingRow(2, corrFind, "ABSENT_AUTHORITATIVE", capCase, targetTx, "2026-12-09T10:05:00", 30),
		"an unknown member":          {Seq: 2, EventID: "recev_2", EventType: "VERIFICATION_READ", CorrelationID: corrFind, Payload: ptr(`{"finding_answer":"FOUND","capability":"x.cap.x_y","target_ref":"x.transaction:t","as_of":"2026-12-09T10:05:00Z","in_flight_horizon_seconds":1,"ack":"A"}`)},
		"a payload that is not JSON": {Seq: 2, EventID: "recev_2", EventType: "VERIFICATION_READ", CorrelationID: corrFind, Payload: ptr(`{"finding_answer":`)},
	} {
		if got, err := (recovery.RecordFindings{Rows: &rowsStub{rows: append(append([]chain.Row{}, good...), bad)}}).Latest(context.Background(), findReq()); err == nil {
			t.Errorf("%s: finding %+v and no error", name, got)
		}
	}
	boom := errors.New("synthetic read failure")
	if _, err := (recovery.RecordFindings{Rows: &rowsStub{err: boom}}).Latest(context.Background(), findReq()); !errors.Is(err, boom) {
		t.Errorf("a failed read gave %v; want the read's error", err)
	}
	if _, err := (recovery.RecordFindings{}).Latest(context.Background(), findReq()); err == nil {
		t.Error("no rows port: no error")
	}
	if _, err := (recovery.RecordFindings{Rows: &rowsStub{}}).Latest(context.Background(), recovery.Request{CorrelationID: corrFind}); err == nil {
		t.Error("a request with no tenant: no error")
	}
}

// The handler over the Record port: an absence read after the dispatch and its horizon authorises a retry only with Trust's ALLOW; the same finding before the horizon has passed does not.
func TestTheHandlerOverTheRecordAuthorisesARetryOnlyPastTheHorizon(t *testing.T) {
	for name, tc := range map[string]struct {
		asOf string
		want recovery.Action
	}{
		"past the horizon":   {"2026-12-09T10:05:00Z", recovery.RetryAuthorised},
		"inside the horizon": {"2026-12-09T10:01:00Z", recovery.Escalate},
	} {
		rows := &rowsStub{rows: []chain.Row{dispatchAt(1, corrFind, capCase, targetTx, dispatchT), findingRow(2, corrFind, "ABSENT_AUTHORITATIVE", capCase, targetTx, tc.asOf, 120)}}
		h := recovery.Handler{Trust: &trust{dec: recovery.Decision{DecisionID: "dec_9", Outcome: "ALLOW"}}, Alerts: &alerts{}, Findings: recovery.RecordFindings{Rows: rows}, RetrySafety: allowsRetry()}
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		res, err := h.Handle(ctx, findReq())
		cancel()
		if err != nil || res.Action != tc.want {
			t.Errorf("%s: %+v, %v; want %s", name, res, err, tc.want)
		}
	}
}

func ptr(s string) *string { return &s }

// INV-24, A2297: the Record's finding names the capability of the write it is about, because recovery reads that capability's retry_safety; a finding of another capability is no finding (A1047).
func TestTheFindingNamesTheCapabilityOfTheDispatchedWrite(t *testing.T) {
	rows := &rowsStub{rows: []chain.Row{dispatchAt(1, corrFind, capCase, targetTx, dispatchT), findingRow(2, corrFind, "ABSENT_AUTHORITATIVE", capCase, targetTx, "2026-12-09T10:05:00Z", 120)}}
	f, err := recovery.RecordFindings{Rows: rows}.Latest(context.Background(), findReq())
	if err != nil || f.Capability != capCase || f.Answer != recovery.AbsentAuthoritative {
		t.Fatalf("finding %+v, err %v; want ABSENT_AUTHORITATIVE for %s", f, err, capCase)
	}
}
