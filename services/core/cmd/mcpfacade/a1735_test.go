package main

// A1735 (BEN-39 M2; A1682): only a missing or duplicate credential header may be refused in the facade; any transport-level case that is neither forwards to the
// core, so the core records it. The five transport-level local answers (EL) and SR's sixth, and where each now goes:
//
//  1. an Origin header (was 403): a tools/call forwards;
//  2. a Content-Type other than JSON (was 415): a tools/call whose body is one JSON-RPC message forwards;
//  3. a body over the bound (413): stays local. The bound is the intake's body limit (A1742); the facade cannot read past it to find a tool call, and the core
//     refuses the same oversized body before its Record (proposalgateway inbound), so there is nothing the core would record;
//  4. an MCP-Protocol-Version other than the configured revision, or two of them (was 400): a tools/call forwards;
//  5. a repeated `arguments` member (parse error): stays local. Which of the two the caller meant cannot be expressed to the core: forwarding either one is the
//     facade choosing the proposal, the parser differential strictMessage exists to close (A1490 D3 step 4);
//  6. (SR) a tools/call with no `arguments` (was invalid params): forwards with no argument bytes, an empty body for propose_action and an empty segment for
//     get_proposal_status.
//
// initialize, ping and tools/list have no core route and the core records none of them: cases 1, 2 and 4 keep their local answer there. SYNTHETIC.

import (
	"bytes"
	"encoding/json"
	"net/http"
	"testing"
)

// forwardedAsSent asserts exactly one call reached the core, with this method, path and body and the caller's two credential headers, and that the core's reply
// came back unchanged as the tool result.
func forwardedAsSent(t *testing.T, name string, core *stubCore, rec []byte, method, path string, body []byte, reply string, isError bool) {
	t.Helper()
	core.mu.Lock()
	n := len(core.calls)
	core.mu.Unlock()
	if n != 1 {
		t.Fatalf("%s: want exactly one call to the core, got %d (reply %s)", name, n, rec)
	}
	got := core.calls[0]
	if got.method != method || got.path != path || !bytes.Equal(got.body, body) {
		t.Fatalf("%s: the core got %s %s %q, want %s %s %q", name, got.method, got.path, got.body, method, path, body)
	}
	if !equalStrings(got.header.Values("Authorization"), []string{testToken}) || !equalStrings(got.header.Values(signatureHeader), []string{testSig}) {
		t.Fatalf("%s: the credential headers were not copied exactly", name)
	}
	var r response
	if err := json.Unmarshal(rec, &r); err != nil || r.Error != nil {
		t.Fatalf("%s: want a tool result, got %s", name, rec)
	}
	var tr toolResult
	if err := json.Unmarshal(r.Result, &tr); err != nil || tr.IsError != isError || !bytes.Equal(tr.StructuredContent, []byte(reply)) {
		t.Fatalf("%s: want the core's reply unchanged (isError %v), got %s", name, isError, rec)
	}
}

// A1735, cases 1, 2 and 4: an Origin header, a Content-Type other than JSON (or none) and an MCP-Protocol-Version other than the configured revision (or two)
// are neither a missing nor a duplicate credential header, so a tool call that carries one reaches the core exactly once, as sent.
func TestA1735ATransportHeaderDoesNotStopAToolCall(t *testing.T) {
	headers := map[string]http.Header{
		"c1 an Origin header":            {"Origin": {"https://site.invalid"}},
		"c2 a text/plain Content-Type":   {"Content-Type": {"text/plain"}},
		"c2 no Content-Type":             {"Content-Type": {}},
		"c4 another protocol revision":   {"Mcp-Protocol-Version": {"1999-01-01"}},
		"c4 two protocol revision heads": {"Mcp-Protocol-Version": {testVer, testVer}},
		"c1, c2 and c4 together":         {"Origin": {"null"}, "Content-Type": {"application/x-www-form-urlencoded"}, "Mcp-Protocol-Version": {"1999-01-01"}},
	}
	for name, extra := range headers {
		hdr := creds()
		for k, v := range extra {
			hdr[k] = v
		}
		core := &stubCore{status: 200, reply: replyAllow}
		rec := rpc(t, newFacade(t, core, nil), call(proposeTool, oddArgs), hdr)
		forwardedAsSent(t, name+" propose", core, rec.Body.Bytes(), http.MethodPost, "/v1/proposals", []byte(oddArgs), replyAllow, false)

		core = &stubCore{status: 200, reply: replyDeny}
		rec = rpc(t, newFacade(t, core, nil), call(statusTool, `{"proposal_id":"prp_SYNTHETIC02"}`), hdr)
		forwardedAsSent(t, name+" status", core, rec.Body.Bytes(), http.MethodGet, "/v1/proposals/prp_SYNTHETIC02", []byte{}, replyDeny, false)
	}
}

// A1735, SR's case 6: a tools/call with no arguments is a call with no argument bytes. propose_action reaches POST /v1/proposals with an empty body and
// get_proposal_status reaches GET /v1/proposals/ with an empty segment; the core refuses each, and its refusal comes back unchanged.
func TestA1735AToolCallWithNoArgumentsReachesTheCore(t *testing.T) {
	for _, c := range []struct{ tool, method, path string }{
		{proposeTool, http.MethodPost, "/v1/proposals"},
		{statusTool, http.MethodGet, "/v1/proposals/"},
	} {
		core := &stubCore{status: 400, reply: errorEnvelope}
		body := `{"jsonrpc":"2.0","id":7,"method":"tools/call","params":{"name":"` + c.tool + `"}}`
		rec := rpc(t, newFacade(t, core, nil), body, creds())
		forwardedAsSent(t, c.tool+" with no arguments", core, rec.Body.Bytes(), c.method, c.path, []byte{}, errorEnvelope, true)
	}
}

// A1735: initialize, ping and tools/list have no core route, so the core would record none of them; an Origin header, a Content-Type other than JSON and another
// protocol revision keep their local transport answer there, and nothing reaches the core.
func TestA1735AMessageWithNoCoreRouteKeepsItsTransportAnswer(t *testing.T) {
	for _, method := range []string{"initialize", "ping", "tools/list"} {
		body := `{"jsonrpc":"2.0","id":1,"method":"` + method + `"}`
		for _, c := range []struct {
			hdr  http.Header
			want int
		}{
			{http.Header{"Origin": {"https://site.invalid"}}, http.StatusForbidden},
			{http.Header{"Content-Type": {"text/plain"}}, http.StatusUnsupportedMediaType},
			{http.Header{"Mcp-Protocol-Version": {"1999-01-01"}}, http.StatusBadRequest},
			{http.Header{"Mcp-Protocol-Version": {testVer, testVer}}, http.StatusBadRequest},
		} {
			core := &stubCore{status: 200, reply: replyAllow}
			if rec := rpc(t, newFacade(t, core, nil), body, c.hdr); rec.Code != c.want {
				t.Fatalf("%s with %v: want %d, got %d", method, c.hdr, c.want, rec.Code)
			}
			if core.n() != 0 {
				t.Fatalf("%s reached the core", method)
			}
		}
	}
}
