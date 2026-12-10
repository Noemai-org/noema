package portread

// The case list and the complaint_ref list (TRU-07 portread slice; ruling A461, interim, relayed, not yet committed; A438; REQ-CTX-001, REQ-CTX-007, REQ-RES-001;
// INV-12, INV-19, INV-21; AGENT-09).
//
// The stand-in's case list is mock-case's CasePage: its items and its own `complete` marker. The complaint_ref list is its own list, read from FindComplaints, with its own
// marker. Each is recorded as one evidence item whose payload is `{"items": [...], "complete": <bool>}`, the keys the evidence mapping's list entities read (the pack's evidence mapping,
// ListRows). A list is KNOWN only when its own marker says it is the whole answer: an incomplete list is UNKNOWN, never an empty "none" (INV-19). An answer the reader cannot use
// is an UNKNOWN item with no payload, not an error and not a guess.

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/Noemai-org/noema/services/core/evidence/layer"
	"github.com/Noemai-org/noema/services/core/platform/sourceread"
)

func (r *Reader) casesConfigured() error {
	switch {
	case r.Reads == nil || r.Rec == nil || r.Clock == nil:
		return errors.New(prefix + "the reader is not configured for the case lists")
	case r.ReadTimeout <= 0:
		return errors.New(prefix + "the reader needs a positive read timeout from configuration")
	case r.MaxPayloadBytes <= 0:
		return errors.New(prefix + "the reader needs a positive list size limit from configuration")
	case !readByAllowed[r.ReadBy]:
		return fmt.Errorf("%sread_by %q is not allowed", prefix, r.ReadBy)
	}
	for _, s := range []Source{r.Lists.Primary, r.Lists.Dependent} {
		if err := s.check(); err != nil {
			return err
		}
	}
	return nil
}

// ReadCases reads the case list of one transaction and, from a usable complete case list, the complaint list of those cases, and records one evidence item for each. The scope is the
// authenticated session's tenant and principal, passed to the ports unchanged. A port that cannot answer is an item whose status says so, not an error. The port has no global complaint
// search, so complaints are read only for the cases of a usable complete list. When the case list is unusable or unavailable (the read failed, or its list is incomplete or cannot be used),
// the complaint list is recorded as an explicit UNKNOWN item with no payload and no bytes, never left out and never an empty "none" (A473, interim, relayed, recorded in docs#216, not yet
// merged; INV-19). An empty list marked complete from a source that answered is "no cases": no complaint is read and no complaint item is recorded. An error is returned only for a request or configuration the reader refuses before reading, and for a failure to record (nothing further is read after it, EC-E16); the items
// recorded before that failure are returned with the error.
func (r *Reader) ReadCases(ctx context.Context, scope sourceread.Scope, correlationID, transactionRef string) ([]layer.Item, error) {
	if _, ok := ctx.Deadline(); !ok {
		return nil, errors.New(prefix + "the context needs a deadline")
	}
	if err := r.casesConfigured(); err != nil {
		return nil, err
	}
	if err := scope.Validate(); err != nil {
		return nil, err
	}
	if !principalRe.MatchString(scope.PrincipalID) {
		return nil, fmt.Errorf("%sthe session's principal does not match the contract", prefix)
	}
	if !recordRefRe.MatchString(transactionRef) {
		return nil, fmt.Errorf("%sthe transaction reference does not match the contract", prefix)
	}
	if correlationID == "" {
		return nil, errors.New(prefix + "a correlation id is required")
	}
	base := func(s Source) layer.Observation {
		return layer.Observation{TenantID: scope.TenantID, CorrelationID: correlationID, Source: s.ID, SourceRecordID: transactionRef, ReadBy: r.ReadBy,
			AuthorityClass: authorityClass(s), ResourceScope: s.ResourceKind + ":" + transactionRef, PrincipalScope: scope.PrincipalID, Sensitivity: s.Sensitivity,
			Src: layer.Source{Authority: s.Authority, SourceLimit: s.Limit}, DataSource: r.DataSource, Synthetic: r.Synthetic}
	}
	var items []layer.Item
	obs, caseIDs, noCases := r.caseList(ctx, scope, transactionRef, base(r.Lists.Primary))
	item, err := r.Rec.Record(ctx, obs)
	if err != nil {
		return items, fmt.Errorf("%srecord: %w", prefix, err)
	}
	items = append(items, item)
	if len(caseIDs) == 0 {
		if noCases {
			return items, nil
		}
		item, err = r.Rec.Record(ctx, r.malformed(base(r.Lists.Dependent), sourceread.Provenance{})) // no provenance: no bytes were received for this list
		if err != nil {
			return items, fmt.Errorf("%srecord: %w", prefix, err)
		}
		return append(items, item), nil
	}
	item, err = r.Rec.Record(ctx, r.complaintList(ctx, scope, caseIDs, base(r.Lists.Dependent)))
	if err != nil {
		return items, fmt.Errorf("%srecord: %w", prefix, err)
	}
	return append(items, item), nil
}

