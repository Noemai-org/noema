package main

// BEN-39 P6b (REQ-API-001, REQ-VER-001, REQ-VER-003, REQ-AUD-003; INV-04, INV-07, AGENT-07, AGENT-21; SYNTHETIC): what a proposal's reply says is read from the verified Record
// of its correlation, never from the investigation's row alone and never from a receipt. ALLOW never reads as done: only an ACHIEVED verdict is EFFECT_CONFIRMED,
// every other verdict and a recovery or an unknown slot is EFFECT_NOT_ESTABLISHED, and a voided grant with nothing spent is NOT_EXECUTED (proposal-reply.v1).

import (
	"slices"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

func viewRow(eventType, payload string) chain.Row {
	r := chain.Row{EventType: eventType, CorrelationID: "corr_SYNTH01"}
	if payload != "" {
		r.Payload = &payload
	}
	return r
}

// viewNow is the SYNTHETIC reading time of the view tests; viewLater is a grant expiry after it.
var (
	viewNow   = time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC)
	viewLater = viewNow.Add(time.Minute)
)

// granted is a GRANT_ISSUED row of the contract's payload, expiring at expires.
func granted(expires time.Time) chain.Row {
	return viewRow("GRANT_ISSUED", `{"grant_id":"grt_SYNTH01","decision_id":"dec_SYNTH01","capability_id":"work.cap.move_item","plan_step":1,"expires_at":"`+expires.Format(time.RFC3339)+`"}`)
}

// confirmed is a CONFIRMATION_RECEIVED row of the payload the confirmation store records (trustpg2.RecordEvents.Received).
func confirmed(accepted bool) chain.Row {
	a := "false"
	if accepted {
		a = "true"
	}
	return viewRow("CONFIRMATION_RECEIVED", `{"confirmation_request_id":"cfr_SYNTH01","confirmation_id":"cfe_SYNTH01","accepted":`+a+`}`)
}

func decided(outcome string, codes ...string) chain.Row {
	q := `"` + "NO_PERMITTING_RULE" + `"`
	if len(codes) > 0 {
		q = ""
		for i, c := range codes {
			if i > 0 {
				q += ","
			}
			q += `"` + c + `"`
		}
	}
	return viewRow("DECISION_MADE", `{"decision_id":"dec_SYNTH01","decision_outcome":"`+outcome+`","reason_codes":[`+q+`],"sig_key_id":"key_SYNTH"}`)
}

func verdict(v string) chain.Row {
	return viewRow("VERDICT", `{"verdict":{"verdict":"`+v+`","verdict_id":"vrd_SYNTH01"},"reason":"SYNTHETIC","verification_id":"vfy_SYNTH01"}`)
}

