package derive_test

// UI-08 slice 4 (REQ-UI-003, REQ-TRU-017; INV-04, INV-12, AGENT-21; A1901 items 4 and 6, A1903): the one place where an approval's real state and an action's status and nine stages are worked out
// from the facts the database gave. A sent action, a state of the workflow or an HTTP 200 is never success: only a verified ACHIEVED verdict is. All data is SYNTHETIC.

import (
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/console/derive"
)

var t0 = time.Date(2026, 12, 24, 9, 0, 0, 0, time.UTC)

func at(m int) *time.Time { v := t0.Add(time.Duration(m) * time.Minute); return &v }

// REQ-TRU-017, A1901 item 4: the state of an approval, as it really is.
func TestAnApprovalStateIsTheRealStateAfterTheAnswer(t *testing.T) {
	acc := func(f derive.ApprovalFacts) derive.ApprovalFacts {
		f.Response = "ACCEPT"
		f.AnsweredAt = at(1)
		return f
	}
	for name, c := range map[string]struct {
		f    derive.ApprovalFacts
		want derive.ApprovalState
	}{
		"nobody answered":                {derive.ApprovalFacts{}, derive.AwaitingDecision},
		"expired unanswered":             {derive.ApprovalFacts{Expired: true}, derive.ApprovalExpired},
		"declined":                       {derive.ApprovalFacts{Response: "DECLINE", AnsweredAt: at(1)}, derive.Declined},
		"declined and expired":           {derive.ApprovalFacts{Response: "DECLINE", Expired: true}, derive.Declined},
		"accepted, nothing yet":          {acc(derive.ApprovalFacts{}), derive.CheckingAgain},
		"accepted, working":              {acc(derive.ApprovalFacts{InvestigationState: "EVALUATING"}), derive.CheckingAgain},
		"accepted, sent, no verdict":     {acc(derive.ApprovalFacts{Dispatched: true}), derive.Sent},
		"accepted, verified":             {acc(derive.ApprovalFacts{Dispatched: true, Verdict: "ACHIEVED"}), derive.Verified},
		"a verdict without a dispatch":   {acc(derive.ApprovalFacts{Verdict: "ACHIEVED"}), derive.Verified},
		"accepted, not achieved":         {acc(derive.ApprovalFacts{Dispatched: true, Verdict: "NOT_ACHIEVED"}), derive.NotAchieved},
		"partly achieved is not success": {acc(derive.ApprovalFacts{Dispatched: true, Verdict: "PARTIALLY_ACHIEVED"}), derive.NotAchieved},
		"unknown verdict":                {acc(derive.ApprovalFacts{Dispatched: true, Verdict: "UNKNOWN"}), derive.OutcomeUnknown},
		"a verdict word nobody knows":    {acc(derive.ApprovalFacts{Dispatched: true, Verdict: "SUCCESS"}), derive.OutcomeUnknown},
		"slot unknown":                   {acc(derive.ApprovalFacts{Dispatched: true, SlotUnknown: true}), derive.OutcomeUnknown},
		"blocked unknown":                {acc(derive.ApprovalFacts{InvestigationState: "BLOCKED_UNKNOWN"}), derive.OutcomeUnknown},
		"pending external":               {acc(derive.ApprovalFacts{Dispatched: true, Verdict: "PENDING_EXTERNAL"}), derive.Sent},
		"refused after a fresh check":    {acc(derive.ApprovalFacts{InvestigationState: "REJECTED"}), derive.RefusedChanged},
		"escalated instead":              {acc(derive.ApprovalFacts{InvestigationState: "ESCALATED"}), derive.RefusedChanged},
		"a verdict beats the state":      {acc(derive.ApprovalFacts{Dispatched: true, Verdict: "ACHIEVED", InvestigationState: "REJECTED"}), derive.Verified},
	} {
		if got := derive.ApprovalOf(c.f); got != c.want {
			t.Errorf("%s: got %s, want %s", name, got, c.want)
		}
	}
}

