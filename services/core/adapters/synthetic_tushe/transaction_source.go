package synthetic_tushe

import (
	"context"
	"encoding/json"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/Noemai-org/noema/services/core/adapters"
	"github.com/Noemai-org/noema/services/core/platform/sourceread"
)

// TransactionSource answers the generic evidence port (EVD-07 slice 2; A1766, A1800) from this connector's three read ports. It holds everything the core no longer does: which states are final
// (A148, A1254), what each record's fields are called and which pack source each read answers. The ids are the pack's, from the composition's settings. Every field is required, except FinalityID.
type TransactionSource struct {
	Primary                                        adapters.Ledger
	Switch                                         adapters.Switch
	Destination                                    adapters.Destination
	PrimaryID, SwitchID, DestinationID, FinalityID string
}

var _ sourceread.Reader = TransactionSource{}

// Read answers one request about one transaction. A read the port could not answer is its own error, unchanged; one it answered with "unavailable" or with a record that cannot be used is a
// *sourceread.ReadError with the hash of the bytes. Final is this connector's judgement; Complete is true because each of the three ports refuses an answer that is cut.
func (s TransactionSource) Read(ctx context.Context, scope sourceread.Scope, req sourceread.Request) (sourceread.Answer, error) {
	if err := scope.Validate(); err != nil {
		return sourceread.Answer{}, err
	}
	if err := req.Validate(); err != nil {
		return sourceread.Answer{}, err
	}
	_, ref, _ := strings.Cut(req.SubjectRef, ":")
	as := adapters.Scope{TenantID: scope.TenantID, PrincipalID: scope.PrincipalID}
	switch id := req.Target.Source; {
	case id == s.PrimaryID && s.Primary != nil && len(req.Fills) == 1 && req.Fills[0] == id:
		return s.primary(ctx, as, req, ref)
	case id == s.SwitchID && s.Switch != nil && len(req.Fills) == 1 && req.Fills[0] == id:
		return s.switched(ctx, as, req, ref)
	case id == s.DestinationID && s.Destination != nil && s.destinationFills(req.Fills):
		return s.destination(ctx, as, req, ref)
	}
	return sourceread.Answer{}, &sourceread.ReadError{Failure: sourceread.FailureInvalid, RawCode: "REQUEST:SOURCE"}
}

// destinationFills says that the destination's answer can fill what is asked: the destination itself and, at most, the finality item (A1250).
func (s TransactionSource) destinationFills(fills []string) bool {
	for _, f := range fills {
		if f != s.DestinationID && (s.FinalityID == "" || f != s.FinalityID) {
			return false
		}
	}
	return true
}

// unanswered is a read whose port returned an answer with nothing usable in it. The hash is kept only when the provenance holds, so a hash is never vouched for by a broken label.
func unanswered(p adapters.Provenance, failure sourceread.ReadFailure, code string) error {
	e := &sourceread.ReadError{Failure: failure, RawCode: code}
	if p.Validate() == nil {
		e.RawHash = p.RawHash
	}
	return e
}

func observed(p adapters.Provenance, ref string, payload map[string]any, at time.Time, final map[string]bool, fills []string) (sourceread.Answer, error) {
	body, err := json.Marshal(payload)
	if err != nil {
		return sourceread.Answer{}, unanswered(p, sourceread.FailureMalformed, "PAYLOAD")
	}
	out := sourceread.Answer{Provenance: sourceread.Provenance{RawHash: p.RawHash, DataSource: p.DataSource, Synthetic: p.Synthetic}}
	for _, f := range fills {
		out.Observations = append(out.Observations, sourceread.Observation{Source: f, RecordRef: ref, EffectiveAt: at, Final: final[f], Complete: true, Payload: body})
	}
	return out, nil
}

// primary reads the ledger. An empty ledger is an absence and never a fact (INV-19), and a pending posting can still change: neither is final. The version token is the highest entry version;
// an empty ledger has none (A706).
func (s TransactionSource) primary(ctx context.Context, scope adapters.Scope, req sourceread.Request, ref string) (sourceread.Answer, error) {
	got, err := s.Primary.LedgerEntries(ctx, scope, ref)
	switch {
	case err != nil:
		return sourceread.Answer{}, err
	case got.IsUnavailable():
		return sourceread.Answer{}, unanswered(got.Provenance, sourceread.FailureUnavailable, "SOURCE_UNAVAILABLE")
	}
	entries := append([]adapters.LedgerEntry(nil), got.Entries...)
	sort.Slice(entries, func(i, j int) bool { return entries[i].EntryID < entries[j].EntryID })
	rows, final := make([]map[string]any, 0, len(entries)), len(entries) > 0
	var latest time.Time
	var version int64
	for i, e := range entries {
		at, perr := time.Parse(time.RFC3339, e.PostedAt)
		if perr != nil || e.Validate() != nil || e.TransactionRef != ref {
			return sourceread.Answer{}, unanswered(got.Provenance, sourceread.FailureMalformed, "ENTRY")
		}
		if at.After(latest) {
			latest = at
		}
		if i == 0 || e.Version > version {
			version = e.Version
		}
		final = final && e.PostingStatus != adapters.PostingPending
		rows = append(rows, entryRow(e))
	}
	payload := map[string]any{"transaction_ref": ref, "entries": rows, "complete": true} // the read answered and was not unavailable (A706)
	if len(entries) > 0 {
		payload["version_token"] = strconv.FormatInt(version, 10)
	}
	return observed(got.Provenance, req.SubjectRef, payload, latest, map[string]bool{s.PrimaryID: final}, req.Fills)
}