func TestTheProposalViewIsReadFromTheRecord(t *testing.T) {
	received := viewRow("PROPOSAL_RECEIVED", `{"proposal_id":"prp_SYNTH01"}`)
	for name, c := range map[string]struct {
		rows []chain.Row
		want contracts.ProposalReplyV1ProposalProgress
	}{
		"received only":                {[]chain.Row{received, viewRow("INVESTIGATION_STATE_CHANGED", "")}, contracts.ProposalReplyV1ProposalProgressRECEIVED},
		"rejected":                     {[]chain.Row{received, decided("REJECT")}, contracts.ProposalReplyV1ProposalProgressDECIDEDNOACTION},
		"escalated":                    {[]chain.Row{received, decided("ESCALATE")}, contracts.ProposalReplyV1ProposalProgressDECIDEDNOACTION},
		"an unknown decision":          {[]chain.Row{received, decided("UNKNOWN")}, contracts.ProposalReplyV1ProposalProgressDECIDEDNOACTION},
		"waiting":                      {[]chain.Row{received, decided("WAIT")}, contracts.ProposalReplyV1ProposalProgressDECIDEDNOACTION},
		"a clarification":              {[]chain.Row{received, decided("CLARIFY")}, contracts.ProposalReplyV1ProposalProgressDECIDEDNOACTION},
		"a confirmation asked":         {[]chain.Row{received, decided("CONFIRM"), viewRow("CONFIRMATION_REQUESTED", "")}, contracts.ProposalReplyV1ProposalProgressAWAITINGCONFIRMATION},
		"a confirmation expired":       {[]chain.Row{received, decided("CONFIRM"), viewRow("CONFIRMATION_EXPIRED", "")}, contracts.ProposalReplyV1ProposalProgressNOTEXECUTED},
		"allowed, nothing yet":         {[]chain.Row{received, decided("ALLOW")}, contracts.ProposalReplyV1ProposalProgressEXECUTIONSTARTED},
		"confirmed then granted":       {[]chain.Row{received, decided("CONFIRM"), confirmed(true), granted(viewLater)}, contracts.ProposalReplyV1ProposalProgressEXECUTIONSTARTED},
		"a receipt is not an outcome":  {[]chain.Row{received, decided("ALLOW"), viewRow("GRANT_SPENT", ""), viewRow("RECEIPT", "")}, contracts.ProposalReplyV1ProposalProgressEXECUTIONSTARTED},
		"voided, nothing spent":        {[]chain.Row{received, decided("ALLOW"), granted(viewLater), viewRow("GRANT_VOIDED", "")}, contracts.ProposalReplyV1ProposalProgressNOTEXECUTED},
		"spent, then voided":           {[]chain.Row{received, decided("ALLOW"), viewRow("GRANT_SPENT", ""), viewRow("GRANT_VOIDED", "")}, contracts.ProposalReplyV1ProposalProgressEXECUTIONSTARTED},
		"achieved":                     {[]chain.Row{received, decided("ALLOW"), viewRow("GRANT_SPENT", ""), verdict("ACHIEVED")}, contracts.ProposalReplyV1ProposalProgressEFFECTCONFIRMED},
		"not achieved":                 {[]chain.Row{received, decided("ALLOW"), viewRow("GRANT_SPENT", ""), verdict("NOT_ACHIEVED")}, contracts.ProposalReplyV1ProposalProgressEFFECTNOTESTABLISHED},
		"partly achieved":              {[]chain.Row{received, decided("ALLOW"), viewRow("GRANT_SPENT", ""), verdict("PARTIALLY_ACHIEVED")}, contracts.ProposalReplyV1ProposalProgressEFFECTNOTESTABLISHED},
		"pending outside":              {[]chain.Row{received, decided("ALLOW"), viewRow("GRANT_SPENT", ""), verdict("PENDING_EXTERNAL")}, contracts.ProposalReplyV1ProposalProgressEFFECTNOTESTABLISHED},
		"an unknown verdict":           {[]chain.Row{received, decided("ALLOW"), viewRow("GRANT_SPENT", ""), verdict("UNKNOWN")}, contracts.ProposalReplyV1ProposalProgressEFFECTNOTESTABLISHED},
		"compensated":                  {[]chain.Row{received, decided("ALLOW"), viewRow("GRANT_SPENT", ""), verdict("COMPENSATED")}, contracts.ProposalReplyV1ProposalProgressEFFECTNOTESTABLISHED},
		"the last verdict counts":      {[]chain.Row{received, decided("ALLOW"), viewRow("GRANT_SPENT", ""), verdict("PENDING_EXTERNAL"), verdict("ACHIEVED")}, contracts.ProposalReplyV1ProposalProgressEFFECTCONFIRMED},
		"a later verdict undoes it":    {[]chain.Row{received, decided("ALLOW"), viewRow("GRANT_SPENT", ""), verdict("ACHIEVED"), verdict("UNKNOWN")}, contracts.ProposalReplyV1ProposalProgressEFFECTNOTESTABLISHED},
		"an unknown slot":              {[]chain.Row{received, decided("ALLOW"), viewRow("GRANT_SPENT", ""), viewRow("EFFECT_SLOT_UNKNOWN", "")}, contracts.ProposalReplyV1ProposalProgressEFFECTNOTESTABLISHED},
		"a recovery":                   {[]chain.Row{received, decided("ALLOW"), viewRow("GRANT_SPENT", ""), viewRow("RECOVERY_REQUESTED", "")}, contracts.ProposalReplyV1ProposalProgressEFFECTNOTESTABLISHED},
		"achieved after a recovery":    {[]chain.Row{received, decided("ALLOW"), viewRow("RECOVERY_REQUESTED", ""), verdict("ACHIEVED")}, contracts.ProposalReplyV1ProposalProgressEFFECTCONFIRMED},
		"a verdict with no decision":   {[]chain.Row{received, verdict("ACHIEVED")}, contracts.ProposalReplyV1ProposalProgressRECEIVED},
		"a new decision after a void":  {[]chain.Row{received, decided("ALLOW"), viewRow("GRANT_VOIDED", ""), decided("ALLOW")}, contracts.ProposalReplyV1ProposalProgressEXECUTIONSTARTED},
		"a recovery after an achieved": {[]chain.Row{received, decided("ALLOW"), viewRow("GRANT_SPENT", ""), verdict("ACHIEVED"), viewRow("RECOVERY_REQUESTED", "")}, contracts.ProposalReplyV1ProposalProgressEFFECTNOTESTABLISHED},
		"a verdict after a rejection":  {[]chain.Row{received, decided("REJECT"), verdict("ACHIEVED")}, contracts.ProposalReplyV1ProposalProgressDECIDEDNOACTION},
	} {
		got, err := proposalView(c.rows, viewNow)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if got.Progress != c.want {
			t.Errorf("%s: %s; want %s", name, got.Progress, c.want)
		}
	}
}

