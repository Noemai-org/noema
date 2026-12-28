package main

// compose_matterreasons.go reads the reason of a case from its own record, for the key of a logged reference (A2158, OD-P-313; PERD 27.2; REQ-EXE-005, REQ-CAP-001; INV-02, INV-12, INV-14, INV-16, INV-19).
// The record is the case list the decision's own snapshot sealed, verified against its hash and read as the tenant's Trust login. Which capability logs a reference, and which list holds the cases it is
// logged on, are the pack's own that declares it. This file names neither, and logs and records no value.

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/Noemai-org/noema/services/core/evidence/layer"
	"github.com/Noemai-org/noema/services/core/evidence/portread"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	trustport "github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trust"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trust/intakesources"
	"github.com/Noemai-org/noema/services/core/trust/intake"
)

// errMatterReason is every refusal of the reader itself: the snapshot, or the pack, does not give one KNOWN list to read.
var errMatterReason = errors.New("cmd/core: the snapshot holds no list that gives the reason")

type sealedMatterReasons struct {
	lists    map[string]intakesources.ListSpec // by capability that logs a reference: the list that holds what it is logged on, of the pack that declares it; the zero value refuses
	items    intakesources.SnapshotItems
	payloads PayloadSource
	timeout  time.Duration
}

var _ intake.MatterReasons = sealedMatterReasons{}

// buildMatterReasons builds the reader over the process's own pack and the packs of the tenants' sets, or gives nil when none logs a reference or a part is missing: Trust then stores no reason and
// Execution refuses the write. Two packs that declare one capability and do not agree on its list are an error.
func buildMatterReasons(base trustInputsIn, sets map[string]trustInputsIn) (intake.MatterReasons, error) {
	r := sealedMatterReasons{lists: map[string]intakesources.ListSpec{}, timeout: base.Timeout}
	if err := r.add(base); err != nil {
		return nil, err
	}
	for _, own := range sets {
		if err := r.add(own); err != nil {
			return nil, err
		}
	}
	if len(r.lists) == 0 || !base.screened() || base.Timeout <= 0 || len(base.Pools) == 0 {
		return nil, nil
	}
	pools, err := base.pools()
	if err != nil {
		return nil, err
	}
	if r.items, err = intakesources.NewSnapshotItems(queryLogins{pools}, base.Timeout); err != nil {
		return nil, inputsFail("the snapshot item reader cannot be built", err)
	}
	if r.payloads, err = buildScreenedPayloads(base.Payloads, base.Screen); err != nil {
		return nil, inputsFail("the payload reader cannot be built", err)
	}
	return r, nil
}

func (r sealedMatterReasons) add(in trustInputsIn) error {
	if len(in.Verified.Pack) == 0 {
		return nil
	}
	bound, err := archetypesOf(in.Verified.Pack)
	if err != nil {
		return err
	}
	id, logs := bound[logsReference]
	if !logs {
		return nil
	}
	list := matterList(in.ListEntities)
	if held, twice := r.lists[id]; twice && (held.Source != list.Source || held.ScopePrefix != list.ScopePrefix) {
		return inputsFail("two packs do not agree on the list a logged reference is read from", nil)
	}
	r.lists[id] = list
	return nil
}

// matterList is the one list whose status says what is still open (only the lists of the case source have one, withStatusWords). None, or two, gives the zero value: a list is never picked as "the first".
func matterList(lists map[string]intakesources.ListSpec) (only intakesources.ListSpec) {
	n := 0
	for _, l := range lists {
		if l.Status != nil {
			only, n = l, n+1
		}
	}
	if n != 1 {
		return intakesources.ListSpec{}
	}
	return only
}

// MatterReason implements intake.MatterReasons.
func (r sealedMatterReasons) MatterReason(ctx context.Context, q intake.MatterReasonQuery) (string, error) {
	list, logs := r.lists[q.CapabilityID]
	if !logs {
		return "", nil
	}
	if list.Source == "" {
		return "", errMatterReason
	}
	ctx, cancel := context.WithTimeout(ctx, r.timeout)
	defer cancel()
	items, err := r.items.Items(ctx, q.TenantID, q.SnapshotID)
	if err != nil {
		return "", err
	}
	var held []intakesources.SnapshotItem
	for _, it := range items {
		if it.Source == list.Source && strings.HasPrefix(it.ResourceScope, list.ScopePrefix) {
			held = append(held, it)
		}
	}
	if len(held) != 1 || held[0].Status != string(contracts.EnumsV1FactStatusKNOWN) {
		return "", errMatterReason
	}
	payload, err := r.payloads.Payload(ctx, q.TenantID, layer.Item{EvidenceID: held[0].EvidenceID, PayloadRef: held[0].PayloadRef, PayloadHash: held[0].PayloadHash})
	if err != nil {
		return "", err
	}
	return portread.ReasonOfMatter(payload, q.Facts[trustport.MatterFact])
}
