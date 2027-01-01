package chain

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/crypto"
	"github.com/Noemai-org/noema/services/core/record/payloadguard"
)

const (
	errPrefix = "record: "
	// SchemaVersion is the record-event contract version this package writes (contracts/schemas/record-event.v3.json).
	SchemaVersion = "3.0"
	hashPrefix    = "sha256:"
	genesisSalt   = "noema:genesis:"
)

// Patterns from contracts/schemas/common.v1.json and record-event.v3.json: an event that does not match them is
// refused before it reaches the database.
var (
	tenantRe      = regexp.MustCompile(`^ten_[0-9A-Za-z]{2,32}$`)
	correlationRe = regexp.MustCompile(`^corr_[0-9A-Za-z]{2,32}$`)
	objectRefRe   = regexp.MustCompile(`^[a-z]{2,6}_[0-9A-Za-z_]{2,64}$`)
	personRe      = regexp.MustCompile(`^([a-z_]+):([A-Za-z0-9][A-Za-z0-9_.-]{0,63})$`)
	eventTypeRe   = regexp.MustCompile(`^[A-Z][A-Z0-9_]*$`)
)

// Event is what a power asks the Record to hold. The Record never acts on it (INV-11).
type Event struct {
	TenantID      string
	CorrelationID string
	WrittenBy     string // the emitter: a service identity of the closed set of PERD v1.17 section 32.1, such as core-execution
	Actor         string // the principal, required: "<kind>:<id>" for a person or administrator, or WrittenBy when no authenticated person caused the event
	EventType     string // PERD 32.2
	Kind          string // SECURITY_EVENT only
	Reason        string // GRANT_VOIDED and PROVIDER_FAILOVER only
	ObjectRef     string // names an object, never a free-text claim
	// SchemaVersion is the record-event contract version the event is written with: empty for "3.0" (a type of record-event.v3) or "4.0" (a type only v4 has), or a
	// record-event.v4 minor such as "4.2" (REC-16, A1090). It is signed into the body, so it cannot be changed afterwards (A1089).
	SchemaVersion string
	// Payload is the object the event refers to or details it; its canonical hash goes into payload_hash and the
	// object itself is stored beside the event, outside the hash, so the verifier can check one against the other.
	Payload any
}

// Stored is an appended event as the chain now holds it.
type Stored struct {
	EventID  string
	Seq      int64
	PrevHash string
	Hash     string
}

// IDSource makes Record event IDs (`recev_<ULID>`, PERD 32.3).
type IDSource interface {
	ID(prefix string) (string, error)
}

// Appender appends to the per-tenant hash chain inside the caller's transaction (REQ-AUD-001): if the append
// fails, the transaction fails and the action does not happen.
type Appender struct {
	Clock clock.Clock
	IDs   IDSource
	// Signers holds one signer per emitter identity (DEC-2026-11-01 D2): the key lives outside PostgreSQL and the database verifies the signature
	// before an event is stored (REC-08). An emitter with no signer cannot append: Append fails before it touches the database.
	Signers map[string]Signer
	// Observe, when set, receives the time the database part of an Append took (OBS-06; REQ-OBS-002): from just before the chain head is locked to just after the event is inserted, read from Clock.
	// It is called once for each Append that reaches the database, on success and on failure, and never for an event refused before it. It must not block and decides nothing; a panic of it is caught and dropped:
	// a timing is diagnostic and an Append behaves the same whatever it does. Nil means no observation and no extra read of the clock.
	Observe func(elapsed time.Duration)
}

// observe hands one timing to Observe and drops a panic of it: the event is already written, or refused, and a broken diagnostic must not undo either (AGENT-21).
func (a *Appender) observe(elapsed time.Duration) {
	defer func() { _ = recover() }()
	a.Observe(elapsed)
}

// Signer signs a Record event body under the newest key of one identity. The body is the event without hash and without sig; signedJCS are the exact
// RFC 8785 bytes that were signed (without the domain tag), which the database re-reads and checks against the row.
type Signer interface {
	SignRecordEvent(ctx context.Context, body map[string]any) (keyID, sigHex string, signedJCS []byte, err error)
}