// AGENT-21: nothing but a verified ACHIEVED verdict makes an action resolved; open actions are never failures; an unknown outcome is its own status.
func TestAActionIsResolvedOnlyByAVerifiedAchievedVerdict(t *testing.T) {
	for name, c := range map[string]struct {
		f    derive.ActionFacts
		want derive.ActionStatus
	}{
		"verdict achieved":             {derive.ActionFacts{State: "COMPLETED", Verdict: "ACHIEVED", DispatchAt: at(2)}, derive.StatusVerifiedResolved},
		"completed with no verdict":    {derive.ActionFacts{State: "COMPLETED", DispatchAt: at(2)}, derive.StatusOutcomeUnknown},
		"completed, nothing sent":      {derive.ActionFacts{State: "COMPLETED"}, derive.StatusAnsweredNoAction},
		"verdict unknown":              {derive.ActionFacts{Verdict: "UNKNOWN", DispatchAt: at(2)}, derive.StatusOutcomeUnknown},
		"slot unknown":                 {derive.ActionFacts{State: "EXECUTING", SlotUnknownAt: at(3)}, derive.StatusOutcomeUnknown},
		"blocked unknown":              {derive.ActionFacts{State: "BLOCKED_UNKNOWN"}, derive.StatusOutcomeUnknown},
		"a word nobody knows":          {derive.ActionFacts{Verdict: "SUCCESS", State: "COMPLETED"}, derive.StatusOutcomeUnknown},
		"not achieved":                 {derive.ActionFacts{Verdict: "NOT_ACHIEVED"}, derive.StatusNotAchieved},
		"compensated is not success":   {derive.ActionFacts{Verdict: "COMPENSATED"}, derive.StatusNotAchieved},
		"pending external":             {derive.ActionFacts{Verdict: "PENDING_EXTERNAL", State: "AWAITING_EXTERNAL_OUTCOME"}, derive.StatusInProgress},
		"working":                      {derive.ActionFacts{State: "EVALUATING"}, derive.StatusInProgress},
		"waiting for an approval":      {derive.ActionFacts{State: "AWAITING_CONFIRMATION", ApprovalRequestedAt: at(1)}, derive.StatusWaitingForAPerson},
		"waiting for a clarification":  {derive.ActionFacts{State: "AWAITING_CLARIFICATION"}, derive.StatusWaitingForAPerson},
		"approval expired":             {derive.ActionFacts{State: "EXPIRED", ApprovalRequestedAt: at(1), ApprovalExpired: true}, derive.StatusExpired},
		"dormant":                      {derive.ActionFacts{State: "DORMANT"}, derive.StatusExpired},
		"declined":                     {derive.ActionFacts{State: "REJECTED", ApprovalRequestedAt: at(1), ApprovalResponse: "DECLINE"}, derive.StatusRefused},
		"refused at the gate":          {derive.ActionFacts{State: "REJECTED_AT_GATE", GateRefusedAt: at(1)}, derive.StatusRefused},
		"decision REJECT":              {derive.ActionFacts{State: "REJECTED", DecisionOutcome: "REJECT"}, derive.StatusRefused},
		"handed off":                   {derive.ActionFacts{State: "ESCALATED", DecisionOutcome: "ESCALATE", DecisionMode: "GOVERNED"}, derive.StatusHandedOff},
		"shadow would have handed off": {derive.ActionFacts{State: "ESCALATED", DecisionOutcome: "ESCALATE", DecisionMode: "SHADOW"}, derive.StatusAnsweredNoAction},
		"sent, no verdict yet":         {derive.ActionFacts{State: "AWAITING_VERIFICATION", DispatchAt: at(2)}, derive.StatusInProgress},
		// SR2 on #1904: a handed-off action is with a person; an earlier verified write never makes it "resolved"
		"handed off after an achieved write":        {derive.ActionFacts{State: "ESCALATED", DecisionOutcome: "ESCALATE", DecisionMode: "GOVERNED", Verdict: "ACHIEVED", DispatchAt: at(2)}, derive.StatusHandedOff},
		"handed off by state after an achieved one": {derive.ActionFacts{State: "ESCALATING", Verdict: "ACHIEVED", DispatchAt: at(2)}, derive.StatusHandedOff},
		// SR and SR2 on #1904 (AGENT-21, INV-04): "resolved and verified" is for an action that ended COMPLETED; an achieved verdict of the steps so far, with the action still running, is in progress
		"achieved so far, still executing":         {derive.ActionFacts{State: "EXECUTING", Verdict: "ACHIEVED", DispatchAt: at(2)}, derive.StatusInProgress},
		"achieved so far, awaiting the next check": {derive.ActionFacts{State: "AWAITING_VERIFICATION", Verdict: "ACHIEVED", DispatchAt: at(2)}, derive.StatusInProgress},
		"handed off with an unknown outcome":       {derive.ActionFacts{State: "ESCALATED", DecisionOutcome: "ESCALATE", DecisionMode: "GOVERNED", Verdict: "UNKNOWN", DispatchAt: at(2)}, derive.StatusOutcomeUnknown},
	} {
		if got := derive.StatusOf(c.f); got != c.want {
			t.Errorf("%s: got %s, want %s", name, got, c.want)
		}
	}
}

