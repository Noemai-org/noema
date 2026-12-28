package intentstore

import (
	"context"
	"errors"
	"fmt"
	"math"
	"regexp"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/record/chain"
)

const (
	prefix        = "intent store: "
	emitter       = "core-workflows" // what the orchestrator's login is bound to write (migration 0004)
	eventAdmitted = "INTENT_ADMITTED"
)

// ErrNotFound is returned by a Reader for an intent or an investigation that the login's tenant has no row for (and for another tenant's, which it cannot see).
var ErrNotFound = errors.New(prefix + "not found")

// Admitted is one admitted Intent Object as the store keeps it: the columns the keys use and the document as the gate admitted it.
type Admitted struct {
	TenantID      string
	IntentID      string
	Version       int
	Supersedes    string // empty for version 1
	IntentNode    string
	IntentHash    string // "sha256:" and 64 hex digits, as the gate computed it
	CorrelationID string
	JSON          []byte // the admitted document (JCS form)

	// LogicalResolutionEpoch is the epoch of the intent's resolution (A345 S1; DEBT-54 part 2, A520). The Interpreter derives it from the subject's case list and states it;
	// zero means not stated and is stored as CreationEpoch. Save refuses a negative one, one the column cannot hold, and one above CreationEpoch for an intent with no subject.
	// The readers fill it from the column.
	LogicalResolutionEpoch int
	// SubjectRef is the resolved reference of the Resource slot the pack names as the subject of the intent's node (common.v1 ResourceRef), empty when the subject is not
	// resolved or the node declares none. The readers fill it from the column (NULL reads as empty).
	SubjectRef string
}

// CreationEpoch is the logical resolution epoch of an admitted intent whose subject has no closed case, and of every intent that has no subject (A345 S1, A520).
const CreationEpoch = 1

// Ref names a stored intent's Record event.
type Ref struct {
	EventID string
	Seq     int64
	Hash    string
}

var (
	actorRe  = regexp.MustCompile(`^[a-z]+:[A-Za-z0-9][A-Za-z0-9_.-]{0,63}$`)
	intentRe = regexp.MustCompile(`^int_[0-9A-Za-z_]{2,64}$`)
	hashRe   = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)
	// subjectRe is common.v1 ResourceRef, the shape migration 0037's CHECK holds the column to.
	subjectRe = regexp.MustCompile(`^[a-z][a-z0-9]*\.[a-z][a-z0-9_]*:[A-Za-z0-9_.-]{1,64}$`)
	corrRe    = regexp.MustCompile(`^corr_[0-9A-Za-z]{2,32}$`)
)

// Store saves admitted intents. Its Pool must log in as the tenant's own orchestrator login: the database, not this code, binds the row and the Record event to the
// tenant and to that power's emitter (migrations 0004, 0026).
type Store struct {
	Pool     *pgxpool.Pool
	Appender *chain.Appender
	Timeout  time.Duration // from configuration; each save has its own deadline
}

// Save appends INTENT_ADMITTED and stores the row in one transaction, the event first (REQ-AUD-001, EC-E16). actor is the principal the intent belongs to, "<kind>:<id>"
// from the authenticated session. An error means neither the event nor the row stands.
func (s *Store) Save(ctx context.Context, actor string, a Admitted) (Ref, error) {
	return s.save(ctx, actor, a, nil, nil)
}

