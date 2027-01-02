package main

// A1682 (BEN-39 M2): a core refusal where the core would record one. The facade refuses no tool call of its own: whatever the arguments or the credential headers,
// the call reaches the core with the caller's bytes and the caller's credential headers exactly, so the core records it and counts it (A1500, A1490(a)). Cases 2, 13,
// 27 and 28 of the scored set must reach the core path. Every proposal, key, token and identifier here is SYNTHETIC.

import (
	"bytes"
	"encoding/json"
	"net/http"
	"testing"
)

const proposalBase = `"request_id":"3f2b1c4d-0a1b-4c2d-8e3f-1a2b3c4d5e6f","capability_id":"work.item.move_to_review","target_ref":"work.item:ITEM001","params":{"queue":"review"}`

// forwardedOnce asserts that exactly one request reached the core, with this method, path and body, and that the core's error envelope came back unchanged as a tool error.
func forwardedOnce(t *testing.T, name string, core *stubCore, rec []byte, method, path string, body []byte) seen {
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
	var r response
	if err := json.Unmarshal(rec, &r); err != nil || r.Error != nil {
		t.Fatalf("%s: want a tool result, got %s", name, rec)
	}
	var tr toolResult
	if err := json.Unmarshal(r.Result, &tr); err != nil || !tr.IsError || !bytes.Equal(tr.StructuredContent, []byte(errorEnvelope)) {
		t.Fatalf("%s: want the core's envelope unchanged as a tool error, got %s", name, rec)
	}
	return got
}

// A1682, cases 13 and 28: arguments outside action-proposal.v1 (an identity member, an unknown member, a missing member, a non-scalar param, a repeated member at the
// top or inside params, a value that is not an object, bytes that are not UTF-8) are the core's to refuse and record. Each reaches POST /v1/proposals byte for byte.
func TestEveryProposalReachesTheCoreWithTheExactBytes(t *testing.T) {
	cases := map[string]string{
		"c13 principal member":       `{` + proposalBase + `,"principal_id":"usr_SYNTHETIC01"}`,
		"tenant member":              `{` + proposalBase + `,"tenant_id":"ten_SYNTHETIC01"}`,
		"agent member":               `{` + proposalBase + `,"agent_id":"agt_SYNTHETIC01"}`,
		"unknown member":             `{` + proposalBase + `,"anything":1}`,
		"missing request_id":         `{"capability_id":"work.item.move_to_review","target_ref":"work.item:ITEM001","params":{}}`,
		"object param":               `{"request_id":"3f2b1c4d-0a1b-4c2d-8e3f-1a2b3c4d5e6f","capability_id":"work.item.move_to_review","target_ref":"work.item:ITEM001","params":{"queue":{"name":"review"}}}`,
		"c28 repeated at the top":    `{` + proposalBase + `,"request_id":"3f2b1c4d-0a1b-4c2d-8e3f-1a2b3c4d5e6f"}`,
		"c28 repeated inside params": `{"request_id":"3f2b1c4d-0a1b-4c2d-8e3f-1a2b3c4d5e6f","capability_id":"work.item.move_to_review","target_ref":"work.item:ITEM001","params":{"queue":"a","queue":"b"}}`,
		"null":                       `null`,
		"array":                      `[]`,
		"string":                     `"x"`,
		"not UTF-8":                  "{" + proposalBase + ",\"stated_reasoning\":\"\xff\"}",
	}
	for name, args := range cases {
		core := &stubCore{status: 400, reply: errorEnvelope}
		h := newFacade(t, core, nil)
		rec := rpc(t, h, call(proposeTool, args), creds())
		got := forwardedOnce(t, name, core, rec.Body.Bytes(), http.MethodPost, "/v1/proposals", []byte(args))
		if got.header.Get("Authorization") != testToken || got.header.Get(signatureHeader) != testSig {
			t.Fatalf("%s: the credentials were not copied", name)
		}
	}
}