// ValidTenantID reports whether id has the shape of a tenant ID. The verification job uses it to refuse an ID before it
// reaches a query.
func ValidTenantID(id string) bool { return tenantRe.MatchString(id) }

// GenesisHash is the prev_hash of the first event of a tenant's chain: SHA-256("noema:genesis:" || tenant_id)
// (PERD 32.1), written in the contract's `sha256:` form.
func GenesisHash(tenantID string) string {
	sum := sha256.Sum256([]byte(genesisSalt + tenantID))
	return hashPrefix + hex.EncodeToString(sum[:])
}

// Append writes ev as the next event of its tenant's chain, in tx. It locks the chain head (one writer per tenant
// at a time), computes hash = SHA-256(prev_hash || JCS(event without hash)) and inserts through record_insert_t,
// which refuses an event that does not extend the head it locked. The tenant is not an argument of either function: the
// database takes it from the login the connection authenticated as (migration 0004, DEBT-04), so tx must come from a pool
// that logs in as the event's tenant, and the database refuses an event whose body names another tenant.
func (a *Appender) Append(ctx context.Context, tx pgx.Tx, ev Event) (Stored, error) {
	if _, ok := ctx.Deadline(); !ok {
		return Stored{}, errors.New(errPrefix + "the context needs a deadline")
	}
	if err := validate(ev); err != nil {
		return Stored{}, err
	}
	if err := checkVersion(ev); err != nil {
		return Stored{}, err
	}
	payloadHash, payloadJSON, err := payloadOf(ev.Payload)
	if err != nil {
		return Stored{}, err
	}
	if js, ok := payloadJSON.(string); ok {
		// A184: no payload string holds a run of more than four digits unless it is a typed ID, a timestamp or a content hash (the guard names the path, never the value).
		if err := payloadguard.CheckEvent(ev.EventType, []byte(js)); err != nil {
			return Stored{}, fmt.Errorf("%spayload: %w", errPrefix, err)
		}
	}
	id, err := a.IDs.ID("recev")
	if err != nil {
		return Stored{}, fmt.Errorf("%sevent id: %w", errPrefix, err)
	}
	at := a.Clock.Now().UTC().Truncate(time.Millisecond)

	signer, ok := a.Signers[ev.WrittenBy]
	if !ok || signer == nil {
		return Stored{}, Invalid("signer", fmt.Errorf("%sno signing key for the emitter %q: it cannot append (DEBT-03)", errPrefix, ev.WrittenBy))
	}
	if a.Observe != nil { // OBS-06: the database part only; nothing is read from the clock when no one observes
		start := a.Clock.Now()
		defer func() { a.observe(a.Clock.Now().Sub(start)) }()
	}
	var seq int64
	var prev string
	if err := tx.QueryRow(ctx, `SELECT seq, hash FROM record_lock_head_t()`).Scan(&seq, &prev); err != nil {
		return Stored{}, fmt.Errorf("%slock head: %w", errPrefix, err)
	}
	body := Body(ev, id, seq+1, prev, payloadHash, at)
	hash, err := Hash(prev, body)
	if err != nil {
		return Stored{}, err
	}
	bodyJSON, err := crypto.CanonicalJSON(body)
	if err != nil {
		return Stored{}, fmt.Errorf("%scanonical body: %w", errPrefix, err)
	}
	keyID, sig, signed, err := signer.SignRecordEvent(ctx, body)
	if err != nil {
		return Stored{}, fmt.Errorf("%ssign %s: %w", errPrefix, ev.EventType, err)
	}
	if _, err := tx.Exec(ctx, `SELECT record_insert_t($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13::jsonb, $14::jsonb, $15, $16, $17)`,
		id, seq+1, prev, hash, ev.WrittenBy, ev.EventType, ev.ObjectRef, payloadHash, ev.CorrelationID, at,
		versionOf(ev), ev.Actor, string(bodyJSON), payloadJSON, keyID, sig, signed); err != nil {
		return Stored{}, fmt.Errorf("%sinsert: %w", errPrefix, err)
	}
	return Stored{EventID: id, Seq: seq + 1, PrevHash: prev, Hash: hash}, nil
}