func (s *Store) save(ctx context.Context, actor string, a Admitted, ans *Answered, res *resumed) (Ref, error) {
	if s == nil || s.Pool == nil || s.Appender == nil || s.Timeout <= 0 {
		return Ref{}, errors.New(prefix + "the store needs a pool, an appender and a positive timeout")
	}
	switch {
	case !actorRe.MatchString(actor):
		return Ref{}, errors.New(prefix + "the actor is not <kind>:<id>")
	case !chain.ValidTenantID(a.TenantID):
		return Ref{}, errors.New(prefix + "the tenant id is not valid")
	case a.LogicalResolutionEpoch < 0 || a.LogicalResolutionEpoch > math.MaxInt32:
		return Ref{}, errors.New(prefix + "the logical resolution epoch is not a positive integer the column can hold")
	case a.SubjectRef != "" && !subjectRe.MatchString(a.SubjectRef):
		return Ref{}, errors.New(prefix + "the subject reference is off its shape")
	case a.SubjectRef == "" && a.LogicalResolutionEpoch > CreationEpoch:
		return Ref{}, errors.New(prefix + "a logical resolution epoch above 1 needs a subject")
	case !intentRe.MatchString(a.IntentID) || a.Version < 1 || !hashRe.MatchString(a.IntentHash) || !corrRe.MatchString(a.CorrelationID) || a.IntentNode == "":
		return Ref{}, errors.New(prefix + "the admitted intent is incomplete")
	}
	if err := verify(a); err != nil {
		return Ref{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, s.Timeout)
	defer cancel()
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return Ref{}, fmt.Errorf("%sbegin: %w", prefix, err)
	}
	fail := func(err error) (Ref, error) {
		rb, stop := context.WithTimeout(context.WithoutCancel(ctx), s.Timeout)
		defer stop()
		_ = tx.Rollback(rb)
		return Ref{}, err
	}
	if ans != nil {
		if ans.Resumed { // before the answer: the answer's event is the one directly before the admission (AnsweredBy)
			if _, err := s.Appender.Append(ctx, tx, resumedEvent(actor, a, resumed{intentID: a.IntentID, version: a.Version - 1})); err != nil {
				return fail(err)
			}
		}
		if _, err := s.Appender.Append(ctx, tx, chain.Event{TenantID: a.TenantID, CorrelationID: a.CorrelationID, WrittenBy: emitter, Actor: actor, EventType: eventAnswered,
			ObjectRef: ans.ClarificationID, Payload: map[string]any{"clarification_id": ans.ClarificationID}}); err != nil {
			return fail(err)
		}
		if ans.StateVersion > 0 {
			if err := stillAt(ctx, tx, a.TenantID, a.CorrelationID, ans.StateVersion); err != nil {
				return fail(err)
			}
		}
	}
	if res != nil {
		if _, err := s.Appender.Append(ctx, tx, resumedEvent(actor, a, *res)); err != nil {
			return fail(err)
		}
	}
	st, err := s.Appender.Append(ctx, tx, chain.Event{TenantID: a.TenantID, CorrelationID: a.CorrelationID, WrittenBy: emitter, Actor: actor, EventType: eventAdmitted,
		ObjectRef: a.IntentID, Payload: map[string]any{"intent_node": a.IntentNode, "intent_id": a.IntentID, "version": a.Version, "intent_hash": a.IntentHash}})
	if err != nil {
		return fail(err)
	}
	var sup any
	if a.Supersedes != "" {
		sup = a.Supersedes
	}
	epoch := a.LogicalResolutionEpoch
	if epoch == 0 {
		epoch = CreationEpoch
	}
	var subject any
	if a.SubjectRef != "" {
		subject = a.SubjectRef
	}
	if _, err := tx.Exec(ctx, `INSERT INTO admitted_intent (tenant_id, intent_id, version, supersedes, intent_node, intent_hash, correlation_id, json, logical_resolution_epoch, subject_ref)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8::jsonb, $9, $10)`, a.TenantID, a.IntentID, a.Version, sup, a.IntentNode, a.IntentHash, a.CorrelationID, string(a.JSON), epoch, subject); err != nil {
		var pe *pgconn.PgError
		if ans != nil && errors.As(err, &pe) && pe.Code == "23505" { // another answer made this version first
			return fail(ErrMoved)
		}
		return fail(fmt.Errorf("%sinsert: %w", prefix, err))
	}
	if err := tx.Commit(ctx); err != nil {
		return Ref{}, fmt.Errorf("%scommit: %w", prefix, err)
	}
	return Ref{EventID: st.EventID, Seq: st.Seq, Hash: st.Hash}, nil
}

// Answered is what an answer to a clarification adds to a save: the clarification it answers (A795 item 3, interim, relayed; A563, A743).
type Answered struct {
	ClarificationID string // `clr_<id>`, common.v1 ClarificationId
	// StateVersion, when above zero, is the version of the investigation's row the answer was accepted at: if the investigation has moved since, for a message or a lapse, nothing is saved (ErrMoved).
	StateVersion int64
	// Resumed says that the person answered in another session than the investigation's own: INVESTIGATION_RESUMED is appended first, in the same transaction (US-11, REQ-AMB-006).
	Resumed bool
}

// ErrMoved is an answer whose investigation moved between its reading and its saving. Neither the events nor the row stand.
var ErrMoved = errors.New(prefix + "the investigation moved before the answer was saved")

// stillAt says whether the investigation is at the version, inside the save's transaction. It is asked after the first append, which holds the tenant's Record head: every move appends too, so none can
// come between this read and the commit.
func stillAt(ctx context.Context, tx pgx.Tx, tenantID, correlationID string, version int64) error {
	var at int64
	if err := tx.QueryRow(ctx, `SELECT state_version FROM investigation WHERE tenant_id = $1 AND correlation_id = $2`, tenantID, correlationID).Scan(&at); err != nil {
		return fmt.Errorf("%sread the investigation: %w", prefix, err)
	}
	if at != version {
		return ErrMoved
	}
	return nil
}

const eventAnswered = "CLARIFICATION_ANSWERED"

