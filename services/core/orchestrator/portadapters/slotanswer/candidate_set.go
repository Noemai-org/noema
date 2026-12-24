package slotanswer

import (
	"context"
	"encoding/json"
	"errors"
	"sort"
	"time"

	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trustpg2"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

// ErrRecordedSet is returned when the Record does not prove the question and its candidate set: a row that is missing, held twice or not readable. It is never read as "no candidates".
var ErrRecordedSet = errors.New("slotanswer: the Record does not prove the question's candidate set")

// RecordedSet is what the Record holds of a question about candidates.
type RecordedSet struct {
	// Current is the version of the intent's latest recorded set (A803 item 2: the number of its CANDIDATES_RESOLVED events).
	Current int64
	// Offered are the candidates the question offered, in the order of its options.
	Offered []string
	AskedAt time.Time // when the question was recorded
	Lapsed  bool      // CLARIFICATION_EXPIRED was recorded for it
}

// RecordedSets implements CandidateSets over the tenant's own chain.
type RecordedSets struct{ Chain ChainRows }

// Of reads the set of the question. The clarification does not store which candidate an option stands for, so it is read from the set's own event: Trust offers the candidates at or above the floor by
// score, highest first, and then by id (intake.offerable), and gives them the options in that order.
func (r RecordedSets) Of(ctx context.Context, tenantID string, q trustpg2.Asked) (RecordedSet, error) {
	if r.Chain == nil {
		return RecordedSet{}, ErrNotBuilt
	}
	rows, err := r.Chain.Chain(ctx, tenantID)
	if err != nil {
		return RecordedSet{}, err
	}
	var out RecordedSet
	sets, asked := 0, 0
	for _, row := range rows {
		if row.CorrelationID != q.CorrelationID {
			continue
		}
		switch {
		case row.EventType == "CANDIDATES_RESOLVED":
			out.Current++
			if row.ObjectRef != q.CandidateSetID {
				continue
			}
			sets++
			if out.Current != q.CandidateSetVersion {
				return RecordedSet{}, ErrRecordedSet
			}
			if out.Offered, err = offered(row.Payload); err != nil {
				return RecordedSet{}, err
			}
		case row.EventType == "CLARIFICATION_REQUESTED" && row.ObjectRef == q.ClarificationID:
			asked++
			if out.AskedAt, err = recordedAt(row); err != nil {
				return RecordedSet{}, err
			}
		case row.EventType == "CLARIFICATION_EXPIRED" && asked > 0:
			out.Lapsed = true
		}
	}
	if sets != 1 || asked != 1 {
		return RecordedSet{}, ErrRecordedSet
	}
	return out, nil
}

// Decided says whether a DECISION_MADE of the correlation follows the admission of the version.
func (r RecordedSets) Decided(ctx context.Context, tenantID, correlationID, intentID string, version int) (bool, error) {
	if r.Chain == nil {
		return false, ErrNotBuilt
	}
	rows, err := r.Chain.Chain(ctx, tenantID)
	if err != nil {
		return false, err
	}
	admitted := false
	for _, row := range rows {
		if row.CorrelationID != correlationID {
			continue
		}
		switch {
		case row.EventType == "INTENT_ADMITTED" && row.ObjectRef == intentID && row.Payload != nil:
			var p struct {
				Version int `json:"version"`
			}
			if json.Unmarshal([]byte(*row.Payload), &p) != nil {
				return false, ErrRecordedSet
			}
			admitted = admitted || p.Version == version
		case row.EventType == "DECISION_MADE" && admitted:
			return true, nil
		}
	}
	if !admitted {
		return false, ErrRecordedSet
	}
	return false, nil
}

// offered are the ids of the candidates at or above the floor, in the order the question offered them.
func offered(payload *string) ([]string, error) {
	var p struct {
		AboveFloor int `json:"above_floor"`
		Candidates []struct {
			ID    string `json:"candidate_id"`
			Score int64  `json:"score_bp"`
		} `json:"candidates"`
	}
	if payload == nil || json.Unmarshal([]byte(*payload), &p) != nil || p.AboveFloor < 1 || p.AboveFloor > len(p.Candidates) {
		return nil, ErrRecordedSet
	}
	sort.SliceStable(p.Candidates, func(i, j int) bool {
		if p.Candidates[i].Score != p.Candidates[j].Score {
			return p.Candidates[i].Score > p.Candidates[j].Score
		}
		return p.Candidates[i].ID < p.Candidates[j].ID
	})
	out, seen := make([]string, 0, p.AboveFloor), map[string]bool{}
	for _, c := range p.Candidates[:p.AboveFloor] {
		if c.ID == "" || seen[c.ID] {
			return nil, ErrRecordedSet
		}
		seen[c.ID] = true
		out = append(out, c.ID)
	}
	return out, nil
}

// recordedAt is the time of a stored event: the `at` of its signed body.
func recordedAt(row chain.Row) (time.Time, error) {
	var b struct {
		At string `json:"at"`
	}
	if json.Unmarshal([]byte(row.Body), &b) != nil {
		return time.Time{}, ErrRecordedSet
	}
	at, err := time.Parse("2006-01-02T15:04:05.000Z", b.At)
	if err != nil {
		return time.Time{}, ErrRecordedSet
	}
	return at.UTC(), nil
}
