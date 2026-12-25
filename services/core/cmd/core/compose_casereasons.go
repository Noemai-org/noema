package main

// compose_casereasons.go reads the reason of a case from its own record, for the key of a logged reference (A2158, OD-P-313; PERD 27.2; REQ-EXE-005, REQ-CAP-001; INV-02, INV-12, INV-14, INV-19). The
// record is the case list the decision's own snapshot sealed, verified against its hash and read as the tenant's Trust login. Which capability logs a reference is the pack's archetype binding, and
// which list holds the cases is the one read from the case source whose status says what is still open. This file names neither, and logs and records no value.

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/Noemai-org/noema/services/core/evidence/layer"
	"github.com/Noemai-org/noema/services/core/evidence/portread"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trust/intakesources"
	"github.com/Noemai-org/noema/services/core/trust/intake"
)

// errCaseReason is every refusal of the reader itself: the snapshot does not hold one KNOWN case list to read.
var errCaseReason = errors.New("cmd/core: the snapshot holds no case list that gives a reason")

type sealedCaseReasons struct {
	logs     map[string]bool // the capabilities that log a reference, of every served pack
	cases    intakesources.ListSpec
	items    intakesources.SnapshotItems
	payloads PayloadSource
	timeout  time.Duration
}

var _ intake.CaseReasons = sealedCaseReasons{}

// buildCaseReasons builds the reader, or gives nil when no served pack logs a reference or a part is missing: Trust then stores no reason and Execution refuses the write.
func buildCaseReasons(in trustInputsIn, packs [][]byte) (intake.CaseReasons, error) {
	logs := map[string]bool{}
	for _, raw := range packs {
		if len(raw) == 0 {
			continue
		}
		bound, err := archetypesOf(raw)
		if err != nil {
			return nil, err
		}
		if id, ok := bound[logsReference]; ok {
			logs[id] = true
		}
	}
	cases, held := caseListOf(in.ListEntities, in.CaseSource)
	if len(logs) == 0 || !held || !in.screened() || in.Timeout <= 0 || len(in.Pools) == 0 {
		return nil, nil
	}
	pools, err := in.pools()
	if err != nil {
		return nil, err
	}
	items, err := intakesources.NewSnapshotItems(queryLogins{pools}, in.Timeout)
	if err != nil {
		return nil, inputsFail("the snapshot item reader cannot be built", err)
	}
	payloads, err := buildScreenedPayloads(in.Payloads, in.Screen)
	if err != nil {
		return nil, inputsFail("the payload reader cannot be built", err)
	}
	return sealedCaseReasons{logs: logs, cases: cases, items: items, payloads: payloads, timeout: in.Timeout}, nil
}

// caseListOf is the one list read from the case source that has a status. None, or two, is not held: a list is never picked as "the first".
func caseListOf(lists map[string]intakesources.ListSpec, source string) (spec intakesources.ListSpec, held bool) {
	n := 0
	for _, l := range lists {
		if source != "" && l.Source == source && l.Status != nil {
			spec, n = l, n+1
		}
	}
	return spec, n == 1
}

// CaseReason implements intake.CaseReasons.
func (r sealedCaseReasons) CaseReason(ctx context.Context, q intake.CaseReasonQuery) (string, error) {
	if !r.logs[q.CapabilityID] {
		return "", nil
	}
	ctx, cancel := context.WithTimeout(ctx, r.timeout)
	defer cancel()
	items, err := r.items.Items(ctx, q.TenantID, q.SnapshotID)
	if err != nil {
		return "", err
	}
	var lists []intakesources.SnapshotItem
	for _, it := range items {
		if it.Source == r.cases.Source && strings.HasPrefix(it.ResourceScope, r.cases.ScopePrefix) {
			lists = append(lists, it)
		}
	}
	if len(lists) != 1 || lists[0].Status != string(contracts.EnumsV1FactStatusKNOWN) {
		return "", errCaseReason
	}
	payload, err := r.payloads.Payload(ctx, q.TenantID, layer.Item{EvidenceID: lists[0].EvidenceID, PayloadRef: lists[0].PayloadRef, PayloadHash: lists[0].PayloadHash})
	if err != nil {
		return "", err
	}
	return portread.ReasonOfCase(payload, q.CaseID)
}
