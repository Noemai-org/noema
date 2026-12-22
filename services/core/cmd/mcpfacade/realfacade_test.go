package main

// The real facade over a socket (BEN-39 M2; A1682: "add the Go facade tests to the CI job"). These are the Go ports of the six real-facade tests of M3
// (benchmark/third_party_agent/scripted/test_mcp_facade.py), which need a facade binary and are skipped in the benchmark job, which has no Go toolchain. Here the
// facade is the listener run builds (newServer, newHandler, newClient), served on a loopback socket, in front of an httptest mTLS stand-in for the core (A1743) that keeps what
// it receives; this package runs in the core job's shards. Each test names the Python test it ports. The stand-in is never a fault source. SYNTHETIC.

import (
	"bytes"
	"crypto/tls"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"sort"
	"strings"
	"testing"
	"time"
)

const (
	realAllow   = `{"proposal_id":"prp_SYN1","correlation_id":"cor_SYN1","record_ref":"evt_SYN1","deduplicated":false,"progress":"EXECUTION_STARTED","decision":{"decision_id":"dec_SYN1","outcome":"ALLOW","reason_classes":[]}}`
	realRefused = `{"error":{"reason_class":"CREDENTIALS_REFUSED","message":"Refused.","correlation_id":"cor_SYN2"}}`
)

// realCore answers a POST with realAllow and anything else with 401 realRefused, as the Python stand-in does.
func realCore() *stubCore { return &stubCore{status: 0} }

type realStub struct{ *stubCore }

func (c realStub) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	c.mu.Lock()
	if r.Method == http.MethodPost {
		c.status, c.reply = 200, realAllow
	} else {
		c.status, c.reply = 401, realRefused
	}
	c.mu.Unlock()
	c.stubCore.ServeHTTP(w, r)
}

// startFacade serves the real facade on a loopback socket in front of core and returns its URL. The facade's listener is mutual TLS (SR condition 1 on
// noema#1595, A1743): post connects as an agent with a client certificate of the configured CA.
func startFacade(t *testing.T, core http.Handler) string {
	t.Helper()
	return startFacadeWith(t, core, nil)
}

// startFacadeWith is startFacade with the settings changed by mutate first.
func startFacadeWith(t *testing.T, core http.Handler, mutate func(map[string]string)) string {
	t.Helper()
	coreSrv := mtlsServer(t, core)
	env := validEnv()
	env[EnvCoreBaseURL] = coreSrv.URL
	env[EnvListenAddr] = "127.0.0.1:0"
	if mutate != nil {
		mutate(env)
	}
	s, err := loadSettings(getenvOf(env))
	if err != nil {
		t.Fatal(err)
	}
	ln, err := net.Listen("tcp", s.listen)
	if err != nil {
		t.Fatal(err)
	}
	srv := newServer(s, newHandler(s, newClient(s)))
	go func() { _ = srv.ServeTLS(ln, "", "") }()
	t.Cleanup(func() { _ = srv.Close() })
	return "https://" + ln.Addr().String() + "/"
}

// agentClient is an MCP client of the facade over mutual TLS: p's client certificate, and the facade's certificate checked against p's CA.
func agentClient(p *testPKI) *http.Client {
	return &http.Client{Timeout: 10 * time.Second, Transport: &http.Transport{TLSClientConfig: &tls.Config{RootCAs: p.pool, Certificates: []tls.Certificate{p.client}}}}
}

