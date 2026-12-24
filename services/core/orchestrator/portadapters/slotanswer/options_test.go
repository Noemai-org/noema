package slotanswer_test

// AMB-03 (REQ-AMB-005, REQ-AMB-006, US-02, PUS-01, PUS-02, EC-A14, EC-A15; INV-02, INV-06, INV-12): the answer to a question about candidates. The fakes record the order of the calls; what each real part
// does is tested over PostgreSQL in cmd/core (compose_messages_test.go). All data is SYNTHETIC.

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/slotanswer"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trustpg2"
	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/understanding"
)

var errSynthetic = errors.New("synthetic")

type optRig struct {
	*rig
	set                                             slotanswer.RecordedSet
	decided                                         bool
	ref                                             string
	ok                                              bool
	life                                            time.Duration
	setErr, decidedErr, targetErr, subjErr, lifeErr error
	choice                                          slotanswer.Choice
	savedOver                                       slotanswer.Prior
	lifeOf, settledOf                               string
}

func newOptRig(t *testing.T) *optRig {
	r := &optRig{rig: newRig(t), ref: "sim.item:TX2", ok: true, life: 10 * time.Minute}
	r.ask.Slot, r.ask.Mode, r.ask.Attribute = "transaction", "ATTRIBUTE", "day"
	r.ask.CandidateSetID, r.ask.CandidateSetVersion, r.ask.NoneOptionID = "cns_set2", 2, "opt_none"
	r.ask.Options = []trustpg2.AskedOption{{ID: "opt_1", Label: "on Monday"}, {ID: "opt_2", Label: "on Friday"}}
	r.ask.ExpiresAt = now.Add(72 * time.Hour)
	r.set = slotanswer.RecordedSet{Current: 2, Offered: []string{"cand_a", "cand_b"}, AskedAt: now.Add(-time.Minute)}
	return r
}

func (r *optRig) Of(_ context.Context, tenantID string, q trustpg2.Asked) (slotanswer.RecordedSet, error) {
	r.calls = append(r.calls, "set:"+tenantID+":"+q.ClarificationID)
	return r.set, r.setErr
}
func (r *optRig) Decided(_ context.Context, _, _, _ string, version int) (bool, error) {
	r.calls = append(r.calls, "decided:"+string(rune('0'+version)))
	return r.decided, r.decidedErr
}
func (r *optRig) TargetOf(_ context.Context, _ understanding.Session, _ string, _ int, c slotanswer.Choice) (string, bool, error) {
	r.calls = append(r.calls, "target")
	r.choice = c
	return r.ref, r.ok, r.targetErr
}
func (r *optRig) SubjectOf(_ context.Context, _ understanding.Session, node string, _ understanding.AdmittedIntent) (string, int, error) {
	r.calls = append(r.calls, "subject")
	return r.ref, 7, r.subjErr
}
func (r *optRig) SaveNext(c context.Context, s understanding.Session, p slotanswer.Prior, next understanding.AdmittedIntent, id string) error {
	r.savedOver = p
	return r.rig.SaveNext(c, s, p, next, id)
}

func (r *optRig) handler(t *testing.T) slotanswer.OptionHandler {
	return slotanswer.OptionHandler{Questions: r, Sets: r, Targets: r, Subjects: r, Intents: r, Gate: gate(t), Intake: r, Clock: r,
		OptionsLife: func(_ context.Context, tenantID, node string) (time.Duration, error) {
			r.lifeOf = tenantID + "|" + node
			return r.life, r.lifeErr
		},
		Settled: func(tenantID, node string) []string {
			r.settledOf = tenantID + "|" + node
			return nil
		}}
}

func (r *optRig) answer(t *testing.T, option string) (slotanswer.Result, error) {
	t.Helper()
	return r.handler(t).Answer(ctx(t), session, "clr_01ABC", option)
}

