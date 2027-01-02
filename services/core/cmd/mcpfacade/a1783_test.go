package main

// A1783 (the Architect, 22 Dec 2026): NOEMA_MCP_MAX_REPLY_BYTES has no default and no invented number. When it is unset the facade starts, forwards every tool call
// to the core exactly as before (A1682: the facade refuses no tool call; the core records it), and never passes the core's reply on: the agent gets the facade's
// own tool error, which carries no number and nothing of the reply, and says the state is not known and this is not success (fail closed, as the Limits do). When it
// is set, nothing changes. initialize, ping and tools/list read no core reply and are answered as before. SYNTHETIC.

import (
	"encoding/json"
	"net/http"
	"regexp"
	"strings"
	"testing"
)

var digitRe = regexp.MustCompile(`[0-9]`)

// unboundedFacade is newFacade with NOEMA_MCP_MAX_REPLY_BYTES unset.
func unboundedFacade(t *testing.T, core *stubCore) http.Handler {
	t.Helper()
	srv := mtlsServer(t, core)
	env := validEnv()
	env[EnvCoreBaseURL] = srv.URL
	delete(env, EnvMaxReplyBytes)
	s, err := loadSettings(getenvOf(env))
	if err != nil {
		t.Fatalf("A1783: the facade must start without %s: %v", EnvMaxReplyBytes, err)
	}
	return newHandler(s, newClient(s))
}

// assertNotPassedOn checks the facade's own tool error: no structured content, one text item that names the unconfigured bound, holds no number and nothing of reply.
func assertNotPassedOn(t *testing.T, name string, raw []byte, tr toolResult, reply string) {
	t.Helper()
	if !tr.IsError || len(tr.StructuredContent) != 0 || len(tr.Content) != 1 {
		t.Fatalf("%s: want the facade's one tool error without the core's reply, got %+v", name, tr)
	}
	text := tr.Content[0].Text
	if !strings.Contains(text, "reply bound is not configured") || !strings.Contains(text, "not success") || digitRe.MatchString(text) {
		t.Fatalf("%s: the tool error must say the reply bound is not configured and this is not success, with no number: %q", name, text)
	}
	if strings.Contains(string(raw), "SYNTHETIC") || strings.Contains(string(raw), coreStatusMeta) || strings.Contains(string(raw), reply) {
		t.Fatalf("%s: something of the core's reply was passed on: %s", name, raw)
	}
}

func TestA1783TheFacadeStartsWithoutTheReplyBound(t *testing.T) {
	env := validEnv()
	delete(env, EnvMaxReplyBytes)
	if _, err := loadSettings(getenvOf(env)); err != nil {
		t.Fatalf("A1783: the facade must start without %s: %v", EnvMaxReplyBytes, err)
	}
}

// Unset: each tool call reaches the core exactly once, with the caller's bytes and headers, and no reply (an ALLOW, a refusal, a status read) is passed on.
func TestA1783WithoutTheReplyBoundTheCallIsForwardedAndNoReplyIsPassedOn(t *testing.T) {
	cases := []struct {
		name, tool, args, reply, method, path string
		status                                int
	}{
		{"an ALLOW", proposeTool, oddArgs, replyAllow, http.MethodPost, "/v1/proposals", 200},
		{"a DENY", proposeTool, oddArgs, replyDeny, http.MethodPost, "/v1/proposals", 200},
		{"a refusal", proposeTool, oddArgs, errorEnvelope, http.MethodPost, "/v1/proposals", 401},
		{"a status read", statusTool, `{"proposal_id":"prp_SYNTHETIC01"}`, replyAllow, http.MethodGet, "/v1/proposals/prp_SYNTHETIC01", 200},
	}
	for _, c := range cases {
		core := &stubCore{status: c.status, reply: c.reply}
		rec := rpc(t, unboundedFacade(t, core), call(c.tool, c.args), creds())
		got := core.last(t)
		if got.method != c.method || got.path != c.path {
			t.Fatalf("%s: the core got %s %s", c.name, got.method, got.path)
		}
		if c.method == http.MethodPost && string(got.body) != oddArgs {
			t.Fatalf("%s: the arguments were not forwarded as sent: %q", c.name, got.body)
		}
		if !equalStrings(got.header.Values("Authorization"), []string{testToken}) || !equalStrings(got.header.Values(signatureHeader), []string{testSig}) {
			t.Fatalf("%s: the credential headers were not forwarded exactly", c.name)
		}
		assertNotPassedOn(t, c.name, rec.Body.Bytes(), result(t, rec), c.reply)
	}
}

// Set: unchanged, the core's reply is the tool result.
func TestA1783WithTheReplyBoundTheReplyIsPassedOnAsBefore(t *testing.T) {
	core := &stubCore{status: 200, reply: replyAllow}
	tr := result(t, rpc(t, newFacade(t, core, nil), call(proposeTool, oddArgs), creds()))
	if tr.IsError || string(tr.StructuredContent) != replyAllow || core.n() != 1 {
		t.Fatalf("with the bound set the reply must pass as before: %+v", tr)
	}
}

// initialize, ping and tools/list read no core reply: unchanged when the bound is unset, and none reaches the core.
func TestA1783TheLocalMethodsAreUnchangedWithoutTheReplyBound(t *testing.T) {
	core := &stubCore{status: 200, reply: replyAllow}
	h := unboundedFacade(t, core)
	hdr := http.Header{"Mcp-Protocol-Version": {testVer}}
	for _, m := range []string{"initialize", "ping", "tools/list"} {
		rec := rpc(t, h, `{"jsonrpc":"2.0","id":1,"method":"`+m+`"}`, hdr)
		var r response
		if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &r) != nil || r.Error != nil || len(r.Result) == 0 {
			t.Fatalf("%s without the reply bound: HTTP %d %s", m, rec.Code, rec.Body.String())
		}
	}
	if core.n() != 0 {
		t.Fatalf("a local method reached the core")
	}
}

// The same over the real listener (mutual TLS, as run serves it): forwarded once, not passed on.
func TestA1783RealFacadeWithoutTheReplyBound(t *testing.T) {
	core := &stubCore{status: 200, reply: replyAllow}
	url := startFacadeWith(t, core, func(env map[string]string) { delete(env, EnvMaxReplyBytes) })
	status, body := post(t, url, call(proposeTool, oddArgs), creds())
	if got := core.last(t); string(got.body) != oddArgs {
		t.Fatalf("the call was not forwarded as sent: %q", got.body)
	}
	assertNotPassedOn(t, "the real facade", body, toolResultOf(t, status, body), replyAllow)
}
