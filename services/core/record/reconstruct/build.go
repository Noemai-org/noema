package reconstruct

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Noemai-org/noema/services/core/platform/crypto"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

// rollbackTimeout bounds the cleanup of a request. The rollback must still be tried when the request's own deadline has passed,
// so it runs on a context detached from that deadline, and never without a limit: a stalled database must not hold the request
// after its answer has been decided (review of noema#107).
const rollbackTimeout = 5 * time.Second

// SchemaVersion is the version of the reconstruction body: reconstruction.v7, whose schema_version is major 7 (R36 of 2 Jan 2027), so a body says which reconstruction major it is. v7 is the major that carries
// all the events and payloads the view serves (the decision and the outage summary among them, and a disclosed reference in its masked form); an event is never dropped to keep an older major, which would lose
// evidence. The events inside carry their own record-event majors (3, 4 or 6, as the chain wrote them).
const SchemaVersion = "7.0"

// Errors Build returns. The handler maps each to one code of contracts/schemas/errors.v2.json.
var (
	// ErrIntegrity: the chain did not verify, so nothing is served (409 RECORD_INTEGRITY_FAILURE, INV-11).
	ErrIntegrity = errors.New("reconstruct: the Record chain did not verify")
	// ErrNotFound: the tenant's Record holds no event of this correlation.
	ErrNotFound = errors.New("reconstruct: no Record event for this correlation")
	// ErrUnprojectable: a verified event's object breaks the reconstruction contract; refused, never served partially.
	ErrUnprojectable = errors.New("reconstruct: a Record object cannot be served under the contract")
)

// TxBeginner is what Build needs: a pool whose connections run as record_read (migration 0003).
type TxBeginner interface {
	BeginTx(ctx context.Context, opts pgx.TxOptions) (pgx.Tx, error)
}

// Build returns the reconstruction of one correlation as canonical JSON (REQ-AUD-003). In one read-only REPEATABLE READ
// transaction it reads the tenant's whole chain once, verifies it from genesis, and builds the body from those same
// rows, so what is served is exactly what was verified. Every element comes from Record events and the payloads
// stored with them, and cites its record_event_id. The same Record gives the same bytes (INV-10, INV-21): the body
// holds nothing from the clock, the request or the chain beyond this correlation's last event. (Options.Policies adds the control references of an applied rule, from a document the chain proves.)
func Build(ctx context.Context, db TxBeginner, tenantID, correlationID string) ([]byte, error) {
	res, err := BuildWith(ctx, db, tenantID, correlationID, Options{})
	return res.Body, err
}

// Options say what the body carries beyond the view of Build. Payloads adds the contract-defined payload of each event that has one (A1110, reconstruction.v4): the handler sets it for the
// audit principal only.
type Options struct {
	Payloads bool
	// Policies are the policy documents the core holds: the control references of a rule are shown from the one the Record proves was published (PCK-06, A1958), and from no other.
	Policies []PolicyDocument
}

// Result is the body and, when payloads were asked for, the counts of what was not served: the stored members dropped because their value is not of the contract's shape, and the payloads
// omitted whole because a required member was missing or dropped. The counts carry no value (AGENT-13).
type Result struct {
	Body    []byte
	Dropped int
	Omitted int
}

// BuildWith is Build with Options. Everything Build says holds: one read-only transaction, the chain verified from genesis (the payload hash of every event with it, so a payload edited
// after it was hashed serves nothing), and the body built from those same rows.
func BuildWith(ctx context.Context, db TxBeginner, tenantID, correlationID string, opts Options) (Result, error) {
	if _, ok := ctx.Deadline(); !ok {
		return Result{}, errors.New("reconstruct: the context needs a deadline")
	}
	tx, err := db.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return Result{}, fmt.Errorf("reconstruct: begin: %w", err)
	}
	defer func() {
		rctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), rollbackTimeout)
		defer cancel()
		_ = tx.Rollback(rctx)
	}()
	rows, err := chain.ReadChain(ctx, tx)
	if err != nil {
		return Result{}, err
	}
	return buildFromRows(tenantID, correlationID, rows, opts)
}

// buildFromRows verifies the tenant's chain and builds the body of one correlation from the rows that were verified.
func buildFromRows(tenantID, correlationID string, rows []chain.Row, opts Options) (Result, error) {
	if _, err := chain.VerifyRows(tenantID, rows); err != nil {
		return Result{}, fmt.Errorf("%w: %w", ErrIntegrity, err)
	}
	var span []chain.Row
	for _, r := range rows {
		if r.CorrelationID == correlationID {
			span = append(span, r)
		}
	}
	if len(span) == 0 {
		return Result{}, ErrNotFound
	}
	docs, err := heldAsPublished(rows, opts.Policies)
	if err != nil {
		return Result{}, fmt.Errorf("reconstruct: a policy event's payload: %w", err)
	}
	res, err := assemble(tenantID, correlationID, span, docs, opts)
	if err != nil {
		var pe *errProjection
		if errors.As(err, &pe) {
			return Result{}, fmt.Errorf("%w: %w", ErrUnprojectable, err)
		}
		return Result{}, err
	}
	return res, nil
}