func TestAMB03AnOptionStandsForTheCandidateTheRecordOfferedInItsPlace(t *testing.T) {
	r := newOptRig(t)
	res, err := r.answer(t, "opt_2")
	if err != nil || res.IntentRef != "int_01J9X3@2" {
		t.Fatalf("%+v, %v", res, err)
	}
	if r.choice != (slotanswer.Choice{Slot: "transaction", Attribute: "day", CandidateID: "cand_b", Label: "on Friday"}) {
		t.Errorf("choice %+v; want the second candidate with the second label", r.choice)
	}
	if want := "question:ten_demo:clr_01ABC|latest:ten_demo:int_01J9X3|set:ten_demo:clr_01ABC|target|subject|save|reevaluate:int_01J9X3@2"; strings.Join(r.calls, "|") != want {
		t.Errorf("calls %v", r.calls)
	}
	if want := session.TenantID + "|" + r.savedOver.IntentNode; r.savedOver.IntentNode == "" || r.lifeOf != want || r.settledOf != want {
		t.Errorf("the options' life was asked for %q and the settled flags for %q; want %q, the intent's own pack (A1972)", r.lifeOf, r.settledOf, want)
	}
	if r.savedFor != "clr_01ABC" || r.savedOver.SubjectRef != "sim.item:TX2" || r.savedOver.Epoch != 7 {
		t.Errorf("saved for %q over %+v; want the new subject and its own epoch, not the old version's", r.savedFor, r.savedOver)
	}
}

// Whatever cannot be read or does not fit is an error that saves nothing, and is not told as the person's mistake.
func TestAMB03AFactThatIsMissingSavesNothing(t *testing.T) {
	for name, mut := range map[string]func(*optRig){
		"the question":               func(r *optRig) { r.askErr = errSynthetic },
		"the set":                    func(r *optRig) { r.setErr = errSynthetic },
		"the options' life":          func(r *optRig) { r.lifeErr = errSynthetic },
		"a life of zero":             func(r *optRig) { r.life = 0 },
		"the target":                 func(r *optRig) { r.targetErr = errSynthetic },
		"a target with no reference": func(r *optRig) { r.ref = "" },
		"the subject":                func(r *optRig) { r.subjErr = errSynthetic },
		"fewer candidates":           func(r *optRig) { r.set.Offered = r.set.Offered[:1] },
		"no options":                 func(r *optRig) { r.ask.Options, r.set.Offered = nil, nil },
		"a slot of another type":     func(r *optRig) { r.ask.Slot = "amount" },
		"a question with no set":     func(r *optRig) { r.ask.CandidateSetID = "" },
	} {
		r := newOptRig(t)
		mut(r)
		_, err := r.answer(t, "opt_1")
		if err == nil || errors.Is(err, slotanswer.ErrAnswerRejected) || errors.Is(err, slotanswer.ErrIncomplete) || errors.Is(err, slotanswer.ErrStaleCandidateSet) || r.called("save") || r.called("reevaluate") {
			t.Errorf("%s: %v, calls %v; want an error of the core's own and nothing saved", name, err, r.calls)
		}
	}
}

func TestAMB03WhatNoLongerStandsIsStaleAndRunsTrustOnceMoreOrNotAtAll(t *testing.T) {
	for name, c := range map[string]struct {
		mut  func(*optRig)
		runs bool
	}{
		"a lapsed question":    {func(r *optRig) { r.set.Lapsed = true }, true},
		"options at their end": {func(r *optRig) { r.set.AskedAt = now.Add(-10 * time.Minute) }, true},
		"the question's end":   {func(r *optRig) { r.ask.ExpiresAt = now }, true},
		"a changed candidate":  {func(r *optRig) { r.ok = false }, true},
		"a newer set":          {func(r *optRig) { r.set.Current = 3 }, false},
	} {
		r := newOptRig(t)
		c.mut(r)
		if _, err := r.answer(t, "opt_1"); !errors.Is(err, slotanswer.ErrStaleCandidateSet) || r.called("save") || r.called("reevaluate:int_01J9X3@1") != c.runs {
			t.Errorf("%s: %v, calls %v; want stale, nothing saved, Trust run %v", name, err, r.calls, c.runs)
		}
	}
	r := newOptRig(t)
	r.set.Lapsed, r.intErr = true, errSynthetic
	if _, err := r.answer(t, "opt_1"); !errors.Is(err, errSynthetic) || errors.Is(err, slotanswer.ErrStaleCandidateSet) {
		t.Errorf("resolution failed: %v; want its error, so the same request is sent again", err)
	}
}

