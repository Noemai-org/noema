// Package dbexport produces the incident disclosure bundle of REC-15 from the Record in the database (REQ-AUD-004; INV-21, INV-11, INV-12, AGENT-13; rulings A20, A1025).
//
// It reads one tenant's chain through the tenant-bound Record read function, verifies the whole chain, then selects the exact range and cuts it down by the allowlist of record/disclosure.
//
// May import: record/chain, record/bundle, record/disclosure, pgx (the transaction type).
//
// Must never: be an HTTP route (who may request a disclosure is not decided, OD-P-159); read the Record except through record_read_chain_t; take the tenant from an argument other than
// the session; write anything.
package dbexport

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Noemai-org/noema/services/core/record/bundle"
	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/record/disclosure"
)

// rollbackTimeout bounds the cleanup of a request: the rollback runs on a context detached from the request's deadline, and never without a limit (as in record/export).
const rollbackTimeout = 5 * time.Second

// Errors the export returns. Each is a refusal: no document leaves with it. A range that is empty, inverted or outside the Record is disclosure.ErrRange, one with an event missing is
// disclosure.ErrShort.
var (
	ErrNoSession      = errors.New("dbexport: no session tenant")
	ErrNoConnection   = errors.New("dbexport: no connection to the Record")
	ErrIntegrity      = errors.New("dbexport: the Record chain did not verify")
	ErrTenantMismatch = errors.New("dbexport: the Record handle belongs to another tenant than the session")
	ErrNotVerifiable  = errors.New("dbexport: the document does not verify offline")
)

// TxBeginner is what the export needs: a pool whose connections run as the session tenant's record_read login.
type TxBeginner interface {
	BeginTx(ctx context.Context, opts pgx.TxOptions) (pgx.Tx, error)
}

// Session is what the edge's session check established (EDG-01). The tenant is never an argument of its own (INV-12).
type Session struct{ TenantID string }

// Range exports events from to to, both included, of the session tenant's Record as a disclosure document, and returns the document and its JSON.
//
// In one read-only REPEATABLE READ transaction it reads the tenant's whole chain through record_read_chain_t (the database takes the tenant from the login, ruling A20), checks the chain
// is the session tenant's, and verifies the whole chain from genesis with the Record's own chain check before anything is cut (A1025, INV-11). Only then it selects the exact range
// (disclosure.SelectRange) and cuts it down by the allowlist (disclosure.Disclose). What leaves is checked with the offline verifier of the disclosure: a document that does not verify is
// not returned. It writes nothing, not even a Record event (no event type for it is defined yet).
//
// The signatures of the events are not read: record_read_chain_t does not return them, so this export checks the chain (hashes, columns, stored payloads) and not the signatures; the
// signed attestation of core-record that A1025 asks for has no contract yet and the document carries none (disclosure.AttestationNotChecked). The document itself says so of the signatures (disclosure.SignaturesNotChecked, A1753).
func Range(ctx context.Context, db TxBeginner, s Session, from, to int64) (disclosure.Document, []byte, error) {
	if !chain.ValidTenantID(s.TenantID) {
		return disclosure.Document{}, nil, ErrNoSession
	}
	if noConnection(db) {
		return disclosure.Document{}, nil, ErrNoConnection
	}
	if _, ok := ctx.Deadline(); !ok {
		return disclosure.Document{}, nil, errors.New("dbexport: the context needs a deadline")
	}
	rows, err := readChain(ctx, db)
	if err != nil {
		return disclosure.Document{}, nil, err
	}
	if len(rows) > 0 {
		if t, err := tenantOf(rows[0]); err != nil || t != s.TenantID {
			return disclosure.Document{}, nil, fmt.Errorf("%w (%v)", ErrTenantMismatch, err)
		}
	}
	if _, err := chain.VerifyRows(s.TenantID, rows); err != nil {
		return disclosure.Document{}, nil, fmt.Errorf("%w: %w", ErrIntegrity, err)
	}
	picked, err := disclosure.SelectRange(bundleOf(s.TenantID, rows), from, to)
	if err != nil {
		return disclosure.Document{}, nil, err
	}
	doc, err := disclosure.Disclose(picked)
	if err != nil {
		return disclosure.Document{}, nil, err
	}
	out, err := json.Marshal(doc)
	if err != nil {
		return disclosure.Document{}, nil, fmt.Errorf("dbexport: encode: %w", err)
	}
	if _, err := disclosure.Verify(out); err != nil {
		return disclosure.Document{}, nil, fmt.Errorf("%w: %w", ErrNotVerifiable, err)
	}
	return doc, out, nil
}

// noConnection is true for a nil interface and for a typed nil pointer (a nil *pgxpool.Pool), either of which would panic at the first call.
func noConnection(db TxBeginner) bool {
	if db == nil {
		return true
	}
	v := reflect.ValueOf(db)
	return v.Kind() == reflect.Pointer && v.IsNil()
}

// readChain reads the whole chain of the login's tenant in one read-only snapshot and closes it.
func readChain(ctx context.Context, db TxBeginner) ([]chain.Row, error) {
	tx, err := db.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return nil, fmt.Errorf("dbexport: begin: %w", err)
	}
	defer func() {
		rctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), rollbackTimeout)
		defer cancel()
		_ = tx.Rollback(rctx)
	}()
	return chain.ReadChain(ctx, tx)
}

// tenantOf is the tenant the hashed body of an event names.
func tenantOf(r chain.Row) (string, error) {
	var b struct {
		TenantID string `json:"tenant_id"`
	}
	if err := json.Unmarshal([]byte(r.Body), &b); err != nil {
		return "", err
	}
	return b.TenantID, nil
}

// bundleOf is the chain as the REC-12 bundle document, with no signature (the read path does not return one), so that the range is selected by the same function the offline cut uses.
func bundleOf(tenantID string, rows []chain.Row) bundle.Bundle {
	b := bundle.Bundle{Format: bundle.Format, TenantID: tenantID, Events: make([]bundle.Event, len(rows))}
	for i, r := range rows {
		b.Events[i] = bundle.Event{Seq: r.Seq, EventID: r.EventID, PrevHash: r.PrevHash, Hash: r.Hash, WrittenBy: r.WrittenBy, Actor: r.Actor, EventType: r.EventType,
			ObjectRef: r.ObjectRef, PayloadHash: r.PayloadHash, CorrelationID: r.CorrelationID, SchemaVersion: r.SchemaVersion, Body: r.Body, Payload: r.Payload}
	}
	if n := len(rows); n > 0 {
		b.Head = bundle.Head{Seq: rows[n-1].Seq, Hash: rows[n-1].Hash}
	} else {
		b.Head = bundle.Head{Hash: chain.GenesisHash(tenantID)}
	}
	return b
}
