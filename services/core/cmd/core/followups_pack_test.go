package main

// INP-01, A1361 (REQ-INP-004, REQ-INT-001; INV-02, INV-12; AGENT-09): a message on an existing conversation of a tenant that is bound to several packs. The messages route takes no pack (message-request.v1
// has no such member), so the pack is the conversation's own: the one that holds its admitted intent. All data is SYNTHETIC.

import (
	"net/http"
	"strings"
	"testing"

	interpreterport "github.com/Noemai-org/noema/services/core/orchestrator/portadapters/interpreter"
)

const fupOtherPack = "synth@9.0.0"

// emptyPack is a pack that holds no node of the conversation.
func (w *fupWorld) emptyPack(ref string) tenantPack {
	w.t.Helper()
	req, err := interpreterport.RequiredFromPack([]byte(`{"intent_nodes":[{"node_id":"synth.other","slots":[]}]}`))
	if err != nil {
		w.t.Fatal(err)
	}
	return tenantPack{Parts: packParts{Ref: ref, Pack: []byte(`{}`), Required: req}}
}

// severalPacks binds the tenant to the world's pack and to one more, which holds no intent node of the conversation.
func (w *fupWorld) severalPacks() {
	w.t.Helper()
	reg := w.c.Understanding.Packs
	parts, ok := reg.PartsOf(clzTenant, w.seededNode())
	if !ok {
		w.t.Fatal("the pack does not describe the node")
	}
	parts.Ref = unrPack // the reference the world's port serves
	reg.mu.Lock()
	defer reg.mu.Unlock()
	reg.tenants = map[string]map[string]tenantPack{clzTenant: {parts.Ref: {Parts: parts}, fupOtherPack: w.emptyPack(fupOtherPack)}}
}

func TestINP01AFollowUpOfATenantWithSeveralPacksRunsInTheConversationsOwnPack(t *testing.T) {
	t.Parallel()
	w := newFupWorld(t)
	w.severalPacks()
	w.ask()
	w.apart()
	w.says(fupOther(w.kind))
	turn := w.nextTurn()
	for i := 0; i < 2; i++ { // REQ-INP-003: a retry of the same message is the same answer
		if ref := w.conversationOf(w.write(clzTenant, clzUser, turn, fupText)); ref != resInv {
			t.Fatalf("delivery %d: conversation %s; want the same one", i, ref)
		}
		w.idle()
		if w.failed.all() != "" {
			t.Fatalf("delivery %d: the run failed: %s", i, w.failed.all())
		}
	}
	if got := w.latest(); got.Version != 2 || got.Supersedes != ansIntent+"@1" || w.failed.all() != "" {
		t.Errorf("stored version %d over %q, failed %q; want version 2 over version 1", got.Version, got.Supersedes, w.failed.all())
	}
}

func TestINP01AFollowUpAfterTheEndRunsInTheOldConversationsPack(t *testing.T) {
	t.Parallel()
	w := newFupWorld(t)
	w.severalPacks()
	w.ask()
	w.put("EXPIRED")
	ref := w.conversationOf(w.write(clzTenant, clzUser, w.nextTurn(), "it still has not arrived"))
	w.idle()
	if ref == resInv || strings.Join(w.links(), " ") != resInv {
		t.Errorf("conversation %s, links %v; want a new one that names %s", ref, w.links(), resInv)
	}
	if w.count(`SELECT count(*) FROM investigation WHERE investigation_id = $1 AND state <> 'RECEIVED'`, ref) != 1 {
		t.Errorf("the new investigation did not run: %s", w.failed.all())
	}
}

// INV-12: the pack is asked for this session's own conversation only, so another person's still answers as one that does not exist, and is on the Record once.
func TestINP01SeveralPacksSayNothingOfAnotherPersonsConversation(t *testing.T) {
	t.Parallel()
	w := newFupWorld(t)
	w.severalPacks()
	w.ask()
	n := len(w.events())
	other := w.notFound(w.write(clzTenant, "usr_77412", w.nextTurn(), fupText).Result())
	unknown := strings.Replace(msgPath, resInv, "inv_01ARZ3NDEKTSV4RRFFQ69G5FAA", 1)
	none := w.notFound(confPost(w.api, w.token(clzTenant, clzUser), unknown, `{"request_id":"`+w.nextTurn()+`","text":"x"}`).Result())
	if other != none || w.since(n) != "SECURITY_EVENT" {
		t.Errorf("another person's %s, unknown %s, events %s; want one answer and one security event", other, none, w.since(n))
	}
}

// INV-16: a conversation whose pack the tenant no longer has is refused, never run in one of the others.
func TestINP01AFollowUpWhosePackIsGoneIsRefused(t *testing.T) {
	t.Parallel()
	w := newFupWorld(t)
	w.severalPacks()
	w.ask()
	reg := w.c.Understanding.Packs
	reg.mu.Lock()
	reg.tenants[clzTenant] = map[string]tenantPack{fupOtherPack: w.emptyPack(fupOtherPack), "synth2@1.0.0": w.emptyPack("synth2@1.0.0")}
	reg.mu.Unlock()
	n := len(w.events())
	if rec := w.write(clzTenant, clzUser, w.nextTurn(), fupText); rec.Code != http.StatusBadRequest || w.since(n) != "" || w.model.asked != 0 {
		t.Errorf("answered %d %s, events %q, the model was asked %d times; want a refusal and nothing recorded", rec.Code, rec.Body.String(), w.since(n), w.model.asked)
	}
}
