package main

// A1573 (REQ-API-001, REQ-UI-002; INV-11, INV-12, INV-21; AGENT-09, AGENT-13): the events feed emits the confirmation card of a requested confirmation, from the Record's own
// CONFIRMATION_REQUESTED row, with its text only from the pack's labels. Nothing is invented, nothing comes from model output. Every identifier here is SYNTHETIC.

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/edge/events"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/redaction"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

const (
	evReq    = "creq_AA11"
	evCap    = "pack.cap.change_contact"
	evReason = "pack.reason.recently_changed"
	evTarget = "profile:acc_0123456789"
)

func evDecision(corr, reasons string) chain.Row {
	p := `{"decision_outcome":"CONFIRM","reason_codes":` + reasons + `,"decision_id":"dec_AA11"}`
	return chain.Row{EventType: "DECISION_MADE", Actor: "core-trust", CorrelationID: corr, ObjectRef: "dec_AA11", Body: `{"at":"2026-11-12T09:00:02Z"}`, Payload: &p}
}

func evRequested(corr string) chain.Row {
	p := `{"confirmation_request_id":"` + evReq + `","decision_id":"dec_AA11","binding_hash":"h","principal_id":"` + evOwner + `","intent_hash":"h","capability_id":"` + evCap +
		`","target_ref":"` + evTarget + `","params_hash":"h","evidence_set_hash":"h","plan_hash":"h","policy_version":"sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef","approver_requirement":"SELF","requester_id":"` + evOwner +
		`","expires_at":"2026-11-12T09:15:02Z"}`
	return chain.Row{EventType: "CONFIRMATION_REQUESTED", Actor: "core-trust", CorrelationID: corr, ObjectRef: evReq, Body: `{"at":"2026-11-12T09:00:02Z"}`, Payload: &p}
}

func confirmRows() []chain.Row {
	return []chain.Row{
		ownRows()[0],
		evChange(evCorr, evInv, "INTERPRETING", 1),
		evChange(evCorr, evInv, "EVALUATING", 2),
		evDecision(evCorr, `["`+evReason+`"]`),
		evRequested(evCorr),
		evChange(evCorr, evInv, "AWAITING_CONFIRMATION", 3),
	}
}

func evLabels() packLabels {
	return packLabels{labelCapability: {evCap: "Change the contact details on a profile"}, labelReason: {evReason: "The contact changed recently, so this needs an approval"}}
}

func cardsOf(b events.Batch) []events.Event {
	var out []events.Event
	for _, e := range b.Events {
		if e.Confirmation != nil {
			out = append(out, e)
		}
	}
	return out
}

func TestTheFeedEmitsTheConfirmationCardOfARequestedConfirmationFromThePacksLabels(t *testing.T) {
	f := newFeed(t, map[string][]chain.Row{evTen: confirmRows()}, 10, nil)
	f.labels = evLabels()
	b, err := f.Since(evCtx(t), princ(evTen, evOwner), evInv, 0)
	if err != nil {
		t.Fatal(err)
	}
	cards := cardsOf(b)
	if len(cards) != 1 {
		t.Fatalf("%d confirmation events; want one", len(cards))
	}
	c := cards[0].Confirmation.Card
	if c.CardType != "CONFIRMATION" || string(c.ConfirmationRequestId) != evReq || c.Action != "Change the contact details on a profile" ||
		c.EvidenceSummary != "The contact changed recently, so this needs an approval" || string(c.ExpiresAt) != "2026-11-12T09:15:02Z" {
		t.Errorf("card %+v", c)
	}
	if strings.Contains(c.Target, "0123456789") || !strings.HasSuffix(c.Target, "6789") {
		t.Errorf("target %q; want the request's own target masked to its last four digits", c.Target)
	}
	mask := redaction.New().MaskIdentifiers
	for name, text := range map[string]string{"action": c.Action, "target": c.Target, "evidence_summary": c.EvidenceSummary, "policy_version": c.PolicyVersion} {
		if mask(text) != text {
			t.Errorf("%s %q is changed by the masker, so the events route would refuse the frame (A154)", name, text)
		}
	}
	if c.PolicyVersion == "" || !strings.HasSuffix(c.PolicyVersion, "cdef") {
		t.Errorf("policy version %q; want the request's own, masked to what the route may send", c.PolicyVersion)
	}
	sent := *cards[0].Confirmation
	sent.Event, sent.SchemaVersion = "confirmation", events.SchemaVersion
	raw, err := json.Marshal(sent)
	if err != nil || json.Unmarshal(raw, new(contracts.SseEventV1Confirmation)) != nil {
		t.Errorf("the card does not satisfy sse-event.v1: %v", err)
	}
	if string(cards[0].Confirmation.At) != "2026-11-12T09:00:02Z" {
		t.Errorf("at %v; want the instant of the Record row", cards[0].Confirmation.At)
	}
	for i, e := range b.Events {
		if e.Cursor != int64(i+1) {
			t.Errorf("event %d has cursor %d; want the ordinal among the investigation's events", i, e.Cursor)
		}
	}
}

