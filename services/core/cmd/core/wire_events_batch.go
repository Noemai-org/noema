package main

import (
	"context"
	"errors"

	"github.com/Noemai-org/noema/services/core/edge/events"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/orchestrator/publicstage"
)

// feedStep is one thing the Record tells of an investigation, in chain order: a state change, a requested confirmation's card, a question that was asked or an answer that was given.
type feedStep struct {
	change *stateChange
	card   *contracts.SseEventV1Confirmation
	asked  *askedRow
	answer *answerRow
}

// batch gives each step its cursor and returns the events after the reader's. Of the questions only the open one is shown, and of the answers only the one that stands.
func (f *recordFeed) batch(ctx context.Context, steps []feedStep, open, standing, tenantID, corr string, after int64) (events.Batch, error) {
	var rest []events.Event
	var cursor int64
	var prev contracts.InvestigationResponseV1PublicStage
	var last *stateChange
	add := func(e events.Event) {
		if e.Cursor = cursor; cursor > after {
			rest = append(rest, e)
		}
	}
	for _, st := range steps {
		if st.card != nil {
			cursor++
			add(events.Event{Confirmation: st.card})
			continue
		}
		if st.asked != nil {
			cursor++
			if st.asked.id != open || cursor <= after {
				continue
			}
			e, ok, err := f.questions.event(ctx, tenantID, corr, st.asked)
			if err != nil {
				return events.Batch{}, err
			}
			if ok {
				add(e)
			}
			continue
		}
		if st.answer != nil {
			cursor++
			if st.answer.eventID == standing {
				add(events.Event{Answer: &contracts.SseEventV1Answer{At: st.answer.at, Answer: st.answer.answer}})
			}
			continue
		}
		c := st.change
		last = c
		stage, err := publicstage.Of(c.to)
		if err != nil {
			return events.Batch{}, errors.New("cmd/core: a recorded state has no public stage")
		}
		if stage == prev {
			continue // two internal states of one public stage are one thing to tell the end user
		}
		prev = stage
		cursor++
		add(events.Event{Progress: &contracts.SseEventV1Progress{At: contracts.CommonV1Timestamp(c.at), State: stage}})
	}
	if after > cursor {
		return events.Batch{}, events.ErrNotFound
	}
	done := last != nil && len(f.table.Exits(last.to)) == 0
	if len(rest) > f.maxBatch {
		rest, done = rest[:f.maxBatch], false
	}
	return events.Batch{Events: rest, Done: done}, nil
}
