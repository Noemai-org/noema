package main

// TRU-07, US-18: two clauses that main does not meet yet. These tests are RED on purpose (AGENT-11, AGENT-23): each is the regression case of a defect whose fix is not this task's
// (status/TRU-07.md names what each needs). They run over the rig of us18_rig_test.go. All data is SYNTHETIC.

import (
	"net/http"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/edge/session"
)

// US-18's last clause (PERD J6: "explanation shows the reversal"; A1650, A1655): the customer whose ACCEPT is refused is told the new state. The text comes from the composed explainer over the pack's
// own templates and is on the Record.
func TestUS18TheCustomerWhoseAcceptIsRefusedIsToldTheReversal(t *testing.T) {
	w := newUS18World(t, us18Terms{})
	id := w.ask()
	w.seal("BB2", us18Reversed...)
	w.accept(id)
	if len(w.results) != 1 || w.results[0].Investigation.State != "REJECTED" {
		t.Fatalf("the continuation: %+v, failures %v; want one run that ends REJECTED", w.results, w.failures)
	}
	if text := w.results[0].Answer; !strings.Contains(strings.ToLower(text), "revers") {
		t.Errorf("the customer is told %q, want an explanation that shows the reversal", text)
	}
}

// US-18 needs an ACCEPT that is recorded. The pack's only confirmable write asks for a confirmation with no approval packet, and the database refuses an ACCEPT of a request that has none
// (migration 0071; A1597: a confirmation needs a stored packet like every other), so with the pack's own terms the route cannot record the customer's answer.
func TestUS18TheAcceptOfThePacksOwnConfirmationIsRecorded(t *testing.T) {
	terms, err := newPackConfirmationPolicy(tiPack(t).WithPacketLabels(tiVerified(t).PacketLabels), us18TTL)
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