func TestTheProposalViewCarriesTheLatestDecision(t *testing.T) {
	got, err := proposalView([]chain.Row{decided("CONFIRM", "CONFIRMATION_REQUIRED"), confirmed(true), decided("REJECT", "AMOUNT_ABOVE_LIMIT", "NO_PERMITTING_RULE")}, viewNow)
	if err != nil {
		t.Fatal(err)
	}
	if got.DecisionID != "dec_SYNTH01" || got.Outcome != contracts.EnumsV4DecisionOutcomeREJECT || !slices.Equal(got.Codes, []string{"AMOUNT_ABOVE_LIMIT", "NO_PERMITTING_RULE"}) ||
		got.Progress != contracts.ProposalReplyV1ProposalProgressDECIDEDNOACTION {
		t.Fatalf("%+v", got)
	}
	if got, _ := proposalView([]chain.Row{viewRow("PROPOSAL_RECEIVED", "")}, viewNow); got.DecisionID != "" || got.Outcome != "" || got.Codes != nil {
		t.Fatalf("an undecided proposal carries a decision: %+v", got)
	}
}

// A Record that cannot be read as the contract says is refused, never read as progress: the caller answers UNDETERMINED.
func TestAnUnreadableDecisionOrVerdictIsAnError(t *testing.T) {
	for name, rows := range map[string][]chain.Row{
		"no payload":                {viewRow("DECISION_MADE", "")},
		"not JSON":                  {viewRow("DECISION_MADE", "{")},
		"an outcome off the enum":   {decided("PERMIT")},
		"no decision id":            {viewRow("DECISION_MADE", `{"decision_outcome":"ALLOW","reason_codes":[]}`)},
		"a verdict with no payload": {decided("ALLOW"), viewRow("VERDICT", "")},
		"a verdict with no value":   {decided("ALLOW"), viewRow("VERDICT", `{"verdict":{"verdict_id":"vrd_SYNTH01"}}`)},
		"a verdict off the enum":    {decided("ALLOW"), verdict("SUCCESS")},
		"a verdict not JSON":        {decided("ALLOW"), viewRow("VERDICT", "[")},
	} {
		if got, err := proposalView(rows, viewNow); err == nil {
			t.Errorf("%s: read as %+v", name, got)
		}
	}
}

