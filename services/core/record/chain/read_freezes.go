package chain

import "context"

// ReadFreezes returns the freeze rows recorded under one object reference and every clearing the control plane wrote, in chain order, of the tenant the connection is logged in as (migration 0079,
// DEBT-60). It is a part of the chain, so it cannot be verified by itself: a caller that must prove what it read uses ReadChain.
func ReadFreezes(ctx context.Context, q Queryer, objectRef string) ([]Row, error) {
	return readRows(ctx, q, `SELECT seq, event_id, prev_hash, hash, written_by, actor, event_type, object_ref, payload_hash,
		correlation_id, schema_version, body, payload FROM record_read_freezes_t($1)`, objectRef)
}
