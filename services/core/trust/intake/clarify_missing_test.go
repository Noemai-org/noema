package intake

// A1971 (A757, A563, A1970; REQ-AMB-004, REQ-AMB-006, REQ-AMB-007, REQ-TRU-001; INV-06, INV-14, INV-16, INV-21): an unclear message gets the pack's question for the part that is missing. When the pack has
// no text to ask it with, or the question was asked the most times it may be, the message is handed off: a person never waits on a question nobody could ask them. All data is SYNTHETIC.

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/Noemai-org/noema/services/core/platform/ceilings"
	"github.com/Noemai-org/noema/services/core/trust/decide"
)

type askPack struct {
	slots  map[string]string // the key of each slot that has a question with a text
	worded map[string]bool
	keys   []string
	err    error
	args   []string
}

func (p *askPack) SlotQuestion(_ context.Context, tenantID, node, slot string) (string, error) {
	p.args = append(p.args, tenantID+"/"+node+"/"+slot)
	return p.slots[slot], p.err
}
func (p *askPack) Worded(_ context.Context, tenantID, key string) (bool, error) {
	p.args = append(p.args, tenantID+"/"+key)
	return p.worded[key], p.err
}
func (p *askPack) KeySlots(context.Context, string, string) ([]string, error) { return p.keys, p.err }

// askEval is an intent whose reference is settled and whose view the test changes: the Candidates port has nothing to search for.
func askEval(t *testing.T, p *askPack, cf *clarFacts, order []string, change func(*decide.IntentView)) (*evaluation, *clarRecorder, *f7) {
	t.Helper()
	f := newFake()
	f.candErr = ErrCandidatesNotNeeded
	v := ambiguousView()
	v.RequiredSlots["counterparty"] = decide.SlotResolved
	v.MaterialFlags = nil
	change(&v)
	e := newEval(t, v, f, nil)
	rec := &clarRecorder{res: RecordResult{DecisionID: "dec_synth0009"}}
	e.svc.Ports.Recorder, e.svc.Clarifications = rec, cf
	if p != nil {
		e.svc.Questions = p
	}
	e.intent.CorrelationID, e.intent.IntentHash, e.intent.SlotOrder = clCorr, tHash, order
	e.now, e.req.TurnID = clNow, clTurn
	return e, rec, f
}

func TestA1971AnUnclearMessageGetsThePacksQuestionForTheMissingPart(t *testing.T) {
	missing := func(slot string) func(*decide.IntentView) {
		return func(v *decide.IntentView) { v.RequiredSlots[slot] = decide.SlotAbsent }
	}
	flagged := func(flags ...string) func(*decide.IntentView) {
		return func(v *decide.IntentView) { v.MaterialFlags = flags }
	}
	for name, c := range map[string]struct {
		change  func(*decide.IntentView)
		candErr error
		asked   int
		slots   map[string]string
		want    decide.Outcome
		slot    string // the slot and the key of the question, or the reason of the handoff
		key     string
	}{
		"a required part is missing":              {change: missing("topic"), slots: map[string]string{"topic": "v.ask.topic"}, want: decide.Clarify, slot: "topic", key: "v.ask.topic"},
		"it has no question with a text":          {change: missing("topic"), want: decide.Escalate, slot: "MISSING_SLOT"},
		"it was asked the most times":             {change: missing("topic"), asked: ceilings.MaxClarificationRounds, slots: map[string]string{"topic": "v.ask.topic"}, want: decide.Escalate, slot: "ROUNDS_EXHAUSTED"},
		"the search needs a time":                 {change: missing("counterparty"), candErr: &MissingPartError{Slot: "when", Cause: errFake}, slots: map[string]string{"when": "v.ask.when"}, want: decide.Clarify, slot: "when", key: "v.ask.when"},
		"the search needs a time nobody asks for": {change: missing("counterparty"), candErr: &MissingPartError{Slot: "when", Cause: errFake}, want: decide.Escalate, slot: "MISSING_SLOT"},
		"a flag that names no part":               {change: flagged("TWO_REQUESTS"), slots: map[string]string{"topic": "v.ask.topic"}, want: decide.Escalate, slot: "MISSING_SLOT"},
		"a key slot was not heard well":           {change: flagged("KEY_SLOT_LOW_ASR_CONFIDENCE"), slots: map[string]string{"amount": "v.ask.amount", "when": "v.ask.when"}, want: decide.Clarify, slot: "when", key: "v.ask.when"},
		"not heard well and nothing to ask":       {change: flagged("KEY_SLOT_LOW_ASR_CONFIDENCE"), want: decide.Escalate, slot: "MISSING_SLOT"},
	} {
		cf := newClarFacts()
		cf.asked = c.asked
		p := &askPack{slots: c.slots, keys: []string{"when", "amount"}}
		e, rec, f := askEval(t, p, cf, []string{"amount", "counterparty", "topic"}, c.change)
		if c.candErr != nil {
			f.candErr = c.candErr
		}
		res := runT7(t, e)
		if res.Decision.Outcome() != c.want || res.DecisionID != "dec_synth0009" || len(rec.reqs) != 1 || len(res.GrantIDs) != 0 {
			t.Errorf("%s: %s %q, %d records; want a recorded %s", name, res.Decision.Outcome(), res.FailedBecause, len(rec.reqs), c.want)
			continue
		}
		if c.want == decide.Escalate {
			if codes := res.Decision.Reasons(); len(codes) != 1 || codes[0].String() != c.slot {
				t.Errorf("%s: reasons %v; want %s", name, codes, c.slot)
			}
			continue
		}
		q, nc := res.Decision.Clarification(), rec.reqs[0].Clarification
		if q == nil || nc == nil || q.Mode != decide.ModeSlot || q.QuestionKey != c.key || len(q.Options) != 0 || nc.Slot != c.slot || nc.CandidateSetID != "" || nc.Round != 1 || !slices.Contains(cf.askedArgs, t7Tenant+"/"+clCorr+"/"+c.slot) {
			t.Errorf("%s: question %+v, facts %+v, history %v; want one about %s", name, q, nc, cf.askedArgs, c.slot)
		}
	}
}