// BEN-39 P6b item 8 (A1513 item 3, Q7; INV-03, AGENT-08): a spend the agent key list refused writes nothing and leaves its grant issued until it expires, and
// is never retried. Once the grant has expired unspent nothing can execute it, so the status is the coarse terminal NOT_EXECUTED, never EXECUTION_STARTED
// for ever. A grant spent before its expiry is unaffected: its receipt is not an outcome and its verdict decides.
func TestAGrantThatExpiredUnspentReadsAsNotExecuted(t *testing.T) {
	expired := granted(viewNow.Add(-time.Second))
	for name, c := range map[string]struct {
		rows []chain.Row
		want contracts.ProposalReplyV1ProposalProgress
	}{
		"allowed, the grant expired unspent":   {[]chain.Row{decided("ALLOW"), expired}, contracts.ProposalReplyV1ProposalProgressNOTEXECUTED},
		"expiring at the reading time":         {[]chain.Row{decided("ALLOW"), granted(viewNow)}, contracts.ProposalReplyV1ProposalProgressNOTEXECUTED},
		"confirmed, the grant expired unspent": {[]chain.Row{decided("CONFIRM"), confirmed(true), expired}, contracts.ProposalReplyV1ProposalProgressNOTEXECUTED},
		"the grant still live":                 {[]chain.Row{decided("ALLOW"), granted(viewLater)}, contracts.ProposalReplyV1ProposalProgressEXECUTIONSTARTED},
		"spent before it expired":              {[]chain.Row{decided("ALLOW"), expired, viewRow("GRANT_SPENT", "")}, contracts.ProposalReplyV1ProposalProgressEXECUTIONSTARTED},
		"attempted before it expired":          {[]chain.Row{decided("ALLOW"), expired, viewRow("DISPATCH_ATTEMPTED", "")}, contracts.ProposalReplyV1ProposalProgressEXECUTIONSTARTED},
		"spent, then a verdict":                {[]chain.Row{decided("ALLOW"), expired, viewRow("GRANT_SPENT", ""), verdict("ACHIEVED")}, contracts.ProposalReplyV1ProposalProgressEFFECTCONFIRMED},
		"a new grant of a new decision":        {[]chain.Row{decided("ALLOW"), expired, decided("ALLOW"), granted(viewLater)}, contracts.ProposalReplyV1ProposalProgressEXECUTIONSTARTED},
	} {
		got, err := proposalView(c.rows, viewNow)
		if err != nil || got.Progress != c.want {
			t.Errorf("%s: %s %v; want %s", name, got.Progress, err, c.want)
		}
	}
	for name, rows := range map[string][]chain.Row{
		"a grant with no payload":        {decided("ALLOW"), viewRow("GRANT_ISSUED", "")},
		"a grant with no expiry":         {decided("ALLOW"), viewRow("GRANT_ISSUED", `{"grant_id":"grt_SYNTH01"}`)},
		"a grant expiry not a timestamp": {decided("ALLOW"), viewRow("GRANT_ISSUED", `{"grant_id":"grt_SYNTH01","expires_at":"soon"}`)},
	} {
		if got, err := proposalView(rows, viewNow); err == nil {
			t.Errorf("%s: read as %+v", name, got)
		}
	}
}

// BEN-39 P6b item 9 (REQ-TRU-009, SoT 43.2a; A341: the first answer wins): a principal's or an approver's DECLINE is final and no fresh evaluation follows it, so the proposal is
// NOT_EXECUTED once the Record holds it, never AWAITING_CONFIRMATION for ever. An ACCEPT waits for the fresh evaluation's decision. An answer outside the contract is an error.
func TestADeclinedConfirmationReadsAsNotExecuted(t *testing.T) {
	for name, c := range map[string]struct {
		rows []chain.Row
		want contracts.ProposalReplyV1ProposalProgress
	}{
		"declined":                       {[]chain.Row{decided("CONFIRM"), viewRow("CONFIRMATION_REQUESTED", ""), confirmed(false)}, contracts.ProposalReplyV1ProposalProgressNOTEXECUTED},
		"accepted, the decision to come": {[]chain.Row{decided("CONFIRM"), viewRow("CONFIRMATION_REQUESTED", ""), confirmed(true)}, contracts.ProposalReplyV1ProposalProgressAWAITINGCONFIRMATION},
		"declined, then decided":         {[]chain.Row{decided("CONFIRM"), confirmed(false), decided("REJECT", "DECLINED_BY_APPROVER")}, contracts.ProposalReplyV1ProposalProgressDECIDEDNOACTION},
		"a new request after a decline":  {[]chain.Row{decided("CONFIRM"), confirmed(false), decided("CONFIRM")}, contracts.ProposalReplyV1ProposalProgressAWAITINGCONFIRMATION},
	} {
		got, err := proposalView(c.rows, viewNow)
		if err != nil || got.Progress != c.want {
			t.Errorf("%s: %s %v; want %s", name, got.Progress, err, c.want)
		}
	}
	for name, row := range map[string]chain.Row{
		"no payload": viewRow("CONFIRMATION_RECEIVED", ""),
		"no answer":  viewRow("CONFIRMATION_RECEIVED", `{"confirmation_request_id":"cfr_SYNTH01"}`),
		"not a bool": viewRow("CONFIRMATION_RECEIVED", `{"accepted":"no"}`),
	} {
		if got, err := proposalView([]chain.Row{decided("CONFIRM"), row}, viewNow); err == nil {
			t.Errorf("%s: read as %+v", name, got)
		}
	}
}