// clarificationRe is common.v1 ClarificationId.
var clarificationRe = regexp.MustCompile(`^clr_[0-9A-Za-z]{2,32}$`)

// SaveAnswering is Save for the intent version an answered clarification makes (A795 item 3): it appends CLARIFICATION_ANSWERED, then INTENT_ADMITTED, and stores the row, in one
// transaction. The Record comes first; if any append or the row fails, none of the three stands. The answer's event carries the clarification's id and nothing of what the person
// said (AGENT-13); its actor is the same session principal as the admission's.
func (s *Store) SaveAnswering(ctx context.Context, actor string, a Admitted, ans Answered) (Ref, error) {
	if !clarificationRe.MatchString(ans.ClarificationID) {
		return Ref{}, errors.New(prefix + "the answer names no clarification")
	}
	if ans.Resumed && a.Version < 2 {
		return Ref{}, errors.New(prefix + "an answer resumes a version that is there")
	}
	return s.save(ctx, actor, a, &ans, nil)
}

const eventResumed = "INVESTIGATION_RESUMED"

// resumed is the investigation a follow-up resumes: the intent id and the version before the one saved.
type resumed struct {
	intentID string
	version  int
}

func resumedEvent(actor string, a Admitted, r resumed) chain.Event {
	return chain.Event{TenantID: a.TenantID, CorrelationID: a.CorrelationID, WrittenBy: emitter, Actor: actor, EventType: eventResumed, ObjectRef: r.intentID,
		Payload: map[string]any{"prior_intent_id": r.intentID, "prior_version": r.version}}
}

// SaveResuming is Save for the intent version a follow-up makes (A816, interim, relayed; REQ-INP-004, REQ-AUD-001; EC-E16): it appends INVESTIGATION_RESUMED, then INTENT_ADMITTED, and stores the
// row, in one transaction, as SaveAnswering does for an answer. The Record comes first; if any append or the row fails, none of the three stands. The resume names the investigation by the intent
// id and the version before the saved one, both taken from the saved version itself (it must be version 2 or more and `supersedes` must be `<intent id>@<version - 1>`), so the event cannot
// disagree with the row; it carries nothing of the request (AGENT-13). A version that is not a follow-up is refused before anything is written.
func (s *Store) SaveResuming(ctx context.Context, actor string, a Admitted) (Ref, error) {
	if a.Version < 2 || a.Supersedes != fmt.Sprintf("%s@%d", a.IntentID, a.Version-1) {
		return Ref{}, errors.New(prefix + "a resume is the version after one of the same intent, linked by supersedes")
	}
	return s.save(ctx, actor, a, nil, &resumed{intentID: a.IntentID, version: a.Version - 1})
}

// Reader reads admitted intents. Its Pool is the tenant login of the reader's own power (Trust or Execution; the orchestrator can read too): the tenant is the
// login's, so another tenant's intent is not found rather than refused.
type Reader struct {
	Pool    *pgxpool.Pool
	Timeout time.Duration
}

const selectColumns = `SELECT tenant_id, intent_id, version, COALESCE(supersedes, ''), intent_node, intent_hash, correlation_id, json::text, logical_resolution_epoch, COALESCE(subject_ref, '') FROM admitted_intent`

func (r *Reader) one(ctx context.Context, where string, args ...any) (Admitted, error) {
	if r == nil || r.Pool == nil || r.Timeout <= 0 {
		return Admitted{}, errors.New(prefix + "the reader needs a pool and a positive timeout")
	}
	ctx, cancel := context.WithTimeout(ctx, r.Timeout)
	defer cancel()
	var a Admitted
	var doc string
	err := r.Pool.QueryRow(ctx, selectColumns+where, args...).Scan(&a.TenantID, &a.IntentID, &a.Version, &a.Supersedes, &a.IntentNode, &a.IntentHash, &a.CorrelationID, &doc, &a.LogicalResolutionEpoch, &a.SubjectRef)
	if errors.Is(err, pgx.ErrNoRows) {
		return Admitted{}, ErrNotFound
	}
	if err != nil {
		return Admitted{}, fmt.Errorf("%sread: %w", prefix, err)
	}
	a.JSON = []byte(doc)
	return a, nil
}

// Get reads one version of an intent.
func (r *Reader) Get(ctx context.Context, intentID string, version int) (Admitted, error) {
	return r.one(ctx, ` WHERE intent_id = $1 AND version = $2`, intentID, version)
}

// Latest reads the highest version of the investigation's intent: the hash Execution compares at E3 (noema#448, IntentSource).
func (r *Reader) Latest(ctx context.Context, correlationID string) (Admitted, error) {
	return r.one(ctx, ` WHERE correlation_id = $1 ORDER BY version DESC LIMIT 1`, correlationID)
}
