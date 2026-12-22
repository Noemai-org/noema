package main

// Cases that close gaps the hand mutants of BEN-39 M2 found (noema#1595, SR: "3 of 7 hand mutants survived"; this pass's own sweep). Each names the rule it holds.
// SYNTHETIC.

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// The transport: one MCP-Protocol-Version header at most, even when both carry the configured revision, on a message with no core route (A1735: a tools/call
// carrying two is forwarded, a1735_test.go); params, when present, is an object.
func TestARepeatedVersionHeaderAndANonObjectParamsAreRefused(t *testing.T) {
	core := &stubCore{status: 200, reply: replyAllow}
	h := newFacade(t, core, nil)
	if rec := rpc(t, h, `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`, http.Header{"Mcp-Protocol-Version": {testVer, testVer}, "Authorization": {testToken}, signatureHeader: {testSig}}); rec.Code != http.StatusBadRequest {
		t.Fatalf("two version headers: want 400, got %d", rec.Code)
	}
	for _, body := range []string{`{"jsonrpc":"2.0","id":1,"method":"ping","params":[]}`, `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":["propose_action"]}`} {
		if r := decode(t, rpc(t, h, body, creds())); r.Error == nil || r.Error.Code != codeInvalidRequest {
			t.Fatalf("body %s: want an invalid request, got %+v", body, r)
		}
	}
	if core.n() != 0 {
		t.Fatalf("a refused message reached the core")
	}
}

// A tools/call is the tool's name and its arguments (and _meta, ignored): a params object with another member is not a tool call. It is invalid params, a
// protocol error, and nothing is sent: forwarding the arguments alone would hide the other member from the core. A call with no arguments is forwarded (A1735,
// a1735_test.go).
func TestAToolCallWithAnotherMemberIsInvalidParams(t *testing.T) {
	for _, body := range []string{
		`{"jsonrpc":"2.0","id":7,"method":"tools/call","params":{"name":"propose_action","arguments":` + oddArgs + `,"principal_id":"usr_SYNTHETIC01"}}`,
	} {
		core := &stubCore{status: 200, reply: replyAllow}
		h := newFacade(t, core, nil)
		if r := decode(t, rpc(t, h, body, creds())); r.Error == nil || r.Error.Code != codeInvalidParams {
			t.Fatalf("body %s: want invalid params, got %+v", body, r)
		}
		if core.n() != 0 {
			t.Fatalf("body %s reached the core", body)
		}
	}
}

// AGENT-07: a reply over the bound is no reply even when its first bound bytes would read as a whole object (padding after it), and a reply that repeats a member
// is no reply: the facade, the caller and any reader must see the same decision.
func TestAnOverBoundOrRepeatedMemberReplyIsNoReply(t *testing.T) {
	for name, reply := range map[string]string{
		"padded past the bound":    replyAllow + strings.Repeat(" ", 5000),
		"a repeated decision":      `{"proposal_id":"prp_SYNTHETIC02","decision":{"outcome":"DENY"},"decision":{"outcome":"ALLOW"}}`,
		"a repeated inner outcome": `{"proposal_id":"prp_SYNTHETIC02","decision":{"outcome":"DENY","outcome":"ALLOW"}}`,
	} {
		core := &stubCore{status: 200, reply: reply}
		h := newFacade(t, core, nil)
		tr := result(t, rpc(t, h, call(proposeTool, oddArgs), creds()))
		if !tr.IsError || len(tr.StructuredContent) != 0 || len(tr.Content) != 1 || tr.Content[0].Text != unknownState {
			t.Fatalf("%s: want the state not known, got %+v", name, tr)
		}
	}
}

// INV-07, AGENT-07: the call deadline bounds the whole call, the reply's body included: a core that sends its header and then stalls is no reply within the deadline.
func TestTheCallDeadlineBoundsAStalledReplyBody(t *testing.T) {
	release := make(chan struct{})
	stall := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"proposal_id":`))
		w.(http.Flusher).Flush()
		select {
		case <-r.Context().Done():
		case <-release:
		}
	})
	srv := httptest.NewTLSServer(stall)
	defer srv.Close()
	defer close(release) // runs first: the stand-in lets go before it is closed
	env := validEnv()
	env[EnvCoreBaseURL] = srv.URL
	s, err := loadSettings(getenvOf(env))
	if err != nil {
		t.Fatal(err)
	}
	s.callTimeout = 100 * time.Millisecond
	h := newHandler(s, newClient(s, rootsOf(srv)))
	done := make(chan toolResult, 1)
	go func() { done <- result(t, rpc(t, h, call(proposeTool, oddArgs), creds())) }()
	select {
	case tr := <-done:
		if !tr.IsError || tr.Content[0].Text != unknownState {
			t.Fatalf("a stalled reply read as an answer: %+v", tr)
		}
	case <-time.After(10 * time.Second): // the test's own guard, a hundred times the deadline; never a product value
		t.Fatalf("the call deadline did not end a stalled reply")
	}
}

// The forwarded request names its body's type: a proposal is sent as application/json; a status read has no body and no Content-Type.
func TestTheForwardedRequestNamesItsBodysType(t *testing.T) {
	core := &stubCore{status: 200, reply: replyAllow}
	h := newFacade(t, core, nil)
	rpc(t, h, call(proposeTool, oddArgs), creds())
	if got := core.last(t); got.header.Get("Content-Type") != "application/json" || got.header.Get("Accept") != "application/json" {
		t.Fatalf("a proposal was sent as %q (accept %q)", got.header.Get("Content-Type"), got.header.Get("Accept"))
	}
	core = &stubCore{status: 200, reply: replyAllow}
	h = newFacade(t, core, nil)
	rpc(t, h, call(statusTool, `{"proposal_id":"prp_SYNTHETIC01"}`), creds())
	if got := core.last(t); got.header.Get("Content-Type") != "" {
		t.Fatalf("a status read named a body type %q", got.header.Get("Content-Type"))
	}
}
