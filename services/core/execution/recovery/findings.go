package recovery

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

// findings.go is the Findings port over the Record (RCV-05; A1047, A888, A945, A977; REQ-VER-008; INV-37, INV-07, AGENT-07, AGENT-08). It reads, as the request's tenant, the verified rows of
// the chain and answers from them alone; it never takes the answer from the caller and never calls the target.

// RecordRows reads the verified rows of one tenant's chain: the tenant comes from the database login of the reader (chain.ReadChain, DEBT-04), and the rows have been verified from genesis,
// as the budget gate's are. An implementation that cannot say so does not belong here.
type RecordRows interface {
	Rows(ctx context.Context, tenantID string) ([]chain.Row, error)
}

// RecordFindings is Findings over the Record.
//
// The write a request is about is the one its correlation dispatched last: the capability and target_ref of the latest DISPATCH_ATTEMPTED, which is the key of the dispatch budget (Gate), so
// a finding about another capability or another target is no finding for it. The finding is the latest VERIFICATION_READ of that write whose payload is the record-event.v3
// EffectFindingPayload; a plain read, which has no finding_answer, is not one. A finding that does not decode as the contract defines it (a closed object, a known answer, an integer horizon of at
// least 0, an instant with its zone) is an error and is never "no finding" or a proof. No dispatch with a readable key, or no finding for it, is a zero Finding. LastDispatchAt is the `at` of
// the latest dispatch of that write, and a dispatch whose instant cannot be read leaves it zero, which is no proof (Handler.absence).
type RecordFindings struct{ Rows RecordRows }

var _ Findings = RecordFindings{}

var errFindings = errors.New(errPrefix + "the finding cannot be read from the Record")

// Latest implements Findings.
func (f RecordFindings) Latest(ctx context.Context, r Request) (Finding, error) {
	if f.Rows == nil || r.TenantID == "" || r.CorrelationID == "" {
		return Finding{}, errFindings
	}
	rows, err := f.Rows.Rows(ctx, r.TenantID)
	if err != nil {
		return Finding{}, fmt.Errorf("%sthe tenant's rows: %w", errPrefix, err)
	}
	var last *chain.Row // the correlation's latest dispatch: it names the write
	for i := range rows {
		if rows[i].CorrelationID == r.CorrelationID && rows[i].EventType == "DISPATCH_ATTEMPTED" && (last == nil || rows[i].Seq > last.Seq) {
			last = &rows[i]
		}
	}
	if last == nil {
		return Finding{}, nil
	}
	capability, target, ok := dispatchKey(*last)
	if !ok {
		return Finding{}, nil
	}
	out := Finding{LastDispatchAt: atOf(*last), Capability: capability}
	var found *chain.Row
	var payload contracts.RecordEventV4EffectFindingPayload
	for i := range rows {
		row := rows[i]
		if row.CorrelationID != r.CorrelationID || row.EventType != "VERIFICATION_READ" {
			continue
		}
		p, isFinding, err := findingOf(row)
		if err != nil {
			return Finding{}, err
		}
		if isFinding && string(p.Capability) == capability && string(p.TargetRef) == target && (found == nil || row.Seq > found.Seq) {
			found, payload = &rows[i], p
		}
	}
	if found == nil {
		return Finding{}, nil
	}
	asOf, err := time.Parse(time.RFC3339Nano, string(payload.AsOf))
	if err != nil {
		return Finding{}, errFindings
	}
	horizon := payload.InFlightHorizonSeconds
	out.Ref, out.Answer, out.AsOf, out.InFlightHorizonSeconds = found.EventID, string(payload.FindingAnswer), asOf, &horizon
	return out, nil
}

// findingOf decodes the payload of a VERIFICATION_READ row. A payload with no finding_answer is a plain read: (zero, false, nil). One that has it must be the contract's payload.
func findingOf(r chain.Row) (contracts.RecordEventV4EffectFindingPayload, bool, error) {
	if r.Payload == nil {
		return contracts.RecordEventV4EffectFindingPayload{}, false, nil
	}
	var head map[string]json.RawMessage
	if json.Unmarshal([]byte(*r.Payload), &head) != nil {
		return contracts.RecordEventV4EffectFindingPayload{}, false, errFindings
	}
	if _, ok := head["finding_answer"]; !ok {
		return contracts.RecordEventV4EffectFindingPayload{}, false, nil
	}
	var p contracts.RecordEventV4EffectFindingPayload
	if err := json.Unmarshal([]byte(*r.Payload), &p); err != nil {
		return contracts.RecordEventV4EffectFindingPayload{}, false, errFindings
	}
	if p.InFlightHorizonSeconds < 0 { // the generated type holds the members, not the schema's minimum
		return contracts.RecordEventV4EffectFindingPayload{}, false, errFindings
	}
	return p, true, nil
}

// atOf is the `at` of the event body, or the zero time when it cannot be read.
func atOf(r chain.Row) time.Time {
	var b struct {
		At string `json:"at"`
	}
	if json.Unmarshal([]byte(r.Body), &b) != nil {
		return time.Time{}
	}
	t, err := time.Parse(time.RFC3339Nano, b.At)
	if err != nil {
		return time.Time{}
	}
	return t
}
