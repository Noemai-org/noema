package main

// BEN-39 P6b (REQ-API-001, REQ-VER-001, REQ-VER-003, REQ-AUD-003; INV-04, INV-07, AGENT-07, AGENT-21; SYNTHETIC): what a proposal's reply says is read from the verified Record
// of its correlation, never from the investigation's row alone and never from a receipt. ALLOW never reads as done: only an ACHIEVED verdict is EFFECT_CONFIRMED,
// every other verdict and a recovery or an unknown slot is EFFECT_NOT_ESTABLISHED, and a voided grant with nothing spent is NOT_EXECUTED (proposal-reply.v1).

import (
	"slices"
	"testing"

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
		"confirmed then granted":       {[]chain.Row{received, decided("CONFIRM"), viewRow("CONFIRMATION_RECEIVED", ""), viewRow("GRANT_ISSUED", "")}, contracts.ProposalReplyV1ProposalProgressEXECUTIONSTARTED},
		"a receipt is not an outcome":  {[]chain.Row{received, decided("ALLOW"), viewRow("GRANT_SPENT", ""), viewRow("RECEIPT", "")}, contracts.ProposalReplyV1ProposalProgressEXECUTIONSTARTED},
		"voided, nothing spent":        {[]chain.Row{received, decided("ALLOW"), viewRow("GRANT_ISSUED", ""), viewRow("GRANT_VOIDED", "")}, contracts.ProposalReplyV1ProposalProgressNOTEXECUTED},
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
		got, err := proposalView(c.rows)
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
	got, err := proposalView([]chain.Row{decided("CONFIRM", "CONFIRMATION_REQUIRED"), viewRow("CONFIRMATION_RECEIVED", ""), decided("REJECT", "AMOUNT_ABOVE_LIMIT", "NO_PERMITTING_RULE")})
	if err != nil {
		t.Fatal(err)
	}
	if got.DecisionID != "dec_SYNTH01" || got.Outcome != contracts.EnumsV4DecisionOutcomeREJECT || !slices.Equal(got.Codes, []string{"AMOUNT_ABOVE_LIMIT", "NO_PERMITTING_RULE"}) ||
		got.Progress != contracts.ProposalReplyV1ProposalProgressDECIDEDNOACTION {
		t.Fatalf("%+v", got)
	}
	if got, _ := proposalView([]chain.Row{viewRow("PROPOSAL_RECEIVED", "")}); got.DecisionID != "" || got.Outcome != "" || got.Codes != nil {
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
		if got, err := proposalView(rows); err == nil {
			t.Errorf("%s: read as %+v", name, got)
		}
	}
}
