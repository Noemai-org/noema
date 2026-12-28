package main

// TRU-07, US-18: the regression cases of two defects (AGENT-23): the refused person was told nothing, and the pack's own confirmation could not be accepted (status/TRU-07.md). Both rest on words
// only a pack may give, so the rig adds test words to the shipped pack's files (testdata/us18_texts.json). They run over the rig of us18_rig_test.go. All data is SYNTHETIC.

import (
	"net/http"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/edge/session"
)

// US-18's last clause (PERD J6: "the explanation shows the new state"; A1650, A1655): the user whose ACCEPT is refused is told the new state. The text comes from the composed explainer and is on the
// Record.
func TestUS18TheUserWhoseAcceptIsRefusedIsToldTheNewState(t *testing.T) {
	w := newUS18World(t, us18Terms{})
	id := w.ask()
	w.seal("BB2", us18Pack.After)
	w.accept(id)
	if len(w.results) != 1 || w.results[0].Investigation.State != "REJECTED" {
		t.Fatalf("the continuation: %+v, failures %v; want one run that ends REJECTED", w.results, w.failures)
	}
	if text := w.results[0].Answer; !strings.Contains(strings.ToLower(text), "revers") {
		t.Errorf("the user is told %q, want an explanation that shows the new state", text)
	}
	// A1641, INV-13: what the person is told is kept as a claim, and a claim names the facts it states.
	if n := w.count(`SELECT count(*) FROM record_event, jsonb_array_elements(payload -> 'claims') c WHERE event_type = 'EXPLANATION_RENDERED' AND c ->> 'bound_fact_status' = 'KNOWN'`); n != 1 {
		t.Errorf("%d claims bound to a KNOWN fact, want the one sentence", n)
	}
}

// US-18 needs an ACCEPT that is recorded. The pack's only confirmable write asks for a confirmation with no approval packet, and the database refuses an ACCEPT of a request that has none
// (migration 0071; A1597: a confirmation needs a stored packet like every other), so the terms carry the packet that shows the exact action (A1967).
func TestUS18TheAcceptOfThePacksOwnConfirmationIsRecorded(t *testing.T) {
	terms, err := newPackConfirmationPolicy(tiPack(t).WithPacketLabels(us18Labels(t)), us18TTL)
	if err != nil {
		t.Fatal(err)
	}
	w := newUS18World(t, terms)
	id := w.ask()
	rec := confPost(w.h, confToken(w.iss, session.RoleEndUser, us18User), "/v1/confirmations/"+id, confAnswer(id, "ACCEPT"))
	w.cont.wg.Wait()
	if n := w.events("CONFIRMATION_RECEIVED"); rec.Code != http.StatusAccepted || n != 1 {
		t.Errorf("the ACCEPT of the pack's own confirmation: status %d, %d CONFIRMATION_RECEIVED events; want 202 and 1", rec.Code, n)
	}
}