func TestTheConfirmationCardCarriesNoTextTheLabelsDoNotGive(t *testing.T) {
	for name, labels := range map[string]packLabels{
		"no labels at all":    nil,
		"no capability label": {labelCapability: {"pack.cap.other": "x"}, labelReason: {evReason: "r"}},
		"no reason label":     {labelCapability: {evCap: "a"}, labelReason: {"pack.reason.other": "r"}},
	} {
		f := newFeed(t, map[string][]chain.Row{evTen: confirmRows()}, 10, nil)
		f.labels = labels
		b, err := f.Since(evCtx(t), princ(evTen, evOwner), evInv, 0)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if len(cardsOf(b)) != 0 {
			t.Errorf("%s: a card was emitted with text the pack does not give", name)
		}
	}
}

func TestAnotherInvestigationsConfirmationIsNotThisCallersCard(t *testing.T) {
	rows := confirmRows()
	rows = append(rows, evInput("corr_BB22", strings.Replace(ownRows()[0].Actor, evOwner, "usr_2", 1)), evChange("corr_BB22", "inv_BB22", "INTERPRETING", 1), evDecision("corr_BB22", `["`+evReason+`"]`), evRequested("corr_BB22"))
	f := newFeed(t, map[string][]chain.Row{evTen: rows}, 10, nil)
	f.labels = evLabels()
	b, err := f.Since(evCtx(t), princ(evTen, evOwner), evInv, 0)
	if err != nil {
		t.Fatal(err)
	}
	if n := len(cardsOf(b)); n != 1 {
		t.Errorf("%d cards; want only this conversation's one", n)
	}
}

// A1616 (gw1-run-59, BEN-AUTH-0953: the events route logged `events stream failed class=text` and ended the stream): the Record writes its instants in a fixed millisecond layout (`.000Z`), and the
// route accepts an instant only in its canonical form (trailing zeros trimmed), so about one instant in ten of every card and progress event was refused. The feed gives the instants in the form the
// route accepts; the instant is the same moment.
func TestTheFeedGivesTheInstantsInTheFormTheRouteAccepts(t *testing.T) {
	rows := confirmRows()
	rows[3].Body = `{"at":"2026-11-12T09:00:02.120Z"}`
	rows[1].Body = `{"at":"2026-11-12T09:00:01.000Z"}`
	req := *rows[4].Payload
	req = strings.Replace(req, `"expires_at":"2026-11-12T09:15:02Z"`, `"expires_at":"2026-11-12T09:15:02.500Z"`, 1)
	rows[4].Payload = &req
	rows[4].Body = `{"at":"2026-11-12T09:00:02.110Z"}`
	f := newFeed(t, map[string][]chain.Row{evTen: rows}, 10, nil)
	f.labels = evLabels()
	b, err := f.Since(evCtx(t), princ(evTen, evOwner), evInv, 0)
	if err != nil {
		t.Fatal(err)
	}
	cards := cardsOf(b)
	if len(cards) != 1 {
		t.Fatalf("%d confirmation events; want one", len(cards))
	}
	if string(cards[0].Confirmation.At) != "2026-11-12T09:00:02.11Z" || string(cards[0].Confirmation.Card.ExpiresAt) != "2026-11-12T09:15:02.5Z" {
		t.Errorf("card instants %v and %v; want the canonical forms of the Record's instants", cards[0].Confirmation.At, cards[0].Confirmation.Card.ExpiresAt)
	}
	for _, e := range b.Events {
		if e.Progress != nil && strings.HasSuffix(string(e.Progress.At), "0Z") && strings.Contains(string(e.Progress.At), ".") {
			t.Errorf("progress instant %v has a trailing zero; the route refuses it", e.Progress.At)
		}
	}
}