// A757: the slot the message gave a value for is the one in doubt, so it is asked about first, wherever the pack lists it; a slot the pack cannot ask about is passed over.
func TestA1971TheUnclearValueThatWasGivenIsAskedAboutFirst(t *testing.T) {
	for name, c := range map[string]struct {
		given map[string]string
		texts map[string]string
		want  string
	}{
		"the later slot was given":            {map[string]string{"when": "yesterday"}, map[string]string{"amount": "v.ask.amount", "when": "v.ask.when"}, "when"},
		"nothing was given":                   {nil, map[string]string{"amount": "v.ask.amount", "when": "v.ask.when"}, "amount"},
		"the given slot has no question text": {map[string]string{"when": "yesterday"}, map[string]string{"amount": "v.ask.amount"}, "amount"},
	} {
		e, rec, _ := askEval(t, &askPack{slots: c.texts, keys: []string{"amount", "when"}}, newClarFacts(), []string{"amount", "when"}, func(v *decide.IntentView) { v.MaterialFlags = []string{"KEY_SLOT_LOW_ASR_CONFIDENCE"} })
		e.intent.Slots = c.given
		res := runT7(t, e)
		if len(rec.reqs) != 1 || rec.reqs[0].Clarification == nil || rec.reqs[0].Clarification.Slot != c.want {
			t.Errorf("%s: %s %+v; want a question about %s", name, res.Decision.Outcome(), rec.reqs, c.want)
		}
	}
}

// A person never waits on a candidates question that has no text.
func TestA1971AQuestionAboutCandidatesWithNoTextIsAHandoff(t *testing.T) {
	for worded, want := range map[bool]decide.Outcome{true: decide.Clarify, false: decide.Escalate} {
		e, rec := clarEval(t, newClarFacts(), []string{"counterparty"})
		p := &askPack{worded: map[string]bool{}}
		for _, a := range disambiguation().AttributeOrder {
			p.worded[a.QuestionKey] = worded
		}
		p.worded[disambiguation().OptionsKey] = worded
		e.svc.Questions = p
		if res := runT7(t, e); res.Decision.Outcome() != want || len(rec.reqs) != 1 {
			t.Errorf("worded %v: %s, %d records; want %s", worded, res.Decision.Outcome(), len(rec.reqs), want)
		}
	}
}

// INV-16: a pack that cannot be read is not a pack without questions, and a failed search is not a missing part.
func TestA1971WhatCannotBeReadIsUnknownAndUnrecorded(t *testing.T) {
	topic := func(v *decide.IntentView) { v.RequiredSlots["topic"] = decide.SlotAbsent }
	e, rec, _ := askEval(t, &askPack{err: errors.New("synthetic")}, newClarFacts(), []string{"topic"}, topic)
	unknownAndUnrecorded(t, "the pack cannot be read", runT7(t, e), rec)
	e, rec, f := askEval(t, &askPack{slots: map[string]string{"topic": "v.ask.topic"}}, newClarFacts(), []string{"topic"}, topic)
	f.candErr = errFake
	unknownAndUnrecorded(t, "the search failed", runT7(t, e), rec)
	e, rec, _ = askEval(t, nil, newClarFacts(), []string{"topic"}, topic)
	unknownAndUnrecorded(t, "no pack questions composed", runT7(t, e), rec)
	e, rec = clarEval(t, newClarFacts(), []string{"counterparty"})
	e.svc.Questions = &askPack{err: errors.New("synthetic")}
	unknownAndUnrecorded(t, "the text cannot be looked up", runT7(t, e), rec)
}
