package adapters

// sources.go is the connector layer's implementation of the Evidence Layer's generic read port (EVD-07, A5; REQ-CTX-001, REQ-ENV-001; INV-12, INV-14, INV-19). The topology of the target
// system (which pack-declared source is the ledger read, the switch read, the destination read, the case list and the complaint list) is the Topology the composition gives from the pack's
// evidence sources; the Evidence Layer asks for a Target and gets a normalised Answer, and never sees a ledger entry, a switch record or a case. The interpretation below moved here from
// evidence/portread without a change of behaviour: what is determinate, what is malformed and what is unavailable are the same words as before.

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"time"

	"github.com/Noemai-org/noema/services/core/platform/sourceread"
)

// Topology says which pack-declared target each read of the target system answers. A role a deployment does not use is left empty; no two used targets are the same.
type Topology struct {
	Ledger, Switch, Destination, CaseList, ComplaintList sourceread.Target
}

// ReadSources implements sourceread.SourceReader over the logical services. A role whose port is nil answers nothing: its target is refused.
type ReadSources struct {
	Ledger      Ledger
	Switch      Switch
	Destination Destination
	Cases       Case
	Complaints  CaseRecords
	Topology    Topology
}

var _ sourceread.SourceReader = (*ReadSources)(nil)

// ErrUnknownTarget is the answer for a target this reader's topology does not name.
var ErrUnknownTarget = errors.New("adapters: the target is not one of this topology")