// pageSound is what every page must satisfy: its marker agrees with its cursor (complete has none, incomplete has one) and its provenance can back an item.
func (r *Reader) pageProvenance(p sourceread.Provenance) sourceread.Provenance {
	p.DataSource, p.Synthetic = r.DataSource, r.Synthetic
	return p
}

func parseInstant(s string) (time.Time, bool) {
	t, err := time.Parse(time.RFC3339, s) // a zone is required: an instant, not a wall clock
	return t, err == nil
}

// sized refuses a payload over the configured limit: it is marshalled once, exactly as the Builder will seal it.
func (r *Reader) sized(payload map[string]any) bool {
	raw, err := json.Marshal(payload)
	return err == nil && len(raw) <= r.MaxPayloadBytes
}

// caseList reads and records-ready the primary list. It returns the keys of its records only when the list is usable and marked complete and has at least one record; noCases is true
// only for a usable list marked complete with no record in it (the source answered: there are none).
func (r *Reader) caseList(ctx context.Context, scope sourceread.Scope, ref string, o layer.Observation) (obs layer.Observation, ids []string, noCases bool) {
	cctx, cancel := r.call(ctx)
	defer cancel()
	got, err := r.Reads.Read(cctx, scope, sourceread.Target{Source: r.Lists.Primary.ID, ResourceKind: r.Lists.Primary.ResourceKind}, ref)
	if err != nil {
		return r.failed(o, err), nil, false
	}
	prov := r.pageProvenance(got.Provenance)
	if got.Unavailable {
		return r.unavailable(o, prov), nil, false
	}
	if got.Malformed {
		return r.malformed(o, prov), nil, false
	}
	var latest time.Time
	for _, row := range got.Rows {
		at, ok := instantOf(row, "created_at")
		if !ok {
			return r.malformed(o, prov), nil, false
		}
		latest = laterOf(latest, at)
	}
	payload := map[string]any{"items": got.Rows, "complete": got.Complete}
	if got.Rows == nil {
		payload["items"] = []any{}
	}
	if !r.sized(payload) {
		return r.malformed(o, prov), nil, false
	}
	if latest.IsZero() {
		latest = r.Clock.Now()
	}
	o = r.answered(o, prov, latest, got.Complete, payload) // an empty list marked complete is "none"; any other unfinished list is UNKNOWN
	if o.Read.Class != layer.ReadOK || !got.Complete {
		return o, nil, false
	}
	return o, got.Keys, got.Empty
}

// instantOf reads one text instant out of a row the connector layer normalised.
func instantOf(row any, key string) (time.Time, bool) {
	m, ok := row.(map[string]any)
	if !ok {
		return time.Time{}, false
	}
	s, ok := m[key].(string)
	if !ok {
		return time.Time{}, false
	}
	return parseInstant(s)
}

// complaintList reads the dependent list of each primary record (one read per record, in key order) and merges them into one list that is complete only if every read was.
func (r *Reader) complaintList(ctx context.Context, scope sourceread.Scope, caseIDs []string, o layer.Observation) layer.Observation {
	rows := []any{}
	complete := true
	var latest time.Time
	var hashes []string
	for _, caseID := range caseIDs {
		cctx, cancel := r.call(ctx)
		got, err := r.Reads.Read(cctx, scope, sourceread.Target{Source: r.Lists.Dependent.ID, ResourceKind: r.Lists.Dependent.ResourceKind}, caseID)
		cancel()
		if err != nil {
			return r.failed(o, err)
		}
		hashes = append(hashes, got.Provenance.RawHash)
		prov := r.pageProvenance(got.Provenance)
		if got.Unavailable {
			return r.unavailable(o, prov)
		}
		if got.Malformed {
			return r.malformed(o, prov)
		}
		for _, row := range got.Rows {
			started, ok1 := instantOf(row, "clock_started_at")
			logged, ok2 := instantOf(row, "logged_at")
			if !ok1 || !ok2 {
				return r.malformed(o, prov)
			}
			latest = laterOf(latest, started, logged)
			rows = append(rows, row)
		}
		complete = complete && got.Complete
	}
	// One page's hash is the hash of the bytes received; several are combined into one digest of their hashes, in key order, so the item names every page it was made from.
	rawHash := hashes[0]
	if len(hashes) > 1 {
		sum := sha256.Sum256([]byte(strings.Join(hashes, "\n")))
		rawHash = "sha256:" + hex.EncodeToString(sum[:])
	}
	prov := r.pageProvenance(sourceread.Provenance{RawHash: rawHash})
	payload := map[string]any{"items": rows, "complete": complete}
	if !r.sized(payload) {
		return r.malformed(o, prov)
	}
	if latest.IsZero() {
		latest = r.Clock.Now()
	}
	return r.answered(o, prov, latest, complete, payload)
}

func laterOf(a time.Time, others ...time.Time) time.Time {
	for _, t := range others {
		if t.After(a) {
			a = t
		}
	}
	return a
}