func decode(s string) (any, error) {
	d := json.NewDecoder(strings.NewReader(s))
	d.UseNumber()
	var v any
	if err := d.Decode(&v); err != nil {
		return nil, err
	}
	return v, nil
}

func assemble(tenantID, correlationID string, span []chain.Row, docs map[string]PolicyDocument, opts Options) (Result, error) {
	var res Result
	var payloads []any
	events := make([]stored, 0, len(span))
	contractEvents := make([]any, 0, len(span))
	timeline := make([]any, 0, len(span))
	for _, r := range span {
		b, err := decode(r.Body)
		if err != nil {
			return Result{}, fmt.Errorf("reconstruct: event %s body: %w", r.EventID, err)
		}
		body, ok := b.(map[string]any)
		if !ok {
			return Result{}, projErr("event %s body is not an object", r.EventID)
		}
		payload := map[string]any{}
		var rawPayload map[string]any // nil when the event stores none, or one that is not an object
		if r.Payload != nil {
			p, err := decode(*r.Payload)
			if err != nil {
				return Result{}, fmt.Errorf("reconstruct: event %s payload: %w", r.EventID, err)
			}
			if m, ok := p.(map[string]any); ok {
				payload, rawPayload = m, m
			}
		}
		at, _ := body["at"].(string)
		kind, _ := body["kind"].(string)
		ev := stored{id: r.EventID, eventType: r.EventType, objectRef: r.ObjectRef, writtenBy: r.WrittenBy, kind: kind, at: at, body: body, payload: payload}
		events = append(events, ev)
		// The record-event.v3 event is the hashed body plus its hash.
		full := make(map[string]any, len(body)+1)
		for k, v := range body {
			full[k] = v
		}
		full["hash"] = r.Hash
		contractEvents = append(contractEvents, full)
		if r.EventType == evPolicyEvaluated {
			// reconstruction.v5 names no POLICY_EVALUATED timeline or payload entry: its payload holds core reason codes the client must never reach (REQ-UI-001, INV-02, the Founder's
			// ruling of 27 Dec 2026, option (b)). The event stays in events, which is the chain's own record of it; the UI-facing view of it is a named follow-up (A2354).
			continue
		}
		timeline = append(timeline, map[string]any{"record_event_id": r.EventID, "at": at, "event_type": r.EventType, "text": timelineText(ev)})
		if opts.Payloads {
			if entry, ok := payloadEntry(r, rawPayload, &res); ok {
				payloads = append(payloads, entry)
			}
		}
	}
	items, err := project(events)
	if err != nil {
		return Result{}, err
	}
	if items, err = withControlRefs(items, docs); err != nil {
		return Result{}, err
	}
	bySection := map[string][]any{}
	for _, it := range items {
		bySection[it.section] = append(bySection[it.section], it.value)
	}
	sections := make([]any, 0, len(sectionOrder))
	for _, s := range sectionOrder {
		list := bySection[s]
		if list == nil {
			list = []any{}
		}
		sections = append(sections, map[string]any{"kind": s, "items": list})
	}
	// The head is this correlation's last event: its hash commits to every event before it, all of which verified, and
	// it does not move when other correlations append later, so the body is reproducible.
	last := span[len(span)-1]
	doc := map[string]any{
		"schema_version": SchemaVersion,
		"tenant_id":      tenantID,
		"correlation_id": correlationID,
		"chain":          map[string]any{"verified": true, "head_event_id": last.EventID, "head_hash": last.Hash},
		"events":         contractEvents,
		"sections":       sections,
		"timeline":       timeline,
	}
	if len(payloads) > 0 {
		doc["payloads"] = payloads // absent, never empty: the v3 parsers of the UI refuse a member they do not know
	}
	out, err := crypto.CanonicalJSON(doc)
	if err != nil {
		return Result{}, fmt.Errorf("reconstruct: canonical json: %w", err)
	}
	res.Body = out
	return res, nil
}

// payloadEntry is the entry of one event in the payloads of the body (reconstruction.v4): the payload as its contract defines it, or nothing when the type has none or the stored payload
// cannot be served. It adds what was not served to the counts of res.
func payloadEntry(r chain.Row, stored map[string]any, res *Result) (map[string]any, bool) {
	out, defined := servePayload(r.EventType, stored)
	if !defined {
		return nil, false
	}
	res.Dropped += out.dropped
	if out.omitted {
		res.Omitted++
		return nil, false
	}
	return map[string]any{"record_event_id": r.EventID, "event_type": r.EventType, "payload": out.payload}, true
}