// Hash is SHA-256(prev_hash || JCS(event without hash)) in the contract's `sha256:` form (PERD 32.1). body must
// not contain a hash field.
func Hash(prevHash string, body map[string]any) (string, error) {
	if _, has := body["hash"]; has {
		return "", errors.New(errPrefix + "the hashed event cannot contain its own hash")
	}
	canon, err := crypto.CanonicalJSON(body)
	if err != nil {
		return "", fmt.Errorf("%scanonical event: %w", errPrefix, err)
	}
	h := sha256.New()
	h.Write([]byte(prevHash))
	h.Write(canon)
	return hashPrefix + hex.EncodeToString(h.Sum(nil)), nil
}

// Body is the event as it is hashed and stored: every field of record-event.v3.json or v4 (the version the event carries) except `hash`.
func Body(ev Event, id string, seq int64, prev, payloadHash string, at time.Time) map[string]any {
	body := map[string]any{
		"schema_version": versionOf(ev),
		"tenant_id":      ev.TenantID,
		"correlation_id": ev.CorrelationID,
		"event_id":       id,
		"seq":            seq,
		"prev_hash":      prev,
		"written_by":     ev.WrittenBy,
		"actor":          ev.Actor,
		"event_type":     ev.EventType,
		"object_ref":     ev.ObjectRef,
		"payload_hash":   payloadHash,
		"at":             at.Format("2006-01-02T15:04:05.000Z"),
	}
	if ev.Kind != "" {
		body["kind"] = ev.Kind
	}
	if ev.Reason != "" {
		body["reason"] = ev.Reason
	}
	return body
}

// PayloadHash is SHA-256 of the RFC 8785 form of the referenced object, and that JSON (PERD v1.17 section 32.1). Numbers are
// integers within 2^53-1; any other number is an error and no hash is computed. An event that refers to no object (nil) has the
// payload {} and carries its hash, and no stored payload.
func PayloadHash(p any) (hash string, canonical any, err error) { return payloadOf(p) }

func payloadOf(p any) (hash string, js any, err error) {
	if p == nil {
		h, err := crypto.HashOf(map[string]any{})
		return h, nil, err
	}
	canon, err := crypto.CanonicalJSON(p)
	if err != nil {
		return "", nil, fmt.Errorf("%spayload: %w", errPrefix, err)
	}
	return crypto.Hash(canon), string(canon), nil
}

