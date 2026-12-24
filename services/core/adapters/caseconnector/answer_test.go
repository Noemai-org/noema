package caseconnector_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/adapters"
	"github.com/Noemai-org/noema/services/core/adapters/caseconnector"
	"github.com/Noemai-org/noema/services/core/execution/bridge"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
)

// INV-07, REQ-EXE-007: the contract's word for each class of the port. A class nobody knows, and an acknowledgement with no usable reference, are unknown.
func TestTheAnswerInTheContractsWords(t *testing.T) {
	for _, c := range []struct {
		w    adapters.WriteResult
		want string
	}{
		{adapters.WriteResult{Class: adapters.ClassAck2xx, ExternalAck: "r", RawCode: "201"}, "APPLIED"},
		{adapters.WriteResult{Class: adapters.ClassAck2xx, ExternalAck: "r", RawCode: "200:REPLAY"}, "DUPLICATE"},
		{adapters.WriteResult{Class: adapters.ClassDuplicate409, ExternalAck: "r"}, "DUPLICATE"},
		{adapters.WriteResult{Class: adapters.ClassAck2xx, RawCode: "200:PENDING"}, "TRANSPORT_UNKNOWN:UNPARSEABLE"},
		{adapters.WriteResult{Class: adapters.ClassAck2xx, ExternalAck: "a b"}, "TRANSPORT_UNKNOWN:UNPARSEABLE"},
		{adapters.WriteResult{Class: adapters.ClassVersionConflict, CurrentVersionToken: "v8"}, "VERSION_CONFLICT"},
		{adapters.WriteResult{Class: adapters.ClassVersionConflict}, "VERSION_CONFLICT"},
		{adapters.WriteResult{Class: adapters.ClassRejected4xx, RawCode: "400"}, "REFUSED"},
		{adapters.WriteResult{Class: adapters.ClassDuplicateCreate, RawCode: "412"}, "REFUSED"},
		{adapters.WriteResult{Class: adapters.ClassTimeout}, "TRANSPORT_UNKNOWN:TIMEOUT"},
		{adapters.WriteResult{Class: adapters.ClassConnectionReset}, "TRANSPORT_UNKNOWN:CONNECTION_RESET"},
		{adapters.WriteResult{Class: adapters.ClassServer5xx, RawCode: "500"}, "TRANSPORT_UNKNOWN:SERVER_ERROR"},
		{adapters.WriteResult{Class: adapters.ClassNoResponse, RawCode: "302:UNRECOGNISED"}, "TRANSPORT_UNKNOWN:UNPARSEABLE"},
		{adapters.WriteResult{Class: adapters.ClassNoResponse}, "TRANSPORT_UNKNOWN:SILENCE"},
		{adapters.WriteResult{Class: "ANOTHER"}, "TRANSPORT_UNKNOWN:SILENCE"},
	} {
		h := wholeHeld()
		h.answer = c.w
		if got, _, _ := applyTo(t, system(h), bridge.CapCreateEscalationCase, func(*contracts.ActionConnectorV1ApplyRequest) {}); got != c.want || h.writes != 1 {
			t.Errorf("%+v: %s after %d writes, want %s and one", c.w, got, h.writes, c.want)
		}
	}
}

// The current version and the refusal's code are in the form the contract allows, whatever the target said.
func TestTheWordsOfARefusalFitTheContract(t *testing.T) {
	long := strings.Repeat("v", 257)
	for _, c := range []struct {
		w    adapters.WriteResult
		want string
	}{
		{adapters.WriteResult{Class: adapters.ClassVersionConflict, CurrentVersionToken: long[:256]}, `"current_version":"` + long[:256] + `"`},
		{adapters.WriteResult{Class: adapters.ClassVersionConflict, CurrentVersionToken: long}, `"current_version":"none"`},
		{adapters.WriteResult{Class: adapters.ClassVersionConflict}, `"current_version":"none"`},
		{adapters.WriteResult{Class: adapters.ClassRejected4xx, RawCode: "409:IDEMPOTENCY_CONFLICT"}, `"code":"IDEMPOTENCY_CONFLICT"`},
		{adapters.WriteResult{Class: adapters.ClassRejected4xx, RawCode: "400"}, `"code":"TARGET_REJECTED"`},
		{adapters.WriteResult{Class: adapters.ClassRejected4xx, RawCode: "400:not a <code>"}, `"code":"TARGET_REJECTED"`},
		{adapters.WriteResult{Class: adapters.ClassDuplicateCreate, RawCode: "412:PRECONDITION_FAILED"}, `"code":"DUPLICATE_CREATE"`},
		{adapters.WriteResult{Class: adapters.ClassDefect, RawCode: "ADAPTER:INVALID_INPUT"}, `"code":"INVALID_INPUT"`},
	} {
		h := wholeHeld()
		h.answer = c.w
		params := encoded(t, paramsOf(bridge.CapCreateEscalationCase))
		raw := system(h).For(principal, caseconnector.CommandCreate, params, time.Second).Apply(context.Background(), contracts.ActionConnectorV1ApplyRequest{SchemaVersion: "1.0", TenantId: tenant, SubjectRef: subject,
			Command: caseconnector.CommandCreate, IdempotencyKey: contracts.CommonV1IdempotencyKeyId(key), ExpectedVersion: "none", SlotKey: key, Params: params})
		if !strings.Contains(string(raw), c.want) {
			t.Errorf("%+v: %s, want %s", c.w, raw, c.want)
		}
	}
}

// The effect's time is the target's own, and the clock's where the target gave none or something that is not a time.
func TestTheTimeOfAnEffect(t *testing.T) {
	const now, theirs = "2026-12-24T09:00:00Z", "2026-12-24T08:00:00Z"
	rec := adapters.CaseRecord{CreatedAt: theirs}
	for name, c := range map[string]struct {
		capability string
		w          adapters.WriteResult
		want       string
	}{
		"create":    {bridge.CapCreateEscalationCase, adapters.WriteResult{Case: &rec}, theirs},
		"route":     {bridge.CapRouteToInternalOwner, adapters.WriteResult{Case: &rec}, now}, // the case's creation is not the route's time
		"evidence":  {bridge.CapRecordInvestigationEvidence, adapters.WriteResult{Evidence: &adapters.EvidenceRecord{AttachedAt: theirs}}, theirs},
		"complaint": {bridge.CapLogComplaintReference, adapters.WriteResult{Complaint: &adapters.ComplaintRecord{LoggedAt: theirs}}, theirs},
		"not one":   {bridge.CapCreateEscalationCase, adapters.WriteResult{Case: &adapters.CaseRecord{CreatedAt: "soon"}}, now},
		"none":      {bridge.CapCreateEscalationCase, adapters.WriteResult{}, now},
	} {
		h := wholeHeld()
		c.w.Class, c.w.ExternalAck = adapters.ClassAck2xx, "r"
		h.answer = c.w
		params := encoded(t, paramsOf(c.capability))
		raw := system(h).For(principal, commandOf[c.capability], params, time.Second).Apply(context.Background(), contracts.ActionConnectorV1ApplyRequest{SchemaVersion: "1.0", TenantId: tenant, SubjectRef: subject,
			Command: commandOf[c.capability], IdempotencyKey: contracts.CommonV1IdempotencyKeyId(key), ExpectedVersion: version, SlotKey: key, Params: params})
		if !strings.Contains(string(raw), `"applied_at":"`+c.want+`"`) {
			t.Errorf("%s: %s, want the time %s", name, raw, c.want)
		}
	}
}
