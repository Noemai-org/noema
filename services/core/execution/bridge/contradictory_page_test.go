package bridge_test

// EVD-07 (INV-19, INV-17; REQ-EXE-003, REQ-EXE-004): a list that says it is whole and also names where the next page is contradicts itself, so it proves no absence and no "exactly one". The
// grant is then void (an error), never passed. All data is SYNTHETIC.

import (
	"context"
	"testing"

	"github.com/Noemai-org/noema/services/core/adapters"
	"github.com/Noemai-org/noema/services/core/execution/bridge"
	"github.com/Noemai-org/noema/services/core/execution/controller"
)

func TestAWholeListThatNamesANextPageProvesNothing(t *testing.T) {
	create := controller.PlanStep{CapabilityID: bridge.CapCreateEscalationCase, Params: map[string]any{"transaction_ref": "TX1", "epoch": int64(1)}}
	src := &recorder{page: adapters.CasePage{Complete: true, NextCursor: "p2"}}
	if got, err := (bridge.CaseRevalidator{Case: src}).Revalidate(context.Background(), grant(), create); err == nil || got.Passed {
		t.Errorf("the create: %+v, %v; want an error", got, err)
	}
	record := controller.PlanStep{CapabilityID: bridge.CapLogComplaintReference, Params: complaintReq().Params}
	recs := &recordsRecorder{cpage: adapters.ComplaintPage{Complete: true, NextCursor: "p2"}}
	if got, err := (bridge.CaseRevalidator{Case: &recorder{get: openCase()}, Records: recs}).Revalidate(context.Background(), recordGrant(), record); err == nil || got.Passed {
		t.Errorf("the second record: %+v, %v; want an error", got, err)
	}
	one := adapters.CaseRecord{CaseID: "case_1", Status: "OPEN", VersionToken: "v3", IdempotencyKey: "idk_v1_k", TenantID: "ten_aa"}
	src = &recorder{page: adapters.CasePage{Complete: true, NextCursor: "p2", Items: []adapters.CaseRecord{one}}}
	if got, err := (bridge.CaseReadBack{Case: src}).ReadCaseByKey(context.Background(), "ten_aa", "idk_v1_k"); err == nil {
		t.Errorf("the read back: %+v; want an error", got)
	}
}