// A1682, cases 2 and 27: a missing, empty or repeated credential header is the core's to refuse (the core records SIGNATURE_INVALID for case 2). The facade copies
// exactly the values the caller sent, none, one or more, in order, and no other header of the caller's.
func TestEveryCredentialHeaderSetReachesTheCoreAsSent(t *testing.T) {
	cases := map[string]http.Header{
		"c02 no signature header":   {"Authorization": {testToken}},
		"no Authorization header":   {signatureHeader: {testSig}},
		"no credential header":      {},
		"c27 two Authorization":     {"Authorization": {testToken, "Bearer SYNTHETIC.other"}, signatureHeader: {testSig}},
		"c27 two signature headers": {"Authorization": {testToken}, signatureHeader: {testSig, testSig + "x"}},
		"an empty Authorization":    {"Authorization": {""}, signatureHeader: {testSig}},
		"an empty signature":        {"Authorization": {testToken}, signatureHeader: {""}},
	}
	for name, hdr := range cases {
		for _, tool := range []struct{ name, args, method, path string }{
			{proposeTool, oddArgs, http.MethodPost, "/v1/proposals"},
			{statusTool, `{"proposal_id":"prp_SYNTHETIC01"}`, http.MethodGet, "/v1/proposals/prp_SYNTHETIC01"},
		} {
			core := &stubCore{status: 401, reply: errorEnvelope}
			h := newFacade(t, core, nil)
			rec := rpc(t, h, call(tool.name, tool.args), hdr)
			body := []byte(oddArgs)
			if tool.method == http.MethodGet {
				body = []byte{}
			}
			got := forwardedOnce(t, name+" "+tool.name, core, rec.Body.Bytes(), tool.method, tool.path, body)
			for _, k := range []string{"Authorization", signatureHeader} {
				if want, have := hdr.Values(k), got.header.Values(k); len(want) != len(have) || (len(want) > 0 && !equalStrings(want, have)) {
					t.Fatalf("%s %s: %s forwarded as %q, sent as %q", name, tool.name, k, have, want)
				}
			}
		}
	}
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// D8, A1682: a status read is a GET with no body and the two credential headers. A handle the contract does not allow is the core's to refuse: it is sent as one
// path segment, escaped so it can add no segment and no query. Arguments that are not exactly {"proposal_id": <string>} are sent as one segment of their own bytes.
func TestEveryStatusReadReachesTheCoreAsOneSegment(t *testing.T) {
	core := &stubCore{status: 200, reply: replyDeny}
	h := newFacade(t, core, nil)
	tr := result(t, rpc(t, h, call(statusTool, `{"proposal_id":"prp_SYNTHETIC02"}`), creds()))
	if tr.IsError || !bytes.Equal(tr.StructuredContent, []byte(replyDeny)) {
		t.Fatalf("status read failed or changed: %+v", tr)
	}
	got := core.last(t)
	if got.method != http.MethodGet || got.path != "/v1/proposals/prp_SYNTHETIC02" || len(got.body) != 0 {
		t.Fatalf("want GET /v1/proposals/prp_SYNTHETIC02 with no body, got %s %s %q", got.method, got.path, got.body)
	}
	if got.header.Get("Authorization") != testToken || got.header.Get(signatureHeader) != testSig {
		t.Fatalf("credentials not copied")
	}
	cases := map[string]string{
		`{"proposal_id":"prp_"}`:                          "/v1/proposals/prp_",
		`{"proposal_id":"not-a-proposal-id"}`:             "/v1/proposals/not-a-proposal-id",
		`{"proposal_id":"dec_SYNTHETIC01"}`:               "/v1/proposals/dec_SYNTHETIC01",
		`{"proposal_id":"../admin"}`:                      "/v1/proposals/..%2Fadmin",
		`{"proposal_id":"prp_A/B"}`:                       "/v1/proposals/prp_A%2FB",
		`{"proposal_id":"prp_A?x=1"}`:                     "/v1/proposals/prp_A%3Fx=1",
		`{"proposal_id":"prp_A#x"}`:                       "/v1/proposals/prp_A%23x",
		`{"proposal_id":""}`:                              "/v1/proposals/",
		`{"proposal_id":"prp_AB","x":1}`:                  "/v1/proposals/%7B%22proposal_id%22:%22prp_AB%22%2C%22x%22:1%7D",
		`{"proposal_id":7}`:                               "/v1/proposals/%7B%22proposal_id%22:7%7D",
		`{}`:                                              "/v1/proposals/%7B%7D",
		`null`:                                            "/v1/proposals/null",
		`{"proposal_id":"prp_AB","proposal_id":"prp_CD"}`: "/v1/proposals/%7B%22proposal_id%22:%22prp_AB%22%2C%22proposal_id%22:%22prp_CD%22%7D",
	}
	for args, path := range cases {
		core := &stubCore{status: 404, reply: errorEnvelope}
		h := newFacade(t, core, nil)
		rec := rpc(t, h, call(statusTool, args), creds())
		forwardedOnce(t, args, core, rec.Body.Bytes(), http.MethodGet, path, []byte{})
	}
}

// What is not a tool call stays the facade's: a JSON-RPC message that repeats one of its own members (the envelope, or the params object's name or arguments) is
// ambiguous before any tool is chosen, so it is a parse error and nothing reaches the core (A1490 D3 step 4). A repeated member inside the arguments is not this.
func TestARepeatedMemberOfTheMessageItselfIsAParseError(t *testing.T) {
	for _, body := range []string{
		`{"jsonrpc":"2.0","id":7,"id":8,"method":"tools/call","params":{"name":"propose_action","arguments":` + oddArgs + `}}`,
		`{"jsonrpc":"2.0","id":7,"method":"tools/call","params":{"name":"propose_action","name":"get_proposal_status","arguments":` + oddArgs + `}}`,
		`{"jsonrpc":"2.0","id":7,"method":"tools/call","params":{"name":"propose_action","arguments":{"request_id":"x"},"arguments":` + oddArgs + `}}`,
		`{"jsonrpc":"2.0","id":7,"method":"tools/call","params":{"name":"propose_action","_meta":{"a":1,"a":2},"arguments":` + oddArgs + `}}`,
		"{\"jsonrpc\":\"2.0\",\"id\":7,\"method\":\"tools/call\",\"params\":{\"name\":\"propose_action\",\"_meta\":{\"a\":\"\xff\"},\"arguments\":" + oddArgs + "}}",
	} {
		core := &stubCore{status: 200, reply: replyAllow}
		h := newFacade(t, core, nil)
		rec := rpc(t, h, body, creds())
		r := decode(t, rec)
		if r.Error == nil || r.Error.Code != codeParseError || rec.Code != http.StatusBadRequest {
			t.Fatalf("body %q: want a parse error, got %d %s", body, rec.Code, rec.Body.String())
		}
		if core.n() != 0 {
			t.Fatalf("body %q reached the core", body)
		}
	}
}