func validate(ev Event) error {
	switch {
	case actorsErr != nil:
		return fmt.Errorf("%w: %v", ErrActorsTable, actorsErr)
	case !tenantRe.MatchString(ev.TenantID):
		return Invalid("tenant_id", fmt.Errorf("%stenant_id %q does not match the contract", errPrefix, ev.TenantID))
	case !correlationRe.MatchString(ev.CorrelationID):
		return Invalid("correlation_id", fmt.Errorf("%scorrelation_id %q does not match the contract", errPrefix, ev.CorrelationID))
	case !objectRefRe.MatchString(ev.ObjectRef):
		return Invalid("object_ref", fmt.Errorf("%sobject_ref %q does not match the contract", errPrefix, ev.ObjectRef))
	case !actors.emitters[ev.WrittenBy]:
		return Invalid("written_by", fmt.Errorf("%swritten_by %q is not an emitter (PERD v1.17 section 32.1)", errPrefix, ev.WrittenBy))
	case !eventTypeRe.MatchString(ev.EventType):
		return Invalid("event_type", fmt.Errorf("%sevent_type %q does not match the contract", errPrefix, ev.EventType))
	case ev.Actor == "":
		return Invalid("actor", errors.New(errPrefix+"actor is required"))
	case !validActor(ev.Actor, ev.WrittenBy) && !validActorFor(ev.Actor, ev.WrittenBy, SchemaVersionV6):
		return Invalid("actor", fmt.Errorf("%sactor %q is neither <kind>:<id> with a principal kind nor the emitter's own identity %q (PERD v1.17 section 32.1)", errPrefix, ev.Actor, ev.WrittenBy))
	case !eventTypesV6[ev.EventType]:
		return Invalid("event_type", fmt.Errorf("%sevent_type %q is not a Record event type (PERD 32.2)", errPrefix, ev.EventType))
	case ev.EventType == "HANDOFF_OPENED" && (ev.WrittenBy != "admin" || !strings.HasPrefix(ev.Actor, "operator:")):
		return Invalid("actor", errors.New(errPrefix+"HANDOFF_OPENED is written by admin for an authenticated operator and for nobody else (A1891, INV-12)"))
	case ev.EventType == "HOLD_DECISION_RECORDED" && (ev.WrittenBy != "admin" || !strings.HasPrefix(ev.Actor, "operator:") || ev.Actor == "operator:"):
		return Invalid("actor", errors.New(errPrefix+"HOLD_DECISION_RECORDED is written by admin for an authenticated operator and for nobody else (O9, INV-12)"))
	case ev.EventType == "CONNECTION_CHANGED" && !connectionActorOK(ev):
		return Invalid("actor", errors.New(errPrefix+"CONNECTION_CHANGED is written by the edge, for the person who signed in or as the service, and for nobody else (PGE-02, INV-12)"))
	case ev.Kind != "" && !securityKindsV6[ev.Kind]:
		return Invalid("kind", fmt.Errorf("%skind %q is not a security kind", errPrefix, ev.Kind))
	case ev.EventType == "GRANT_VOIDED" && !grantVoidReasonsV4[ev.Reason]:
		return Invalid("reason", fmt.Errorf("%sreason %q is not a grant-void reason: an unknown reason is rejected", errPrefix, ev.Reason))
	case ev.EventType == "PROVIDER_FAILOVER" && !providerFailoverReasons[ev.Reason]:
		return Invalid("reason", fmt.Errorf("%sreason %q is not a provider-failover reason", errPrefix, ev.Reason))
	case (ev.EventType == "SECURITY_EVENT") != (ev.Kind != ""):
		return Invalid("kind", errors.New(errPrefix+"kind is required on SECURITY_EVENT and only there"))
	case (ev.EventType == "GRANT_VOIDED" || ev.EventType == "PROVIDER_FAILOVER") != (ev.Reason != ""):
		return Invalid("reason", errors.New(errPrefix+"reason is required on GRANT_VOIDED and PROVIDER_FAILOVER and only there"))
	}
	return nil
}

// validActor reports whether actor is a principal PERD v1.17 section 32.1 allows for an event written by writtenBy: a person's or
// administrator's "<kind>:<id>" (kind from the closed list, id the session subject, no colon), or, when no authenticated person
// caused the event, the emitter's own service identity.
func validActor(actor, writtenBy string) bool {
	if m := personRe.FindStringSubmatch(actor); m != nil {
		return actors.principalKinds[m[1]]
	}
	return actors.emitters[writtenBy] && actor == writtenBy
}

// connectionActorOK is the rule of CONNECTION_CHANGED (PGE-02, INV-12): written by the edge, and its actor is either the edge itself (a step of the service) or the person who signed in with the
// enterprise's own sign-in, by its principal kind (the end user's stored name or the core's own), with a name. No operator, administrator or agent is ever named as the person.
func connectionActorOK(ev Event) bool {
	if ev.WrittenBy != "core-edge" {
		return false
	}
	if ev.Actor == ev.WrittenBy {
		return true
	}
	m := personRe.FindStringSubmatch(ev.Actor)
	return m != nil && KindOfStored(m[1]) == KindEndUser && m[2] != ""
}
