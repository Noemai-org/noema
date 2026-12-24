package main

import (
	"encoding/json"
	"errors"
	"log/slog"
	"maps"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/explanation"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trustpg2"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/trust/packset"
)

// compose_events_questions.go builds what the events feed words an open question with (EDG-02; A757, A1174, A1538; REQ-API-001, REQ-AMB-006; INV-12, INV-14, INV-16): the stored questions over each
// tenant's own Trust login, the same life of the options the answer route applies, and the question texts and slot types of the tenant's own verified packs in the tenant's bound locale.

var errQuestionTypes = errors.New("cmd/core: a pack's question keys cannot be read")

type eventQuestionsIn struct {
	Clock  clock.Clock
	Logins map[string]*pgxpool.Pool
	Sets   map[string]packset.Set
	// Texts reads the templates of the sets it is given (templatesFromSets); nil means no question has a text.
	Texts  func(map[string]packset.Set) (explanation.Templates, map[string][]string, error)
	Clar   clarificationsIn
	Logger *slog.Logger
}

// newEventQuestions never fails the start: a tenant whose packs give no text, locale or slot type has its questions withheld, counted and named, and nothing is worded here.
func newEventQuestions(in eventQuestionsIn) *eventQuestions {
	quiet := in.Clar
	quiet.Logger = nil // a pack with no single life is already named at the start by the answer route's own read
	q := &eventQuestions{clock: in.Clock, stored: map[string]storedQuestions{}, words: map[string]questionWords{}, optionsLife: lifetimes(quiet, optionsLifeOf), withheld: &withheldQuestions{log: in.Logger}}
	for tenant, pool := range in.Logins {
		if pool != nil {
			q.stored[tenant] = trustpg2.Clarifications{Pool: pool}
		}
	}
	maps.Copy(q.words, wordsOfTenants(in.Sets, in.Texts, in.Logger))
	return q
}

// wordsOfTenants reads each tenant's words. A tenant whose packs give none is named by the log and left out.
func wordsOfTenants(sets map[string]packset.Set, read func(map[string]packset.Set) (explanation.Templates, map[string][]string, error), logger *slog.Logger) map[string]questionWords {
	out := map[string]questionWords{}
	for tenant, set := range sets {
		w, err := questionWordsOf(tenant, set, read)
		if err != nil {
			if logger != nil {
				logger.Warn("a tenant's packs give no question text: its clarification events are withheld")
			}
			continue
		}
		out[tenant] = w
	}
	return out
}

// questionWordsOf reads one tenant's words from its own set alone, so no tenant is given the text of a pack it is not bound to.
func questionWordsOf(tenant string, set packset.Set, read func(map[string]packset.Set) (explanation.Templates, map[string][]string, error)) (questionWords, error) {
	if read == nil || set.Locale() == "" {
		return questionWords{}, explanation.ErrNoQuestion
	}
	texts, _, err := read(map[string]packset.Set{tenant: set})
	if err != nil {
		return questionWords{}, err
	}
	types, err := questionSlotTypes(set)
	if err != nil {
		return questionWords{}, err
	}
	asks, err := slotAsks(set)
	if err != nil {
		return questionWords{}, err
	}
	return questionWords{locale: set.Locale(), texts: texts, slotTypes: types, asks: asks}, nil
}

// questionSlotTypes is the type of the slot that declares each question key. A key declared by slots of two types is an error: which one a question means is not guessed.
func questionSlotTypes(set packset.Set) (map[string]contracts.IntentSlotV2SlotType, error) {
	out := map[string]contracts.IntentSlotV2SlotType{}
	for _, ref := range set.Refs() {
		raw, ok := set.Member(ref, "pack")
		if !ok {
			return nil, errQuestionTypes
		}
		var doc struct {
			Nodes []struct {
				Slots []struct {
					Type contracts.IntentSlotV2SlotType `json:"type"`
					Key  string                         `json:"question_key"`
				} `json:"slots"`
			} `json:"intent_nodes"`
		}
		if json.Unmarshal(raw, &doc) != nil {
			return nil, errQuestionTypes
		}
		for _, n := range doc.Nodes {
			for _, s := range n.Slots {
				if s.Key == "" {
					continue
				}
				if have, dup := out[s.Key]; s.Type == "" || dup && have != s.Type {
					return nil, errQuestionTypes
				}
				out[s.Key] = s.Type
			}
		}
	}
	return out, nil
}
