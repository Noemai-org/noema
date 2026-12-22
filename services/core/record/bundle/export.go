package bundle

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Noemai-org/noema/services/core/record/chain"
)

const errPrefix = "record bundle: "

// rollbackTimeout bounds the rollback of the snapshot after the caller's context has ended.
const rollbackTimeout = 5 * time.Second

// ErrIntegrity is returned when the tenant's chain does not verify: nothing is exported from a broken chain (INV-11).
var ErrIntegrity = errors.New(errPrefix + "the chain does not verify")

// DB is the verification login's pool (record_verify): SELECT on record_event, record_chain_head and signing_key, the same grants as record/verify.
type DB interface {
	BeginTx(ctx context.Context, o pgx.TxOptions) (pgx.Tx, error)
}

// Export reads one tenant's whole Record in a single read-only REPEATABLE READ snapshot and returns the bundle and the key set as JSON. It runs the offline
// verifier over its own output, so what leaves is what verifies; a chain that does not is ErrIntegrity and nothing is returned. It needs no migration: the
// signatures are read from record_event, which record_read_chain_t does not return. The bundle has no export time, so two exports of one Record are the
// same bytes (INV-21). It appends no event.
func Export(ctx context.Context, d DB, tenantID string) (bundleJSON, keysJSON []byte, err error) {
	if !chain.ValidTenantID(tenantID) {
		return nil, nil, errors.New(errPrefix + "the tenant id is not of the tenant id shape")
	}
	if _, ok := ctx.Deadline(); !ok {
		return nil, nil, errors.New(errPrefix + "the context needs a deadline")
	}
	tx, err := d.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return nil, nil, fmt.Errorf("%sbegin: %w", errPrefix, err)
	}
	defer func() {
		rctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), rollbackTimeout)
		defer cancel()
		_ = tx.Rollback(rctx)
	}()

	b := Bundle{Format: Format, TenantID: tenantID, Events: []Event{}}
	if err := readEvents(ctx, tx, &b); err != nil {
		return nil, nil, err
	}
	var seq int64
	var hash string
	switch err := tx.QueryRow(ctx, `SELECT seq, hash FROM record_chain_head WHERE tenant_id = $1`, tenantID).Scan(&seq, &hash); {
	case errors.Is(err, pgx.ErrNoRows) && len(b.Events) == 0:
		seq, hash = 0, chain.GenesisHash(tenantID) // a tenant that has never written has neither a head row nor an event
	case errors.Is(err, pgx.ErrNoRows):
		return nil, nil, fmt.Errorf("%w: the chain head row is missing", ErrIntegrity)
	case err != nil:
		return nil, nil, fmt.Errorf("%sread head: %w", errPrefix, err)
	}
	b.Head = Head{Seq: seq, Hash: hash}

	ks, err := readKeys(ctx, tx, b.Events)
	if err != nil {
		return nil, nil, err
	}
	bj, err := json.Marshal(b)
	if err != nil {
		return nil, nil, fmt.Errorf("%sencode bundle: %w", errPrefix, err)
	}
	kj, err := json.Marshal(ks)
	if err != nil {
		return nil, nil, fmt.Errorf("%sencode keys: %w", errPrefix, err)
	}
	if _, err := Verify(bj, kj); err != nil {
		var f *Error
		if errors.As(err, &f) {
			return nil, nil, fmt.Errorf("%w: %w", ErrIntegrity, f)
		}
		return nil, nil, err
	}
	return bj, kj, nil
}

func readEvents(ctx context.Context, tx pgx.Tx, b *Bundle) error {
	rows, err := tx.Query(ctx, `SELECT seq, event_id, prev_hash, hash, written_by, actor, event_type, object_ref, payload_hash, correlation_id,
		schema_version, body::text, payload::text, sig_key_id, sig_value FROM record_event WHERE tenant_id = $1 ORDER BY seq`, b.TenantID)
	if err != nil {
		return fmt.Errorf("%sread events: %w", errPrefix, err)
	}
	defer rows.Close()
	for rows.Next() {
		var e Event
		if err := rows.Scan(&e.Seq, &e.EventID, &e.PrevHash, &e.Hash, &e.WrittenBy, &e.Actor, &e.EventType, &e.ObjectRef, &e.PayloadHash, &e.CorrelationID,
			&e.SchemaVersion, &e.Body, &e.Payload, &e.SigKeyID, &e.SigValue); err != nil {
			return fmt.Errorf("%sscan event: %w", errPrefix, err)
		}
		b.Events = append(b.Events, e)
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("%sread events: %w", errPrefix, err)
	}
	return nil
}

// readKeys returns the public keys the events name, with their state. A key the events name that is not registered is left out, so the verifier reports
// the event that names it.
func readKeys(ctx context.Context, tx pgx.Tx, events []Event) (KeySet, error) {
	seen := map[string]bool{}
	var ids []string
	for _, e := range events {
		if !seen[e.SigKeyID] {
			seen[e.SigKeyID] = true
			ids = append(ids, e.SigKeyID)
		}
	}
	sort.Strings(ids)
	ks := KeySet{Format: KeysFormat, Keys: []Key{}}
	rows, err := tx.Query(ctx, `SELECT key_id, identity, public_key, status, compromised_since FROM signing_key WHERE key_id = ANY($1) ORDER BY key_id`, ids)
	if err != nil {
		return ks, fmt.Errorf("%sread keys: %w", errPrefix, err)
	}
	defer rows.Close()
	for rows.Next() {
		var k Key
		var pub []byte
		var since *time.Time
		if err := rows.Scan(&k.KeyID, &k.Identity, &pub, &k.Status, &since); err != nil {
			return ks, fmt.Errorf("%sscan key: %w", errPrefix, err)
		}
		k.PublicKey = hex.EncodeToString(pub)
		if since != nil {
			s := since.UTC().Format(time.RFC3339Nano)
			k.CompromisedSince = &s
		}
		ks.Keys = append(ks.Keys, k)
	}
	if err := rows.Err(); err != nil {
		return ks, fmt.Errorf("%sread keys: %w", errPrefix, err)
	}
	return ks, nil
}
