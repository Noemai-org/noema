package chain

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/Noemai-org/noema/services/core/platform/crypto"
)

// BreakKind says how a chain failed verification.
type BreakKind string

// The ways a chain can break.
const (
	BreakSeqGap      BreakKind = "SEQ_GAP"      // an event is missing or inserted
	BreakPrevHash    BreakKind = "PREV_HASH"    // an event does not extend the one before it
	BreakHash        BreakKind = "HASH"         // the stored hash is not the hash of the stored event
	BreakColumns     BreakKind = "COLUMNS"      // a projection column differs from the hashed event
	BreakPayloadHash BreakKind = "PAYLOAD_HASH" // the stored payload is not the object payload_hash commits to
	BreakSchema      BreakKind = "SCHEMA"       // the event is not a record-event.v3, v4 or v6 event (its schema_version, emitter, principal or SecurityKind is not one this verifier accepts)
)

// BreakError is the first break found. Verification stops there.
type BreakError struct {
	TenantID string
	Seq      int64
	Kind     BreakKind
	Detail   string
}

func (e *BreakError) Error() string {
	return fmt.Sprintf("record: chain break for %s at seq %d: %s (%s)", e.TenantID, e.Seq, e.Kind, e.Detail)
}

// Queryer is what Verify needs: a transaction or a pool.
type Queryer interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

// Row is one stored event exactly as record_read_chain_t returns it: the hashed body, the projection columns and the
// payload stored beside the event (migration 0003).
type Row struct {
	Seq                                                             int64
	EventID, PrevHash, Hash, WrittenBy, Actor, EventType, ObjectRef string
	PayloadHash, CorrelationID, SchemaVersion, Body                 string
	Payload                                                         *string
}

// ReadChain returns the whole chain of the tenant the connection is logged in as, in chain order, through
// record_read_chain_t, the one read path into the Record (migrations 0003 and 0004): the caller needs EXECUTE on that
// function (record_read) and no privilege on the tables, and the database takes the tenant from the login, not from the
// caller (DEBT-04).
// Run it inside a REPEATABLE READ transaction when what is verified must be what is served (REQ-AUD-003).
func ReadChain(ctx context.Context, q Queryer) ([]Row, error) {
	return readRows(ctx, q, `SELECT seq, event_id, prev_hash, hash, written_by, actor, event_type, object_ref, payload_hash,
		correlation_id, schema_version, body, payload FROM record_read_chain_t()`)
}

// readTenantChain reads one named tenant's chain straight from the Record table. It needs SELECT on record_event, which
// no power and no per-tenant login has: only the administrator and the verification login (REC-05) can run it.
func readTenantChain(ctx context.Context, q Queryer, tenantID string) ([]Row, error) {
	return readRows(ctx, q, `SELECT seq, event_id, prev_hash, hash, written_by, actor, event_type, object_ref, payload_hash,
		correlation_id, schema_version, body::text, payload::text FROM record_event WHERE tenant_id = $1 ORDER BY seq`, tenantID)
}

func readRows(ctx context.Context, q Queryer, sql string, args ...any) ([]Row, error) {
	if _, ok := ctx.Deadline(); !ok {
		return nil, errors.New(errPrefix + "the context needs a deadline")
	}
	rows, err := q.Query(ctx, sql, args...)
	if err != nil {
		return nil, fmt.Errorf("%sread chain: %w", errPrefix, err)
	}
	defer rows.Close()
	var out []Row
	for rows.Next() {
		var r Row
		if err := rows.Scan(&r.Seq, &r.EventID, &r.PrevHash, &r.Hash, &r.WrittenBy, &r.Actor, &r.EventType, &r.ObjectRef, &r.PayloadHash,
			&r.CorrelationID, &r.SchemaVersion, &r.Body, &r.Payload); err != nil {
			return nil, fmt.Errorf("%sscan: %w", errPrefix, err)
		}
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("%sread chain: %w", errPrefix, err)
	}
	return out, nil
}

// Verify recomputes every hash of a tenant's chain from genesis, in order, from the stored event bodies, and
// checks the projection columns and the stored payloads against them (REQ-AUD-001, REQ-AUD-005). It returns
// the number of events checked and a *BreakError at the first break. The chain verifier job (REC-05, REC-06) calls this
// under its own privileged login; it reads only and never repairs. Reconstruction (REC-03) uses ReadChain and VerifyRows
// under the tenant's own login instead.
func Verify(ctx context.Context, q Queryer, tenantID string) (int64, error) {
	rows, err := readTenantChain(ctx, q, tenantID)
	if err != nil {
		return 0, err
	}
	return VerifyRows(tenantID, rows)
}

