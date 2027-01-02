package trustpg2

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
)

// clarificationIDRe is common.v1 ClarificationId: `clr_` and two to thirty-two letters or digits.
var clarificationIDRe = regexp.MustCompile(`\Aclr_[0-9A-Za-z]{2,32}\z`)

// ErrClarificationAmbiguous is returned when more than one CLARIFY Decision Record of the tenant carries the clarification id: the lookup never picks one of two.
var ErrClarificationAmbiguous = errors.New("trustpg2: more than one clarification carries the id")

// Asked is the open question a CLARIFY Decision Record asked: what the answer route needs to judge an answer (A779).
type Asked struct {
	ClarificationID string
	DecisionID      string
	CorrelationID   string
	IntentID        string
	IntentHash      string
	Slot            string
	Mode            string
	QuestionKey     string
	Round           int64
	ExpiresAt       time.Time
	// The rest is a candidate-set question's (OPTIONS or ATTRIBUTE); a SLOT question has none of it.
	CandidateSetID      string
	CandidateSetVersion int64
	Attribute           string
	Options             []AskedOption
	NoneOptionID        string
}

// AskedOption is one stored option: the id the person answers with and the masked label the person saw. It names no candidate.
type AskedOption struct{ ID, Label string }

// Clarifications reads the questions the Decision Record holds, as the Trust login of one tenant.
type Clarifications struct {
	Pool *pgxpool.Pool
}

// ByID is the question the clarification id names, for this tenant only (A779). It is a read: no event, no write. The question of another tenant (row security hides it, and the tenant
// is in the predicate too), an unknown id and a record of any outcome but CLARIFY are the same answer, not found (REQ-TRU-003). Two records that carry the id are
// ErrClarificationAmbiguous: the lookup never picks the first of two. A malformed tenant or id, no pool and a context with no deadline are ErrRequestForm. The question is read as
// stored, with no judgement of its expiry: whether it is open, and whether an answer fits it, is the answer route's to decide.
func (c Clarifications) ByID(ctx context.Context, tenantID, clarificationID string) (Asked, bool, error) {
	if !hasDeadline(ctx) || c.Pool == nil || !safeRe.MatchString(tenantID) || !clarificationIDRe.MatchString(clarificationID) {
		return Asked{}, false, ErrRequestForm
	}
	rows, err := c.Pool.Query(ctx, `SELECT decision_id, json ->> 'correlation_id', json ->> 'intent_id', intent_hash, json -> 'clarification'
		FROM decision_record WHERE tenant_id = $1 AND outcome = 'CLARIFY' AND json -> 'clarification' ->> 'clarification_id' = $2 LIMIT 2`, tenantID, clarificationID)
	if err != nil {
		return Asked{}, false, fmt.Errorf("trustpg2: read the clarification: %w", err)
	}
	defer rows.Close()
	var (
		out  Asked
		seen int
	)
	for rows.Next() {
		var raw []byte
		var correlation, intentID *string
		if err := rows.Scan(&out.DecisionID, &correlation, &intentID, &out.IntentHash, &raw); err != nil {
			return Asked{}, false, fmt.Errorf("trustpg2: read the clarification: %w", err)
		}
		if correlation != nil {
			out.CorrelationID = *correlation
		}
		if intentID != nil {
			out.IntentID = *intentID
		}
		seen++
		if seen == 1 {
			if err := out.fill(raw); err != nil {
				return Asked{}, false, err
			}
		}
	}
	if err := rows.Err(); err != nil {
		return Asked{}, false, fmt.Errorf("trustpg2: read the clarification: %w", err)
	}
	switch seen {
	case 0:
		return Asked{}, false, nil
	case 1:
		return out, true, nil
	}
	return Asked{}, false, ErrClarificationAmbiguous
}

// fill reads the clarification member as the contract has it: a document that is not exactly the contract is an error and no question. The document has no version member, and clarification.v2
// (A2224(b)) has the same members as clarification.v1 with stricter strings, so a stored question of either major decodes the same way and is read as stored (stored data is immutable; no question is
// rewritten or re-judged on read).
func (a *Asked) fill(raw []byte) error {
	var c contracts.ClarificationV1
	if err := c.UnmarshalJSON(raw); err != nil {
		return errors.New("trustpg2: the stored clarification is not the contract")
	}
	expires, err := time.Parse(time.RFC3339, string(c.ExpiresAt))
	if err != nil {
		return errors.New("trustpg2: the stored clarification has no valid expiry")
	}
	a.ClarificationID, a.Slot, a.QuestionKey, a.Round, a.ExpiresAt = string(c.ClarificationId), string(c.Slot), c.QuestionKey, c.Round, expires.UTC()
	if c.Mode != nil {
		a.Mode = string(*c.Mode)
	}
	if c.CandidateSetId != nil && c.CandidateSetVersion != nil {
		a.CandidateSetID, a.CandidateSetVersion = string(*c.CandidateSetId), int64(*c.CandidateSetVersion)
	}
	if c.Attribute != nil {
		a.Attribute = string(*c.Attribute)
	}
	if c.NoneOptionId != nil {
		a.NoneOptionID = *c.NoneOptionId
	}
	if c.Options != nil {
		for _, o := range *c.Options {
			a.Options = append(a.Options, AskedOption{ID: o.OptionId, Label: o.Label})
		}
	}
	return nil
}