func TestAActionHasNineStagesInOrderAndNeverShowsASuccessItDoesNotHave(t *testing.T) {
	want := []string{"REQUEST", "UNDERSTANDING", "EVIDENCE", "DECISION", "APPROVAL", "GRANT", "ACTION", "OUTCOME", "PROOF"}
	full := derive.ActionFacts{State: "COMPLETED", StartedAt: at(0), UnderstoodAt: at(1), EvidenceAt: at(2), DecisionAt: at(3), DecisionOutcome: "CONFIRM", ApprovalRequestedAt: at(4), ApprovalResponse: "ACCEPT",
		ApprovalAnsweredAt: at(5), GrantAt: at(6), DispatchAt: at(7), VerdictAt: at(8), Verdict: "ACHIEVED"}
	for name, f := range map[string]derive.ActionFacts{"empty": {}, "full": full, "unknown": {State: "BLOCKED_UNKNOWN", StartedAt: at(0), DispatchAt: at(7), Verdict: "UNKNOWN", VerdictAt: at(8)}} {
		s := derive.StagesOf(f)
		if len(s) != 9 {
			t.Fatalf("%s: %d stages", name, len(s))
		}
		for i, st := range s {
			if st.Kind != want[i] {
				t.Errorf("%s: stage %d is %s, want %s", name, i, st.Kind, want[i])
			}
			if st.Text == "" || len(st.Text) > 200 || strings.ContainsAny(st.Text, "_") {
				t.Errorf("%s: stage %s text %q is empty, long or shows an internal code", name, st.Kind, st.Text)
			}
		}
	}
	s := derive.StagesOf(full)
	for i, k := range []string{"DONE", "DONE", "DONE", "DONE", "DONE", "DONE", "DONE", "DONE", "DONE"} {
		if s[i].State != k {
			t.Errorf("full: stage %s is %s, want %s", s[i].Kind, s[i].State, k)
		}
	}
	e := derive.StagesOf(derive.ActionFacts{})
	for i := 1; i < 9; i++ {
		if e[i].State == "DONE" || e[i].At != nil {
			t.Errorf("empty: stage %s says %s with a time", e[i].Kind, e[i].State)
		}
	}
	u := derive.StagesOf(derive.ActionFacts{State: "BLOCKED_UNKNOWN", DispatchAt: at(7), Verdict: "UNKNOWN", VerdictAt: at(8)})
	if u[7].State != "UNKNOWN" || u[8].State == "DONE" {
		t.Errorf("unknown outcome: outcome %s, proof %s: an unknown outcome is never done", u[7].State, u[8].State)
	}
	n := derive.StagesOf(derive.ActionFacts{State: "COMPLETED", DispatchAt: at(7), Verdict: "NOT_ACHIEVED", VerdictAt: at(8)})
	if n[7].State != "FAILED" {
		t.Errorf("not achieved: outcome %s, want FAILED", n[7].State)
	}
	d := derive.StagesOf(derive.ActionFacts{State: "REJECTED", ApprovalRequestedAt: at(4), ApprovalResponse: "DECLINE", ApprovalAnsweredAt: at(5)})
	if d[4].State != "FAILED" || d[5].State == "DONE" || d[6].State == "DONE" {
		t.Errorf("declined: approval %s grant %s action %s", d[4].State, d[5].State, d[6].State)
	}
	na := derive.StagesOf(derive.ActionFacts{State: "COMPLETED", DecisionOutcome: "ALLOW", DecisionAt: at(3)})
	if na[4].State != "NOT_APPLICABLE" {
		t.Errorf("no approval was asked for, the stage is %s, want NOT_APPLICABLE", na[4].State)
	}
}

// A1901 item 6: "Check again" is offered for an unknown outcome and for nothing else.
func TestCheckAgainIsOfferedOnlyForAnUnknownOutcome(t *testing.T) {
	for name, c := range map[string]struct {
		f    derive.ActionFacts
		want bool
	}{
		"unknown":  {derive.ActionFacts{Verdict: "UNKNOWN", DispatchAt: at(2)}, true},
		"resolved": {derive.ActionFacts{Verdict: "ACHIEVED"}, false},
		"working":  {derive.ActionFacts{State: "EVALUATING"}, false},
		"refused":  {derive.ActionFacts{State: "REJECTED"}, false},
	} {
		if got := derive.CheckAgainOffered(c.f); got != c.want {
			t.Errorf("%s: %v, want %v", name, got, c.want)
		}
	}
}

// SR2 on #1904, A2320, AGENT-21: the words of a handed-off action never say "Resolved and verified", whatever verdict an earlier write of it had.
func TestAHandedOffActionNeverReadsAsResolvedAndVerified(t *testing.T) {
	f := derive.ActionFacts{State: "ESCALATED", DecisionOutcome: "ESCALATE", DecisionMode: "GOVERNED", Verdict: "ACHIEVED", DispatchAt: at(2)}
	if got := derive.StatusWords(f); got != "Handed to a person" {
		t.Errorf("words: %q", got)
	}
	if derive.CheckAgainOffered(f) {
		t.Error("check again is offered for a handed-off action")
	}
	for _, st := range derive.StagesOf(f) {
		if st.Kind == "VERIFIED" && st.State == "DONE" {
			t.Errorf("the verification stage reads done for a handed-off action: %+v", st)
		}
	}
}