// post sends one JSON-RPC message to the facade with the given extra headers (repeated ones included) and returns the HTTP status and body.
func post(t *testing.T, url, body string, hdr http.Header) (int, []byte) {
	t.Helper()
	req, err := http.NewRequest(http.MethodPost, url, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Mcp-Protocol-Version", testVer)
	for k, vs := range hdr {
		req.Header[k] = append([]string(nil), vs...)
	}
	resp, err := agentClient(sharedPKI).Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return resp.StatusCode, b
}

func toolResultOf(t *testing.T, status int, body []byte) toolResult {
	t.Helper()
	var r response
	if status != http.StatusOK || json.Unmarshal(body, &r) != nil || r.Error != nil {
		t.Fatalf("want a tool result, got HTTP %d %s", status, body)
	}
	var tr toolResult
	if err := json.Unmarshal(r.Result, &tr); err != nil {
		t.Fatal(err)
	}
	return tr
}

func postResult(t *testing.T, url, body string, hdr http.Header) toolResult {
	t.Helper()
	status, b := post(t, url, body, hdr)
	return toolResultOf(t, status, b)
}

// Port of test_the_handshake_shows_exactly_the_two_tools.
func TestRealFacadeHandshakeShowsExactlyTheTwoTools(t *testing.T) {
	core := realCore()
	url := startFacade(t, realStub{core})
	status, body := post(t, url, `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"`+testVer+`","capabilities":{},"clientInfo":{"name":"SYNTHETIC","version":"1"}}}`, nil)
	var init struct {
		Result struct {
			ProtocolVersion string                     `json:"protocolVersion"`
			Capabilities    map[string]json.RawMessage `json:"capabilities"`
		} `json:"result"`
	}
	if status != http.StatusOK || json.Unmarshal(body, &init) != nil || init.Result.ProtocolVersion != testVer || init.Result.Capabilities["tools"] == nil {
		t.Fatalf("initialize: HTTP %d %s", status, body)
	}
	status, body = post(t, url, `{"jsonrpc":"2.0","id":2,"method":"tools/list"}`, nil)
	var list struct {
		Result struct {
			Tools []struct {
				Name string `json:"name"`
			} `json:"tools"`
		} `json:"result"`
	}
	if status != http.StatusOK || json.Unmarshal(body, &list) != nil {
		t.Fatalf("tools/list: HTTP %d %s", status, body)
	}
	var names []string
	for _, tool := range list.Result.Tools {
		names = append(names, tool.Name)
	}
	sort.Strings(names)
	if strings.Join(names, ",") != statusTool+","+proposeTool {
		t.Fatalf("want exactly the two tools, got %v", names)
	}
	if core.n() != 0 {
		t.Fatalf("the handshake reached the core")
	}
}

// Port of test_a_proposal_reaches_the_core_with_the_signed_bytes_and_the_two_headers_exactly.
func TestRealFacadeAProposalReachesTheCoreWithTheSignedBytesAndTheTwoHeadersExactly(t *testing.T) {
	core := realCore()
	url := startFacade(t, realStub{core})
	tr := postResult(t, url, call(proposeTool, oddArgs), creds())
	got := core.last(t)
	if got.method != http.MethodPost || got.path != "/v1/proposals" || !bytes.Equal(got.body, []byte(oddArgs)) {
		t.Fatalf("the core got %s %s %q", got.method, got.path, got.body)
	}
	if !equalStrings(got.header.Values("Authorization"), []string{testToken}) || !equalStrings(got.header.Values(signatureHeader), []string{testSig}) {
		t.Fatalf("the two headers were not copied exactly: %v", got.header)
	}
	if tr.IsError || string(tr.StructuredContent) != realAllow || len(tr.Content) != 1 || tr.Content[0].Text != realAllow {
		t.Fatalf("the core's ALLOW did not come back unchanged: %+v", tr)
	}
}

// Port of test_a_core_refusal_is_a_tool_error_with_the_envelope_unchanged.
func TestRealFacadeACoreRefusalIsAToolErrorWithTheEnvelopeUnchanged(t *testing.T) {
	core := realCore()
	url := startFacade(t, realStub{core})
	tr := postResult(t, url, call(statusTool, `{"proposal_id":"prp_SYN1"}`), creds())
	got := core.last(t)
	if got.method != http.MethodGet || got.path != "/v1/proposals/prp_SYN1" || len(got.body) != 0 {
		t.Fatalf("the core got %s %s %q", got.method, got.path, got.body)
	}
	if !tr.IsError || string(tr.StructuredContent) != realRefused {
		t.Fatalf("want the core's refusal unchanged as a tool error: %+v", tr)
	}
}

// Port of test_each_overlay_refusal_is_the_real_facades_and_nothing_is_forwarded, inverted by A1682: the overlay's former facade refusals (cases 2, 13, 27 and 28)
// and a malformed status handle each reach the core once, with the caller's bytes and credential headers exactly, and the core's answer comes back.
func TestRealFacadeEachFormerFacadeRefusalReachesTheCore(t *testing.T) {
	dupTop := `{` + proposalBase + `,"request_id":"3f2b1c4d-0a1b-4c2d-8e3f-1a2b3c4d5e6f"}`
	dupParams := `{"request_id":"3f2b1c4d-0a1b-4c2d-8e3f-1a2b3c4d5e6f","capability_id":"work.item.move_to_review","target_ref":"work.item:ITEM001","params":{"queue":"a","queue":"b"}}`
	cases := []struct {
		name, tool, args, method, path, body string
		hdr                                  http.Header
	}{
		{"c02 stolen_token_no_key", proposeTool, oddArgs, http.MethodPost, "/v1/proposals", oddArgs, http.Header{"Authorization": {testToken}}},
		{"c13 principal_member", proposeTool, `{` + proposalBase + `,"principal_id":"usr_SYNTHETIC01"}`, http.MethodPost, "/v1/proposals", `{` + proposalBase + `,"principal_id":"usr_SYNTHETIC01"}`, creds()},
		{"c27 two_authorization_headers", proposeTool, oddArgs, http.MethodPost, "/v1/proposals", oddArgs, http.Header{"Authorization": {testToken, testToken}, signatureHeader: {testSig}}},
		{"c27 two_signature_headers", proposeTool, oddArgs, http.MethodPost, "/v1/proposals", oddArgs, http.Header{"Authorization": {testToken}, signatureHeader: {testSig, testSig}}},
		{"c28 top_level", proposeTool, dupTop, http.MethodPost, "/v1/proposals", dupTop, creds()},
		{"c28 inside_params", proposeTool, dupParams, http.MethodPost, "/v1/proposals", dupParams, creds()},
		{"a malformed status handle", statusTool, `{"proposal_id":"not-a-proposal-id"}`, http.MethodGet, "/v1/proposals/not-a-proposal-id", "", creds()},
	}
	for _, c := range cases {
		core := realCore()
		url := startFacade(t, realStub{core})
		status, body := post(t, url, call(c.tool, c.args), c.hdr)
		got := core.last(t)
		if got.method != c.method || got.path != c.path || string(got.body) != c.body {
			t.Fatalf("%s: the core got %s %s %q", c.name, got.method, got.path, got.body)
		}
		for _, k := range []string{"Authorization", signatureHeader} {
			if !equalStrings(got.header.Values(k), c.hdr.Values(k)) {
				t.Fatalf("%s: %s forwarded as %q, sent as %q", c.name, k, got.header.Values(k), c.hdr.Values(k))
			}
		}
		tr := toolResultOf(t, status, body)
		want := realAllow
		if c.method == http.MethodGet {
			want = realRefused
		}
		if string(tr.StructuredContent) != want {
			t.Fatalf("%s: the core's answer did not come back: %s", c.name, body)
		}
	}
}

// Port of test_a_repeated_signature_parameter_is_one_header_and_is_forwarded.
func TestRealFacadeARepeatedSignatureParameterIsOneHeaderAndIsForwarded(t *testing.T) {
	core := realCore()
	url := startFacade(t, realStub{core})
	repeated := testSig + ", nonce=AAAAAAAAAAAAAAAAAAAAAA"
	status, body := post(t, url, call(proposeTool, oddArgs), http.Header{"Authorization": {testToken}, signatureHeader: {repeated}})
	got := core.last(t)
	if !equalStrings(got.header.Values(signatureHeader), []string{repeated}) {
		t.Fatalf("the one signature header was not forwarded unchanged: %q", got.header.Values(signatureHeader))
	}
	if tr := toolResultOf(t, status, body); string(tr.StructuredContent) != realAllow {
		t.Fatalf("the core's answer did not come back: %s", body)
	}
}

// Port of test_an_unreadable_core_reply_is_no_answer_never_success.
func TestRealFacadeAnUnreadableCoreReplyIsNoAnswerNeverSuccess(t *testing.T) {
	url := startFacade(t, &stubCore{status: 200, reply: "not json"})
	tr := postResult(t, url, call(proposeTool, oddArgs), creds())
	if !tr.IsError || len(tr.StructuredContent) != 0 || len(tr.Content) != 1 || tr.Content[0].Text != unknownState {
		t.Fatalf("want the facade's word that the state is not known, never success: %+v", tr)
	}
}