// VerifyRows is Verify over rows already read with ReadChain, so a caller can verify and then serve the same rows.
func VerifyRows(tenantID string, rows []Row) (int64, error) {
	if actorsErr != nil {
		return 0, fmt.Errorf("%w: %v", ErrActorsTable, actorsErr)
	}
	prev := GenesisHash(tenantID)
	var want, checked int64 = 1, 0
	for _, r := range rows {
		brk := func(k BreakKind, d string) error {
			return &BreakError{TenantID: tenantID, Seq: r.Seq, Kind: k, Detail: d}
		}
		if r.Seq != want {
			return checked, brk(BreakSeqGap, fmt.Sprintf("expected seq %d", want))
		}
		if r.PrevHash != prev {
			return checked, brk(BreakPrevHash, "prev_hash is not the hash of the previous event")
		}
		var body map[string]any
		dec := json.NewDecoder(stringsReader(r.Body))
		dec.UseNumber()
		if err := dec.Decode(&body); err != nil {
			return checked, brk(BreakHash, "the stored body is not JSON")
		}
		// A1089, A1090: the rules of an event come from the schema_version in the signed body, and the column must equal it. A version this chain does not write
		// (v5, v2, a malformed minor) is a break, so an event cannot verify under a version it was not signed as.
		signedVersion, _ := body["schema_version"].(string)
		types, known := typesOf(signedVersion)
		if !known || r.SchemaVersion != signedVersion {
			return checked, brk(BreakSchema, "schema_version is not "+SchemaVersion+", a record-event.v4 minor or a record-event.v6 minor, or the column differs from the signed body")
		}
		if !types[r.EventType] {
			return checked, brk(BreakSchema, "the event type is not one of schema_version "+signedVersion)
		}
		if !actors.emitters[r.WrittenBy] || !validActorFor(r.Actor, r.WrittenBy, signedVersion) {
			return checked, brk(BreakSchema, "written_by or actor is not an emitter or principal of PERD v1.17 section 32.1")
		}
		for k, v := range map[string]string{"event_id": r.EventID, "prev_hash": r.PrevHash, "written_by": r.WrittenBy, "actor": r.Actor, "event_type": r.EventType,
			"object_ref": r.ObjectRef, "payload_hash": r.PayloadHash, "correlation_id": r.CorrelationID, "tenant_id": tenantID} {
			if body[k] != v {
				return checked, brk(BreakColumns, k+" differs between the column and the hashed event")
			}
		}
		if n, ok := body["seq"].(json.Number); !ok || n.String() != fmt.Sprint(r.Seq) {
			return checked, brk(BreakColumns, "seq differs between the column and the hashed event")
		}
		// A1680: the kind rule runs once every column is bound to the signed body, so it reads the event type the body signed; a tampered column is COLUMNS.
		if d := checkSignedKind(body, r.EventType, signedVersion); d != "" {
			return checked, brk(BreakSchema, d)
		}
		got, err := Hash(r.PrevHash, body)
		if err != nil {
			return checked, brk(BreakHash, err.Error())
		}
		if got != r.Hash {
			return checked, brk(BreakHash, "the stored hash is not the hash of the stored event")
		}
		if r.Payload != nil {
			var p any
			pd := json.NewDecoder(stringsReader(*r.Payload))
			pd.UseNumber()
			if err := pd.Decode(&p); err != nil {
				return checked, brk(BreakPayloadHash, "the stored payload is not JSON")
			}
			canon, err := crypto.CanonicalJSON(p)
			if err != nil {
				return checked, brk(BreakPayloadHash, "the stored payload cannot be hashed: "+err.Error())
			}
			if crypto.Hash(canon) != r.PayloadHash {
				return checked, brk(BreakPayloadHash, "the stored payload does not match payload_hash")
			}
		}
		prev = r.Hash
		want++
		checked++
	}
	return checked, nil
}

// checkSignedKind is the writer's kind rule (checkVersion, validate) read from the signed body (A1680, SR finding 1; A1089): a SECURITY_EVENT carries a kind, and it is a
// SecurityKind of the signed version (kindsOf: the three Mode 2 kinds are v6 kinds only); no other event type carries one. It returns "" when the rule holds.
func checkSignedKind(body map[string]any, eventType, signedVersion string) string {
	raw, has := body["kind"]
	if eventType != "SECURITY_EVENT" {
		if has {
			return "kind is carried by SECURITY_EVENT only"
		}
		return ""
	}
	kind, isString := raw.(string)
	if !has || !isString || !kindsOf(signedVersion)[kind] {
		return "the kind is not a SecurityKind of schema_version " + signedVersion
	}
	return ""
}

func stringsReader(s string) *strings.Reader { return strings.NewReader(s) }