func TestAMB03AnAnswerOnAnIntentThatMovedOnIsNotApplied(t *testing.T) {
	moved := func(r *optRig, by string) {
		r.ask.IntentHash, r.prior.AnsweredBy = "sha256:"+strings.Repeat("0", 64), by
	}
	for name, c := range map[string]struct {
		mut  func(*optRig)
		want error
		runs bool
	}{
		"its own answer, not decided":     {func(r *optRig) { moved(r, "clr_01ABC") }, nil, true},
		"its own answer, decided":         {func(r *optRig) { moved(r, "clr_01ABC"); r.decided = true }, slotanswer.ErrSuperseded, false},
		"its own answer, Record unread":   {func(r *optRig) { moved(r, "clr_01ABC"); r.decidedErr = errSynthetic }, errSynthetic, false},
		"another question's answer":       {func(r *optRig) { moved(r, "clr_02XYZ") }, slotanswer.ErrSuperseded, false},
		"another principal":               {func(r *optRig) { r.prior.Intent = otherPrincipal(t); r.ask.Mode = "SLOT" }, slotanswer.ErrNotFound, false},
		"a question for text":             {func(r *optRig) { r.ask.Mode = "SLOT" }, slotanswer.ErrNotOptionQuestion, false},
		"a question that is not there":    {func(r *optRig) { r.found = false }, slotanswer.ErrNotFound, false},
		"an answer saved by someone else": {func(r *optRig) { r.saveErr = slotanswer.ErrSuperseded }, slotanswer.ErrSuperseded, false},
	} {
		r := newOptRig(t)
		c.mut(r)
		if _, err := r.answer(t, "opt_1"); !errors.Is(err, c.want) || r.called("reevaluate") != c.runs || (r.called("save") && r.saveErr == nil) {
			t.Errorf("%s: %v, calls %v; want %v, Trust run %v", name, err, r.calls, c.want, c.runs)
		}
	}
}

func TestAMB03ACallThatIsNotCompleteReachesNothing(t *testing.T) {
	r := newOptRig(t)
	h := r.handler(t)
	noSets := h
	noSets.Sets = nil
	for name, call := range map[string]func() error{
		"no deadline": func() error { _, err := h.Answer(context.Background(), session, "clr_01ABC", "opt_1"); return err },
		"a part":      func() error { _, err := noSets.Answer(ctx(t), session, "clr_01ABC", "opt_1"); return err },
		"no session":  func() error { _, err := h.Answer(ctx(t), understanding.Session{}, "clr_01ABC", "opt_1"); return err },
		"a bad id":    func() error { _, err := h.Answer(ctx(t), session, "dec_1", "opt_1"); return err },
		"no option":   func() error { _, err := h.Answer(ctx(t), session, "clr_01ABC", ""); return err },
	} {
		if err := call(); !errors.Is(err, slotanswer.ErrIncomplete) || len(r.calls) != 0 {
			t.Errorf("%s: %v, calls %v", name, err, r.calls)
		}
	}
}

func setRow(seq int64, kind, object, payload string) chain.Row {
	return chain.Row{Seq: seq, EventType: kind, ObjectRef: object, CorrelationID: corr, Payload: &payload, Body: `{"at":"2026-10-01T09:49:00.000Z"}`}
}

// The Record's own events: a set of three candidates, two of them at or above the floor, stored in another order than the options'.
func setRows() []chain.Row {
	other := setRow(9, "CANDIDATES_RESOLVED", "evt_x", `{}`)
	other.CorrelationID = "corr_other"
	return []chain.Row{
		setRow(1, "CANDIDATES_RESOLVED", "cns_set1", `{"above_floor":1,"candidates":[{"candidate_id":"z","score_bp":1}]}`), other,
		setRow(2, "CANDIDATES_RESOLVED", "cns_set2", `{"above_floor":2,"candidates":[{"candidate_id":"low","score_bp":10},{"candidate_id":"b","score_bp":900},{"candidate_id":"a","score_bp":900}]}`),
		setRow(3, "DECISION_MADE", "dec_1", `{}`), setRow(4, "CLARIFICATION_REQUESTED", "clr_01ABC", `{}`),
	}
}

func TestAMB03TheRecordedSetGivesTheOptionsTheirCandidates(t *testing.T) {
	q := newOptRig(t).ask
	got, err := slotanswer.RecordedSets{Chain: &siChain{rows: setRows()}}.Of(ctx(t), "ten_demo", q)
	if err != nil || got.Current != 2 || !slices.Equal(got.Offered, []string{"a", "b"}) || got.Lapsed || !got.AskedAt.Equal(time.Date(2026, 10, 1, 9, 49, 0, 0, time.UTC)) {
		t.Fatalf("%+v, %v; want set 2 with a and b, equal scores by id", got, err)
	}
	later := append(setRows(), setRow(5, "CLARIFICATION_EXPIRED", "clr_01ABC", `{}`), setRow(6, "CANDIDATES_RESOLVED", "cns_set3", `{}`))
	if got, err = (slotanswer.RecordedSets{Chain: &siChain{rows: later}}).Of(ctx(t), "ten_demo", q); err != nil || got.Current != 3 || !got.Lapsed {
		t.Errorf("%+v, %v; want the newer set counted and the question lapsed", got, err)
	}
}