// entryRow is one entry as evidence holds it. The original write of a failed attempt rides on its own entry, each member only when the source held it (A1342).
func entryRow(e adapters.LedgerEntry) map[string]any {
	row := map[string]any{"entry_id": e.EntryID, "account_ref": e.AccountRef, "entry_type": string(e.EntryType), "amount_minor": e.AmountMinor,
		"currency": e.Currency, "posting_status": string(e.PostingStatus), "posted_at": e.PostedAt, "version": e.Version}
	for name, value := range map[string]string{"original_key": e.OriginalKey, "original_correlation": e.OriginalCorrelation, "original_capability": e.OriginalCapability,
		"original_target": e.OriginalTarget, "finality": adapters.KnownFinality(e.Finality)} {
		if value != "" {
			row[name] = value
		}
	}
	return row
}

// switched reads the switch. A success that is not terminal is not a credited transfer; a timeout is itself the observation (A1254).
// A record that says it is terminal and still pending contradicts itself, and is not final (INV-19).
func (s TransactionSource) switched(ctx context.Context, scope adapters.Scope, req sourceread.Request, ref string) (sourceread.Answer, error) {
	got, err := s.Switch.SwitchStatus(ctx, scope, ref)
	switch {
	case err != nil:
		return sourceread.Answer{}, err
	case got.Unavailable:
		return sourceread.Answer{}, unanswered(got.Provenance, sourceread.FailureUnavailable, "SOURCE_UNAVAILABLE")
	}
	rec := got.Record
	at, perr := time.Parse(time.RFC3339, rec.ReceivedAt)
	if perr != nil || rec.Validate() != nil || rec.TransactionRef != ref {
		return sourceread.Answer{}, unanswered(got.Provenance, sourceread.FailureMalformed, "RECORD")
	}
	final := (rec.IsTerminal || rec.SemanticStatus == adapters.SwitchTimedOut) && rec.SemanticStatus != adapters.SwitchUnknown && rec.SemanticStatus != adapters.SwitchPending
	return observed(got.Provenance, req.SubjectRef, map[string]any{"transaction_ref": ref, "switch_ref": rec.SwitchRef, "raw_code": rec.RawCode, "raw_code_label": rec.RawCodeLabel,
		"semantic_status": string(rec.SemanticStatus), "is_terminal": rec.IsTerminal, "destination_ack": rec.DestinationAck, "received_at": rec.ReceivedAt,
		"raw_payload_hash": rec.RawPayloadHash}, at, map[string]bool{s.SwitchID: final}, req.Fills)
}

// destination reads the destination once and fills one or two sources from the one answer (A1250). The destination's own item is final when both of its states are; the finality item when the
// settlement state alone is terminal (A148).
func (s TransactionSource) destination(ctx context.Context, scope adapters.Scope, req sourceread.Request, ref string) (sourceread.Answer, error) {
	got, err := s.Destination.DestinationStatus(ctx, scope, ref)
	switch {
	case err != nil:
		return sourceread.Answer{}, err
	case got.Unavailable:
		return sourceread.Answer{}, unanswered(got.Provenance, sourceread.FailureUnavailable, "SOURCE_UNAVAILABLE")
	}
	d := got.Status
	at, perr := time.Parse(time.RFC3339, d.EffectiveAt)
	if perr != nil || d.Validate() != nil || d.TransactionRef != ref {
		return sourceread.Answer{}, unanswered(got.Provenance, sourceread.FailureMalformed, "RECORD")
	}
	settled := d.SettlementState.IsTerminal()
	credited := d.CreditState != adapters.CreditUnknown && d.CreditState != adapters.CreditPending
	final := map[string]bool{s.FinalityID: settled}
	final[s.DestinationID] = settled && credited
	return observed(got.Provenance, req.SubjectRef, map[string]any{"transaction_ref": ref, "credit_state": string(d.CreditState), "settlement_state": string(d.SettlementState),
		"effective_at": d.EffectiveAt, "observed_at": d.ObservedAt}, at, final, req.Fills)
}
