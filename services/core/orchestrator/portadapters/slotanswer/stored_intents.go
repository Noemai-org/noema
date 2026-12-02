package slotanswer

import (
	"context"
	"errors"

	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/understanding"
	"github.com/Noemai-org/noema/services/core/understanding/intentstore"
)

// ErrSubjectChanged is returned by SaveNext when the answer changed the intent's subject: the epoch of a new subject is Evidence's to state (A345), so the adapter saves nothing.
var ErrSubjectChanged = errors.New("slotanswer: the answer changed the intent's subject")

// ErrNotBuilt is returned by the adapter until it is built.
var ErrNotBuilt = errors.New("slotanswer: the intents adapter is not built")

// IntentRows reads the highest stored version of an intent for one tenant (intentstore.Reader.LatestOf over that tenant's own login).
type IntentRows interface {
	LatestOf(ctx context.Context, tenantID, intentID string) (intentstore.Admitted, error)
}

// ChainRows reads the tenant's own chain (chain.ReadChain over its Trust login): the Record that proves which clarification created a version.
type ChainRows interface {
	Chain(ctx context.Context, tenantID string) ([]chain.Row, error)
}

// Restorer reconstitutes a stored admitted intent from its document and hash and nothing else (understanding.Gate.Restore, A827): the identity is the stored one, never the session's.
type Restorer interface {
	Restore(stored []byte, wantHash string) (understanding.AdmittedIntent, error)
}

// AnswerSaver saves the version an answer made with CLARIFICATION_ANSWERED in one transaction (intentstore.Store.SaveAnswering).
type AnswerSaver interface {
	SaveAnswering(ctx context.Context, actor string, a intentstore.Admitted, ans intentstore.Answered) (intentstore.Ref, error)
}

// StoredIntents is Intents over the intent store (A814 item 3). Actor writes the session's principal as "<kind>:<id>", as the Record carries it. Subject is optional: the subject of an admitted
// intent for the pack (understanding.SubjectOf); with it, an answer that changes the subject is refused (ErrSubjectChanged).
type StoredIntents struct {
	Rows     IntentRows
	Chain    ChainRows
	Restorer Restorer
	Saver    AnswerSaver
	Actor    func(understanding.Session) (string, error)
	Subject  func(understanding.AdmittedIntent) (string, bool)
}

// Latest reads the latest stored version of the intent for the session's tenant, restored verbatim, and the clarification whose answer created it.
func (s StoredIntents) Latest(ctx context.Context, sess understanding.Session, intentID string) (Prior, bool, error) {
	return Prior{}, false, ErrNotBuilt
}

// SaveNext saves the next version with the clarification it answers.
func (s StoredIntents) SaveNext(ctx context.Context, sess understanding.Session, prior Prior, next understanding.AdmittedIntent, clarificationID string) error {
	return ErrNotBuilt
}