// The order ties option 1 to a candidate, so it is Trust's own (intake.offerable): the score first, the id only between equal scores. Here the best candidate has the last id of those offered, and the
// one below the floor has the first id of all: an order by id alone would offer it.
func TestAMB03TheScoreComesBeforeTheIDInTheOrderOfTheOptions(t *testing.T) {
	rows := setRows()
	payload := `{"above_floor":3,"candidates":[{"candidate_id":"a_low","score_bp":10},{"candidate_id":"b","score_bp":700},{"candidate_id":"d","score_bp":900},{"candidate_id":"c","score_bp":700}]}`
	rows[2].Payload = &payload
	got, err := slotanswer.RecordedSets{Chain: &siChain{rows: rows}}.Of(ctx(t), "ten_demo", newOptRig(t).ask)
	if err != nil || !slices.Equal(got.Offered, []string{"d", "b", "c"}) {
		t.Fatalf("%v, %v; want d, b, c: by score, then by id, and none below the floor", got.Offered, err)
	}
}

func TestAMB03ARecordThatDoesNotProveTheSetIsAnError(t *testing.T) {
	bad := func(i int, payload string) []chain.Row { r := setRows(); r[i].Payload = &payload; return r }
	noTime := setRows()
	noTime[4].Body = `{}`
	noPayload := setRows()
	noPayload[2].Payload = nil
	for name, rows := range map[string][]chain.Row{
		"empty": nil, "no question": setRows()[:4], "asked twice": append(setRows(), setRows()[4]), "no set": setRows()[4:], "the set twice": append(setRows()[2:3], setRows()[2:]...),
		"another place in the count": setRows()[1:], "no payload": noPayload, "no time": noTime, "not JSON": bad(2, `x`),
		"none above the floor": bad(2, `{"above_floor":0,"candidates":[{"candidate_id":"a"}]}`), "more than there are": bad(2, `{"above_floor":2,"candidates":[{"candidate_id":"a"}]}`),
		"one candidate twice": bad(2, `{"above_floor":2,"candidates":[{"candidate_id":"a"},{"candidate_id":"a"}]}`), "a candidate with no id": bad(2, `{"above_floor":1,"candidates":[{"candidate_id":""}]}`),
	} {
		if got, err := (slotanswer.RecordedSets{Chain: &siChain{rows: rows}}).Of(ctx(t), "ten_demo", newOptRig(t).ask); !errors.Is(err, slotanswer.ErrRecordedSet) {
			t.Errorf("%s: %+v, %v; want ErrRecordedSet", name, got, err)
		}
	}
	for name, s := range map[string]slotanswer.RecordedSets{"no chain": {}, "a failed read": {Chain: &siChain{err: errSynthetic}}} {
		if _, err := s.Of(ctx(t), "ten_demo", newOptRig(t).ask); err == nil {
			t.Errorf("%s: no error from Of", name)
		}
		if _, err := s.Decided(ctx(t), "ten_demo", corr, "int_01J9X3", 2); err == nil {
			t.Errorf("%s: no error from Decided", name)
		}
	}
}

func TestAMB03ADecisionCountsOnlyAfterTheVersionWasAdmitted(t *testing.T) {
	v2 := setRow(5, "INTENT_ADMITTED", "int_01J9X3", `{"version":2}`)
	foreign := setRow(6, "DECISION_MADE", "dec_2", `{}`)
	foreign.CorrelationID = "corr_other"
	for name, c := range map[string]struct {
		rows []chain.Row
		want bool
		err  error
	}{
		"decided before only": {append(setRows(), v2, foreign), false, nil},
		"decided after":       {append(setRows(), v2, setRow(6, "DECISION_MADE", "dec_2", `{}`)), true, nil},
		"never admitted":      {append(setRows(), setRow(5, "INTENT_ADMITTED", "int_01J9X3", `{"version":1}`), setRow(6, "DECISION_MADE", "dec_2", `{}`)), false, slotanswer.ErrRecordedSet},
	} {
		if got, err := (slotanswer.RecordedSets{Chain: &siChain{rows: c.rows}}).Decided(ctx(t), "ten_demo", corr, "int_01J9X3", 2); got != c.want || !errors.Is(err, c.err) {
			t.Errorf("%s: %v, %v; want %v, %v", name, got, err, c.want, c.err)
		}
	}
}
