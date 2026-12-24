package portread

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/Noemai-org/noema/services/core/adapters"
	"github.com/Noemai-org/noema/services/core/evidence/layer"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/sourceread"
)

const prefix = "portread: "

var (
	recordRefRe    = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,64}$`)
	resourceKindRe = regexp.MustCompile(`^[a-z][a-z0-9]*\.[a-z][a-z0-9_]*$`)
	principalRe    = regexp.MustCompile(`^usr_[0-9A-Za-z]{2,32}$`)
	packIDRe       = regexp.MustCompile(`^[a-z][a-z0-9]*(\.[a-z][a-z0-9_]*)+$`)
	sensitivityRe  = regexp.MustCompile(`^S[0-9]_[a-z][a-z0-9_]*$`)
	readByAllowed  = map[string]bool{"TRUST": true, "OUTCOME": true, "RESOLUTION": true, "EXECUTION_REVALIDATION": true}
)

// Source is what the pack's evidence-source descriptor says about one source, handed in by the caller. Nothing here comes from adapter code (SoT 14).
type Source struct {
	ID           string          // the PackId of the evidence-source
	Fact         string          // the fact the source is authoritative or corroborating for; empty only for Authority NONE
	Authority    layer.Authority // from the descriptor
	Limit        time.Duration   // freshness_sla_seconds
	Sensitivity  string          // from the descriptor, for example S3_financial_pii
	ResourceKind string          // the pack's resource kind for the thing read, <vertical>.<kind>
	// ReadCapability is the pack's read capability this source is read through, whose circuit guards the read (CAP-01, A1548). Required when the reader has Circuits.
	ReadCapability string
}

// Sources are the sources one transaction is read from. Finality is the source of the item made from the destination's answer, with no port of its own (A1250); with none the reader records
// no such item, and the composition refuses to start without one.
type Sources struct{ Primary, Switch, Destination, Finality Source }

// Recorder is the part of layer.Builder the reader uses.
type Recorder interface {
	Record(ctx context.Context, o layer.Observation) (layer.Item, error)
}

// Versions is the optional port that gives the version token of one subject in the target's own account (A1425): the connector's read_state, asked with the read credential. The token is
// opaque to the core: it is taken as given, kept when it is non-empty text without a control character, and compared for equality only, later, by the revalidation.
type Versions interface {
	VersionToken(ctx context.Context, scope adapters.Scope, subjectRef string) (string, error)
}

// TenantVersions is the connector's version of one subject for a tenant (effectsource.Connector implements it).
type TenantVersions interface {
	VersionToken(ctx context.Context, tenant, subjectRef string) (string, error)
}

// ScopedVersions is Versions over a connector, asked as the session's tenant (INV-12).
type ScopedVersions struct{ Connector TenantVersions }

// VersionToken implements Versions.
func (v ScopedVersions) VersionToken(ctx context.Context, scope adapters.Scope, subjectRef string) (string, error) {
	if v.Connector == nil {
		return "", errors.New(prefix + "there is no connector to ask for a version")
	}
	return v.Connector.VersionToken(ctx, scope.TenantID, subjectRef)
}

// Reader reads the ports and records evidence. Every field is required, except Versions.
type Reader struct {
	Primary     adapters.Ledger
	Switch      adapters.Switch
	Destination adapters.Destination
	Sources     Sources
	Rec         Recorder
	Clock       clock.Clock
	ReadBy      string        // TRUST, OUTCOME, RESOLUTION or EXECUTION_REVALIDATION
	ReadTimeout time.Duration // the deadline of each port call; from configuration, zero refuses every read (AGENT-16)
	// DataSource and Synthetic label a read that failed and so has no provenance (for example "stand-in", true). A successful read carries the adapter's
	// own provenance label instead.
	DataSource string
	Synthetic  bool

	// The case lists (ReadCases only; ReadTransaction does not use them). Cases and CaseRecords are the stand-in's ports; CaseSources the pack's descriptors;
	// MaxPayloadBytes the size limit of one list payload, from configuration: zero refuses ReadCases (no default, AGENT-16).
	Cases       adapters.Case
	CaseRecords adapters.CaseRecords
	CaseSources CaseSources
	// SubjectKind is the resource kind a case names its subject by: a case is stored under `<kind>:<id>` (A1313), so the case lists are asked for and read under that reference. Empty: the id alone.
	SubjectKind     string
	MaxPayloadBytes int
	// Versions, when set, gives the primary payload's version token from the target itself instead of the maximum entry version (A1425). Unset, the payload is as before.
	Versions Versions

	// terminal are the statuses the pack declares terminal, once WithTerminalStatuses has set them (NextEpoch only).
	terminal         []string
	terminalDeclared bool
	// Circuits, when set, guards each read with the circuit of the source's read capability for the session's tenant (CAP-01, A1548). Unset, no circuit is consulted (the composition sets it).
	Circuits Circuits
}

func (s Source) check() error {
	switch {
	case !packIDRe.MatchString(s.ID):
		return fmt.Errorf("%ssource id %q is not a pack id", prefix, s.ID)
	case !resourceKindRe.MatchString(s.ResourceKind):
		return fmt.Errorf("%ssource %s has resource kind %q, want <vertical>.<kind>", prefix, s.ID, s.ResourceKind)
	case !sensitivityRe.MatchString(s.Sensitivity):
		return fmt.Errorf("%ssource %s has sensitivity %q", prefix, s.ID, s.Sensitivity)
	case s.Limit <= 0:
		return fmt.Errorf("%ssource %s has no positive freshness window", prefix, s.ID)
	}
	switch s.Authority {
	case layer.AuthAuthoritative, layer.AuthCorroborating:
		if s.Fact == "" {
			return fmt.Errorf("%ssource %s is authoritative or corroborating for no fact", prefix, s.ID)
		}
	case layer.AuthNone:
	default:
		return fmt.Errorf("%ssource %s has unknown authority %q", prefix, s.ID, s.Authority)
	}
	return nil
}

func (r *Reader) configured() error {
	switch {
	case r.Primary == nil || r.Switch == nil || r.Destination == nil || r.Rec == nil || r.Clock == nil:
		return errors.New(prefix + "the reader is not fully configured")
	case r.ReadTimeout <= 0:
		return errors.New(prefix + "the reader needs a positive read timeout from configuration")
	case !readByAllowed[r.ReadBy]:
		return fmt.Errorf("%sread_by %q is not allowed", prefix, r.ReadBy)
	}
	for _, s := range []Source{r.Sources.Primary, r.Sources.Switch, r.Sources.Destination} {
		if err := s.check(); err != nil {
			return err
		}
		if r.Circuits != nil && !packIDRe.MatchString(s.ReadCapability) {
			return fmt.Errorf("%ssource %s names no read capability for its circuit", prefix, s.ID)
		}
	}
	if r.Sources.Finality.ID != "" {
		return r.Sources.Finality.check()
	}
	return nil
}

// ReadTransaction reads the ledger, the switch and the destination answers for one transaction and records one evidence item for each. The scope is the
// authenticated session's tenant and principal and is passed to the ports unchanged. A port that cannot answer is not an error of this call: it becomes
// an item whose status says so (UNAVAILABLE, UNKNOWN or UNAUTHORIZED), and the other ports are still read. An error is returned only for a request or
// configuration the reader refuses before reading, and for a failure to record (the Record comes first: nothing further is read after it, EC-E16); the
// items recorded before that failure are returned with the error.
func (r *Reader) ReadTransaction(ctx context.Context, scope adapters.Scope, correlationID, transactionRef string) ([]layer.Item, error) {
	if _, ok := ctx.Deadline(); !ok {
		return nil, errors.New(prefix + "the context needs a deadline")
	}
	if err := r.configured(); err != nil {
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
	var finality layer.Observation // the destination's answer also gives the finality item (A1250)
	steps := []func() layer.Observation{
		func() layer.Observation { return r.ledger(ctx, scope, transactionRef, base(r.Sources.Primary)) },
		func() layer.Observation { return r.switchRead(ctx, scope, transactionRef, base(r.Sources.Switch)) },
		func() layer.Observation {
			var dest layer.Observation
			dest, finality = r.destination(ctx, scope, transactionRef, base(r.Sources.Destination), base(r.Sources.Finality))
			return dest
		},
	}
	var items []layer.Item
	for i, step := range steps {
		item, err := r.Rec.Record(ctx, step())
		if err != nil {
			return items, fmt.Errorf("%srecord: %w", prefix, err)
		}
		items = append(items, item)
		if i == len(steps)-1 && r.Sources.Finality.ID != "" {
			item, err = r.Rec.Record(ctx, finality)
			if err != nil {
				return items, fmt.Errorf("%srecord: %w", prefix, err)
			}
			items = append(items, item)
		}
	}
	return items, nil
}

// subjectKind is the resource kind the subject is named by: the one the case lists use, or else the primary source's.
func (r *Reader) subjectKind() string {
	if r.SubjectKind != "" {
		return r.SubjectKind
	}
	return r.Sources.Primary.ResourceKind
}

func authorityClass(s Source) string {
	switch s.Authority {
	case layer.AuthAuthoritative:
		return "AUTHORITATIVE_FOR:" + s.Fact
	case layer.AuthCorroborating:
		return "CORROBORATING_FOR:" + s.Fact
	}
	return "NONE"
}

func (r *Reader) call(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(ctx, r.ReadTimeout)
}

// failed fills in an observation for a read that returned an error: the class, and either the hash of the bytes the adapter received or an explicit no-bytes.
func (r *Reader) failed(o layer.Observation, err error) layer.Observation {
	o.Read = layer.Read{Class: layer.ClassifyError(err), ReadAt: r.Clock.Now()}
	o.RawHash, o.NoBytes = layer.BodyOf(err)
	return o
}

// unusable fills in an observation for an answer that carries no usable payload: the source said it could not answer (a server-side failure), or the
// reader cannot use what arrived (MALFORMED). The adapter's hash is kept when its provenance is well formed; otherwise the read says no bytes were received.
func (r *Reader) unusable(o layer.Observation, p adapters.Provenance, class layer.ReadClass) layer.Observation {
	o.Read = layer.Read{Class: class, ReadAt: r.Clock.Now()}
	if p.Validate() == nil {
		o.RawHash, o.DataSource, o.Synthetic = p.RawHash, p.DataSource, p.Synthetic
	} else {
		o.NoBytes = true
	}
	return o
}

// answered fills in an observation for an answer that arrived with a payload: the provenance is the adapter's, and a provenance that cannot back an item
// makes the read MALFORMED with no payload.
func (r *Reader) answered(o layer.Observation, p adapters.Provenance, effective time.Time, determinate bool, payload map[string]any) layer.Observation {
	now := r.Clock.Now()
	if err := p.Validate(); err != nil {
		o.Read = layer.Read{Class: layer.ReadMalformed, ReadAt: now}
		o.NoBytes = true
		return o
	}
	o.RawHash, o.DataSource, o.Synthetic = p.RawHash, p.DataSource, p.Synthetic
	o.EffectiveAt = effective
	o.Payload = payload
	o.Read = layer.Read{Class: layer.ReadOK, Determinate: determinate, ReadAt: now}
	return o
}

// version is the target's own token for the subject the revalidation will read (A1425). No port, no answer, an empty token or one with a control character is no token, and the read is then not
// complete, so no grant can be issued from it (INV-19). The core assumes nothing else about the token.
func (r *Reader) version(ctx context.Context, scope adapters.Scope, ref string) (string, bool) {
	if r.Versions == nil {
		return "", false
	}
	tok, err := r.Versions.VersionToken(ctx, scope, r.subjectKind()+":"+ref)
	return tok, err == nil && tok != "" && !strings.ContainsFunc(tok, unicode.IsControl)
}

func (r *Reader) ledger(ctx context.Context, scope adapters.Scope, ref string, o layer.Observation) layer.Observation {
	permit, cerr := r.circuitAllow(scope.TenantID, r.Sources.Primary)
	if cerr != nil {
		return r.failed(o, cerr)
	}
	cctx, cancel := r.call(ctx)
	defer cancel()
	token, versioned := r.version(cctx, scope, ref) // before the facts (INV-17): a change in between leaves the older token, which makes a grant stale, never the newer one, which would hide the change
	got, err := r.Primary.LedgerEntries(cctx, scope, ref)
	permit.settle(err, err == nil && got.IsUnavailable())
	switch {
	case err != nil:
		return r.failed(o, err)
	case got.IsUnavailable():
		return r.unavailable(o, got.Provenance)
	}
	entries := append([]adapters.LedgerEntry(nil), got.Entries...)
	sort.Slice(entries, func(i, j int) bool { return entries[i].EntryID < entries[j].EntryID })
	rows := make([]any, 0, len(entries))
	determinate := len(entries) > 0 // an empty ledger is an absence, never a fact (INV-19)
	var latest time.Time
	var maxVersion int64
	for i, e := range entries {
		at, perr := time.Parse(time.RFC3339, e.PostedAt)
		if perr != nil || e.Validate() != nil {
			return r.malformed(o, got.Provenance)
		}
		if at.After(latest) {
			latest = at
		}
		if i == 0 || e.Version > maxVersion {
			maxVersion = e.Version
		}
		if e.PostingStatus == adapters.PostingPending {
			determinate = false // a pending posting can still change
		}
		row := map[string]any{"entry_id": e.EntryID, "account_ref": e.AccountRef, "entry_type": string(e.EntryType), "amount_minor": e.AmountMinor,
			"currency": e.Currency, "posting_status": string(e.PostingStatus), "posted_at": e.PostedAt, "version": e.Version}
		// A1342: the original write of a failed attempt rides on its own entry, each member only when the source held it; every other row is byte-identical to before.
		for name, value := range map[string]string{"original_key": e.OriginalKey, "original_correlation": e.OriginalCorrelation, "original_capability": e.OriginalCapability, "original_target": e.OriginalTarget, "finality": adapters.KnownFinality(e.Finality)} {
			if value != "" {
				row[name] = value
			}
		}
		rows = append(rows, row)
	}
	if latest.IsZero() {
		latest = r.Clock.Now()
	}
	payload := map[string]any{"transaction_ref": ref, "entries": rows, "complete": true} // the read answered and was not unavailable (A706)
	switch {
	case r.Versions != nil:
		if versioned {
			payload["version_token"] = token
		} else {
			payload["complete"] = false
		}
	case len(entries) > 0:
		payload["version_token"] = strconv.FormatInt(maxVersion, 10) // the maximum entry version; an empty ledger has no token (A706, INV-19)
	}
	return r.answered(o, got.Provenance, latest, determinate, payload)
}

func (r *Reader) switchRead(ctx context.Context, scope adapters.Scope, ref string, o layer.Observation) layer.Observation {
	permit, cerr := r.circuitAllow(scope.TenantID, r.Sources.Switch)
	if cerr != nil {
		return r.failed(o, cerr)
	}
	cctx, cancel := r.call(ctx)
	defer cancel()
	got, err := r.Switch.SwitchStatus(cctx, scope, ref)
	permit.settle(err, err == nil && got.Unavailable)
	switch {
	case err != nil:
		return r.failed(o, err)
	case got.Unavailable:
		return r.unavailable(o, got.Provenance)
	}
	at, perr := time.Parse(time.RFC3339, got.Record.ReceivedAt)
	if perr != nil || got.Record.Validate() != nil || got.Record.TransactionRef != ref {
		return r.malformed(o, got.Provenance)
	}
	rec := got.Record
	determinate := (rec.IsTerminal || rec.SemanticStatus == adapters.SwitchTimedOut) && rec.SemanticStatus != adapters.SwitchUnknown // a success that is not terminal is not a credited transfer; a timeout is itself the observation (A1254)
	return r.answered(o, got.Provenance, at, determinate, map[string]any{"transaction_ref": ref, "switch_ref": rec.SwitchRef, "raw_code": rec.RawCode,
		"raw_code_label": rec.RawCodeLabel, "semantic_status": string(rec.SemanticStatus), "is_terminal": rec.IsTerminal, "destination_ack": rec.DestinationAck,
		"received_at": rec.ReceivedAt, "raw_payload_hash": rec.RawPayloadHash})
}

// destination reads the destination once and returns two observations from the one answer: the destination's own and the finality item's (A1250). The finality item is KNOWN only when the
// state the answer gives is terminal (the adapters' own IsTerminal, A148), and it fails exactly as the destination read does.
func (r *Reader) destination(ctx context.Context, scope adapters.Scope, ref string, o, fo layer.Observation) (dest, fin layer.Observation) {
	permit, cerr := r.circuitAllow(scope.TenantID, r.Sources.Destination)
	if cerr != nil {
		return r.failed(o, cerr), r.failed(fo, cerr)
	}
	cctx, cancel := r.call(ctx)
	defer cancel()
	got, err := r.Destination.DestinationStatus(cctx, scope, ref)
	permit.settle(err, err == nil && got.Unavailable)
	switch {
	case err != nil:
		return r.failed(o, err), r.failed(fo, err)
	case got.Unavailable:
		return r.unavailable(o, got.Provenance), r.unavailable(fo, got.Provenance)
	}
	at, perr := time.Parse(time.RFC3339, got.Status.EffectiveAt)
	if perr != nil || got.Status.Validate() != nil || got.Status.TransactionRef != ref {
		return r.malformed(o, got.Provenance), r.malformed(fo, got.Provenance)
	}
	s := got.Status
	final := s.SettlementState.IsTerminal()
	creditFinal := s.CreditState != adapters.CreditUnknown && s.CreditState != adapters.CreditPending
	payload := map[string]any{"transaction_ref": ref, "credit_state": string(s.CreditState),
		"settlement_state": string(s.SettlementState), "effective_at": s.EffectiveAt, "observed_at": s.ObservedAt}
	same := make(map[string]any, len(payload)) // the second item carries the same fields: it is the same answer
	for k, v := range payload {
		same[k] = v
	}
	return r.answered(o, got.Provenance, at, creditFinal && final, payload), r.answered(fo, got.Provenance, at, final, same)
}

func (r *Reader) unavailable(o layer.Observation, p adapters.Provenance) layer.Observation {
	return r.unusable(o, p, layer.ReadServerError)
}

// malformed is an answer the port returned but this reader cannot use (a field that does not parse, a reference for another transaction): UNKNOWN.
func (r *Reader) malformed(o layer.Observation, p adapters.Provenance) layer.Observation {
	return r.unusable(o, p, layer.ReadMalformed)
}

// observedVersions tells an observer what each version read returned, and passes the answer on unchanged (so it changes no answer and issues nothing; INV-19).
type observedVersions struct {
	inner   Versions
	observe func(tenantID, token string, err error)
}

// Observed wraps inner so that observe sees the tenant, the token and the error of every read. A nil observe returns inner.
func Observed(inner Versions, observe func(tenantID, token string, err error)) Versions {
	if observe == nil {
		return inner
	}
	return observedVersions{inner: inner, observe: observe}
}

func (o observedVersions) VersionToken(ctx context.Context, scope adapters.Scope, subjectRef string) (string, error) {
	tok, err := o.inner.VersionToken(ctx, scope, subjectRef)
	o.observe(scope.TenantID, tok, err)
	return tok, err
}

// PortScoped gives the Reader's transaction and case-list reads the generic port's Scope (EVD-07 slice 1; A1766, A1800): readseal takes sourceread.Scope and imports nothing from the
// connector layer, while this Reader stays adapter-typed until slice 2 (and its case lists until NEU-08 reports, A1800 answer 1). It copies the two members and changes nothing else.
type PortScoped struct{ Reader *Reader }

// ReadTransaction is Reader.ReadTransaction with the port's Scope.
func (p PortScoped) ReadTransaction(ctx context.Context, scope sourceread.Scope, correlationID, transactionRef string) ([]layer.Item, error) {
	return p.Reader.ReadTransaction(ctx, adapters.Scope{TenantID: scope.TenantID, PrincipalID: scope.PrincipalID}, correlationID, transactionRef)
}

// ReadCases is Reader.ReadCases with the port's Scope.
func (p PortScoped) ReadCases(ctx context.Context, scope sourceread.Scope, correlationID, transactionRef string) ([]layer.Item, error) {
	return p.Reader.ReadCases(ctx, adapters.Scope{TenantID: scope.TenantID, PrincipalID: scope.PrincipalID}, correlationID, transactionRef)
}