var recordRefRe = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,64}$`)

// Validate refuses a topology with no target at all, a half-named target, or a repeated target.
func (t Topology) Validate() error {
	seen := map[sourceread.Target]bool{}
	for _, x := range []sourceread.Target{t.Ledger, t.Switch, t.Destination, t.CaseList, t.ComplaintList} {
		if x == (sourceread.Target{}) {
			continue
		}
		if x.Source == "" || x.ResourceKind == "" || seen[x] {
			return fmt.Errorf("adapters: the topology has a half-named or repeated target")
		}
		seen[x] = true
	}
	if len(seen) == 0 {
		return fmt.Errorf("adapters: the topology names no target")
	}
	return nil
}

// Read answers one target about one subject in the scope.
func (r *ReadSources) Read(ctx context.Context, scope sourceread.Scope, target sourceread.Target, ref string) (sourceread.Answer, error) {
	switch target {
	case r.Topology.Ledger:
		if r.Ledger == nil {
			return sourceread.Answer{}, ErrUnknownTarget
		}
		return r.ledger(ctx, scope, ref)
	case r.Topology.Switch:
		if r.Switch == nil {
			return sourceread.Answer{}, ErrUnknownTarget
		}
		return r.switchRead(ctx, scope, ref)
	case r.Topology.Destination:
		if r.Destination == nil {
			return sourceread.Answer{}, ErrUnknownTarget
		}
		return r.destination(ctx, scope, ref)
	case r.Topology.CaseList:
		if r.Cases == nil {
			return sourceread.Answer{}, ErrUnknownTarget
		}
		return r.caseList(ctx, scope, ref)
	case r.Topology.ComplaintList:
		if r.Complaints == nil {
			return sourceread.Answer{}, ErrUnknownTarget
		}
		return r.complaintList(ctx, scope, ref)
	}
	return sourceread.Answer{}, ErrUnknownTarget
}

func unavailable(p Provenance) sourceread.Answer {
	return sourceread.Answer{Unavailable: true, Provenance: p}
}

func malformedAnswer(p Provenance) sourceread.Answer {
	return sourceread.Answer{Malformed: true, Provenance: p}
}

func (r *ReadSources) ledger(ctx context.Context, scope Scope, ref string) (sourceread.Answer, error) {
	got, err := r.Ledger.LedgerEntries(ctx, scope, ref)
	switch {
	case err != nil:
		return sourceread.Answer{}, err
	case got.IsUnavailable():
		return unavailable(got.Provenance), nil
	}
	entries := append([]LedgerEntry(nil), got.Entries...)
	sort.Slice(entries, func(i, j int) bool { return entries[i].EntryID < entries[j].EntryID })
	rows := make([]any, 0, len(entries))
	determinate := len(entries) > 0 // an empty ledger is an absence, never a fact (INV-19)
	var latest time.Time
	var maxVersion int64
	for i, e := range entries {
		at, perr := time.Parse(time.RFC3339, e.PostedAt)
		if perr != nil || e.Validate() != nil {
			return malformedAnswer(got.Provenance), nil
		}
		if at.After(latest) {
			latest = at
		}
		if i == 0 || e.Version > maxVersion {
			maxVersion = e.Version
		}
		if e.PostingStatus == PostingPending {
			determinate = false // a pending posting can still change
		}
		rows = append(rows, map[string]any{"entry_id": e.EntryID, "account_ref": e.AccountRef, "entry_type": string(e.EntryType), "amount_minor": e.AmountMinor,
			"currency": e.Currency, "posting_status": string(e.PostingStatus), "posted_at": e.PostedAt, "version": e.Version})
	}
	payload := map[string]any{"transaction_ref": ref, "entries": rows, "complete": true} // the read answered and was not unavailable (A706)
	if len(entries) > 0 {
		payload["version_token"] = strconv.FormatInt(maxVersion, 10) // the maximum entry version; an empty ledger has no token (A706, INV-19)
	}
	return sourceread.Answer{Provenance: got.Provenance, EffectiveAt: latest, Determinate: determinate, Payload: payload}, nil
}

func (r *ReadSources) switchRead(ctx context.Context, scope Scope, ref string) (sourceread.Answer, error) {
	got, err := r.Switch.SwitchStatus(ctx, scope, ref)
	switch {
	case err != nil:
		return sourceread.Answer{}, err
	case got.Unavailable:
		return unavailable(got.Provenance), nil
	}
	at, perr := time.Parse(time.RFC3339, got.Record.ReceivedAt)
	if perr != nil || got.Record.Validate() != nil || got.Record.TransactionRef != ref {
		return malformedAnswer(got.Provenance), nil
	}
	rec := got.Record
	determinate := rec.IsTerminal && rec.SemanticStatus != SwitchUnknown // a success that is not terminal is not a credited transfer
	return sourceread.Answer{Provenance: got.Provenance, EffectiveAt: at, Determinate: determinate, Payload: map[string]any{"transaction_ref": ref, "switch_ref": rec.SwitchRef,
		"raw_code": rec.RawCode, "raw_code_label": rec.RawCodeLabel, "semantic_status": string(rec.SemanticStatus), "is_terminal": rec.IsTerminal, "destination_ack": rec.DestinationAck,
		"received_at": rec.ReceivedAt, "raw_payload_hash": rec.RawPayloadHash}}, nil
}

func (r *ReadSources) destination(ctx context.Context, scope Scope, ref string) (sourceread.Answer, error) {
	got, err := r.Destination.DestinationStatus(ctx, scope, ref)
	switch {
	case err != nil:
		return sourceread.Answer{}, err
	case got.Unavailable:
		return unavailable(got.Provenance), nil
	}
	at, perr := time.Parse(time.RFC3339, got.Status.EffectiveAt)
	if perr != nil || got.Status.Validate() != nil || got.Status.TransactionRef != ref {
		return malformedAnswer(got.Provenance), nil
	}
	s := got.Status
	creditFinal := s.CreditState != CreditUnknown && s.CreditState != CreditPending
	return sourceread.Answer{Provenance: got.Provenance, EffectiveAt: at, Determinate: creditFinal && s.SettlementState.IsTerminal(), Payload: map[string]any{"transaction_ref": ref,
		"credit_state": string(s.CreditState), "settlement_state": string(s.SettlementState), "effective_at": s.EffectiveAt, "observed_at": s.ObservedAt}}, nil
}

// markerAgrees is the page's own check: complete has no cursor, incomplete has one.
func markerAgrees(complete bool, nextCursor string) bool { return complete == (nextCursor == "") }

// caseList answers the cases of one transaction in the scope. Its rows carry the case's own times as text: the caller reads them.
func (r *ReadSources) caseList(ctx context.Context, scope Scope, ref string) (sourceread.Answer, error) {
	page, err := r.Cases.FindCases(ctx, CaseQuery{TenantID: scope.TenantID, PrincipalID: scope.PrincipalID, TransactionRef: ref})
	if err != nil {
		return sourceread.Answer{}, err
	}
	prov := Provenance{RawHash: page.RawHash}
	if !markerAgrees(page.Complete, page.NextCursor) {
		return malformedAnswer(prov), nil
	}
	recs := append([]CaseRecord(nil), page.Items...)
	sort.Slice(recs, func(i, j int) bool { return recs[i].CaseID < recs[j].CaseID })
	rows := make([]any, 0, len(recs))
	ids := make([]string, 0, len(recs))
	for i, c := range recs {
		switch {
		case !recordRefRe.MatchString(c.CaseID), c.Status == "", c.TenantID != scope.TenantID, c.PrincipalID != scope.PrincipalID, c.TransactionRef != ref,
			i > 0 && recs[i-1].CaseID == c.CaseID:
			return malformedAnswer(prov), nil
		}
		ids = append(ids, c.CaseID)
		rows = append(rows, map[string]any{"case_id": c.CaseID, "reference": c.Reference, "status": c.Status, "owner_queue": c.OwnerQueue, "priority": c.Priority,
			"transaction_ref": c.TransactionRef, "reason_code": c.ReasonCode, "created_by_intent": c.CreatedByIntent, "epoch": c.Epoch, "created_at": c.CreatedAt})
	}
	return sourceread.Answer{Provenance: prov, Rows: rows, Complete: page.Complete, Keys: ids, Empty: page.Complete && len(ids) == 0}, nil
}

// complaintList answers the complaints of one case of the scope's tenant.
func (r *ReadSources) complaintList(ctx context.Context, scope Scope, caseID string) (sourceread.Answer, error) {
	page, err := r.Complaints.FindComplaints(ctx, RecordQuery{TenantID: scope.TenantID, CaseID: caseID})
	if err != nil {
		return sourceread.Answer{}, err
	}
	prov := Provenance{RawHash: page.RawHash}
	if !markerAgrees(page.Complete, page.NextCursor) {
		return malformedAnswer(prov), nil
	}
	recs := append([]ComplaintRecord(nil), page.Items...)
	sort.Slice(recs, func(i, j int) bool { return recs[i].ComplaintRef < recs[j].ComplaintRef })
	rows := make([]any, 0, len(recs))
	for i, c := range recs {
		if !recordRefRe.MatchString(c.ComplaintRef) || c.CaseID != caseID || c.TenantID != scope.TenantID || (i > 0 && recs[i-1].ComplaintRef == c.ComplaintRef) {
			return malformedAnswer(prov), nil
		}
		rows = append(rows, map[string]any{"complaint_ref": c.ComplaintRef, "case_id": c.CaseID, "logged_at": c.LoggedAt, "clock_started_at": c.ClockStartedAt})
	}
	return sourceread.Answer{Provenance: prov, Rows: rows, Complete: page.Complete}, nil
}

// CandidateSearch adapts Transactions to the generic candidate search. The query is validated by the adapter's own rules; a candidate it cannot vouch for is MALFORMED.
type CandidateSearch struct{ Transactions Transactions }

var _ sourceread.CandidateSearcher = CandidateSearch{}

// FindCandidates implements sourceread.CandidateSearcher.
func (c CandidateSearch) FindCandidates(ctx context.Context, scope sourceread.Scope, q sourceread.CandidateQuery) (sourceread.CandidatePage, error) {
	if c.Transactions == nil {
		return sourceread.CandidatePage{}, ErrUnknownTarget
	}
	page, err := c.Transactions.FindCandidates(ctx, scope, TransactionQuery{AccountRef: q.AccountRef, From: q.From, To: q.To, AmountMinMinor: q.AmountMinMinor,
		AmountMaxMinor: q.AmountMaxMinor, Counterparty: q.Counterparty, Limit: q.Limit, Cursor: q.Cursor})
	if err != nil {
		return sourceread.CandidatePage{}, err
	}
	out := sourceread.CandidatePage{Complete: page.Complete, NextCursor: page.NextCursor, Provenance: page.Provenance, Items: make([]sourceread.Candidate, 0, len(page.Items))}
	for _, it := range page.Items {
		out.Items = append(out.Items, sourceread.Candidate{Ref: it.TransactionRef, AccountRef: it.AccountRef, Direction: it.Direction, AmountMinor: it.AmountMinor,
			Currency: it.Currency, Counterparty: it.Counterparty, OccurredAt: it.OccurredAt})
	}
	return out, nil
}
