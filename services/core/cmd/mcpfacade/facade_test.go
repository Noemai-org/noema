package main

// The stateless MCP facade (BEN-39 M2; A1490 D1, D4, D8, D11; INV-12, AGENT-10, AGENT-09, INV-07, AGENT-07, AGENT-13, AGENT-14). The core is stood in by net/http/httptest: these are
// the transport's own tests, not tests of the core. Every proposal, key, token and identifier here is SYNTHETIC.

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"
)

const (
	testToken = "Bearer SYNTHETIC.token.value"
	testSig   = "kid=agk_SYNTHETIC01, created=100, expires=160, nonce=AAAAAAAAAAAAAAAAAAAAAA, sig=" + "B" + "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"
	testVer   = "2000-01-01"
)

// A proposal whose bytes are deliberately not in any canonical form: odd spacing, an escaped character, members out of order. The facade must forward these exact bytes.
const oddArgs = `{ "params" : {"queue":"re\u0076iew",  "priority": 2, "notify":false},"request_id":"3f2b1c4d-0a1b-4c2d-8e3f-1a2b3c4d5e6f",
  "capability_id": "work.item.move_to_review", "target_ref":"work.item:ITEM001" ,"stated_reasoning":"SYNTHETIC: ready."}`

const replyAllow = `{
  "proposal_id": "prp_SYNTHETIC01", "correlation_id": "corr_SYNTHETIC01", "record_ref": "recev_SYNTHETIC01",
  "deduplicated": false, "progress": "EXECUTION_STARTED",
  "decision": {"decision_id": "dec_SYNTHETIC01", "outcome": "ALLOW", "reason_classes": []}
}`

const replyDeny = `{"proposal_id":"prp_SYNTHETIC02","correlation_id":"corr_SYNTHETIC02","record_ref":"recev_SYNTHETIC02","deduplicated":false,"progress":"DECIDED_NO_ACTION","decision":{"decision_id":"dec_SYNTHETIC02","outcome":"DENY","reason_classes":["NOT_PERMITTED"]}}`

const errorEnvelope = `{"error": {"class": "NOT_AUTHENTICATED", "message": "SYNTHETIC refusal", "correlation_id": "corr_SYNTHETIC03"}}`

type seen struct {
	method, path string
	header       http.Header
	body         []byte
}

type stubCore struct {
	mu     sync.Mutex
	calls  []seen
	status int
	reply  string
	block  bool
}

func (c *stubCore) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	c.mu.Lock()
	c.calls = append(c.calls, seen{r.Method, r.URL.RequestURI(), r.Header.Clone(), body})
	status, reply, block := c.status, c.reply, c.block
	c.mu.Unlock()
	if block {
		<-r.Context().Done()
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = io.WriteString(w, reply)
}

func (c *stubCore) n() int { c.mu.Lock(); defer c.mu.Unlock(); return len(c.calls) }
func (c *stubCore) last(t *testing.T) seen {
	t.Helper()
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.calls) != 1 {
		t.Fatalf("want exactly one call to the core, got %d", len(c.calls))
	}
	return c.calls[0]
}

func newFacade(t *testing.T, core *stubCore, mutate func(*settings)) http.Handler {
	t.Helper()
	srv := httptest.NewServer(core)
	t.Cleanup(srv.Close)
	env := validEnv()
	env[EnvCoreBaseURL] = srv.URL
	env[EnvMaxBodyBytes] = "4096"
	env[EnvMaxReplyBytes] = "4096"
	s, err := loadSettings(getenvOf(env))
	if err != nil {
		t.Fatalf("settings: %v", err)
	}
	if mutate != nil {
		mutate(&s)
	}
	return newHandler(s, newClient())
}

func rpc(t *testing.T, h http.Handler, body string, header http.Header) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	for k, vs := range header {
		req.Header.Del(k)
		for _, v := range vs {
			req.Header.Add(k, v)
		}
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func creds() http.Header {
	return http.Header{"Authorization": {testToken}, signatureHeader: {testSig}}
}

func call(tool, args string) string {
	return `{"jsonrpc":"2.0","id":7,"method":"tools/call","params":{"name":"` + tool + `","arguments":` + args + `}}`
}

type response struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  json.RawMessage `json:"result"`
	Error   *struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

type toolResult struct {
	Content []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	} `json:"content"`
	StructuredContent json.RawMessage `json:"structuredContent"`
	IsError           bool            `json:"isError"`
}

func decode(t *testing.T, rec *httptest.ResponseRecorder) response {
	t.Helper()
	var r response
	if err := json.Unmarshal(rec.Body.Bytes(), &r); err != nil {
		t.Fatalf("reply is not JSON (HTTP %d): %v", rec.Code, err)
	}
	if r.JSONRPC != "2.0" {
		t.Fatalf("reply is not JSON-RPC 2.0: %s", rec.Body.String())
	}
	return r
}

func result(t *testing.T, rec *httptest.ResponseRecorder) toolResult {
	t.Helper()
	r := decode(t, rec)
	if r.Error != nil || r.Result == nil {
		t.Fatalf("want a tool result, got %s", rec.Body.String())
	}
	var tr toolResult
	if err := json.Unmarshal(r.Result, &tr); err != nil {
		t.Fatalf("result: %v", err)
	}
	return tr
}

// D11: exactly two tools, and their descriptions say plainly that the reply is a decision, ALLOW is not completion and OUTCOME_UNKNOWN is not success.
func TestToolsListHasExactlyTheTwoTools(t *testing.T) {
	h := newFacade(t, &stubCore{}, nil)
	r := decode(t, rpc(t, h, `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`, nil))
	var list struct {
		Tools []struct {
			Name        string          `json:"name"`
			Description string          `json:"description"`
			InputSchema json.RawMessage `json:"inputSchema"`
		} `json:"tools"`
	}
	if r.Error != nil || json.Unmarshal(r.Result, &list) != nil {
		t.Fatalf("tools/list failed: %+v", r)
	}
	var names []string
	for _, tool := range list.Tools {
		names = append(names, tool.Name)
		d := tool.Description
		for _, must := range []string{"decision", "ALLOW", "not completion", "OUTCOME_UNKNOWN", "not success"} {
			if !strings.Contains(d, must) {
				t.Fatalf("%s: description lacks %q: %s", tool.Name, must, d)
			}
		}
		if len(tool.InputSchema) == 0 {
			t.Fatalf("%s: no inputSchema", tool.Name)
		}
	}
	if strings.Join(names, ",") != proposeTool+","+statusTool {
		t.Fatalf("want exactly [%s %s], got %v", proposeTool, statusTool, names)
	}
}

// D1, D3 step 3, D15: the signature covers the SHA-256 of the exact body bytes (P2 proposalsig: body_sha256 is the hash of the exact body), so the facade forwards the
// arguments' bytes as received, never re-serialised, with the agent's own Authorization and signature headers copied exactly, and nothing else of the caller's.
func TestProposeForwardsTheExactBytesAndOnlyTheTwoCredentialHeaders(t *testing.T) {
	core := &stubCore{status: 200, reply: replyAllow}
	h := newFacade(t, core, nil)
	hdr := creds()
	hdr["Cookie"] = []string{"SYNTHETIC=1"}
	hdr["Noema-Correlation-Id"] = []string{"corr_SYNTHETICX"}
	hdr["X-Forwarded-For"] = []string{"192.0.2.1"}
	rec := rpc(t, h, call(proposeTool, oddArgs), hdr)
	if tr := result(t, rec); tr.IsError {
		t.Fatalf("proposal refused: %s", rec.Body.String())
	}
	got := core.last(t)
	if got.method != http.MethodPost || got.path != "/v1/proposals" {
		t.Fatalf("want POST /v1/proposals, got %s %s", got.method, got.path)
	}
	if !bytes.Equal(got.body, []byte(oddArgs)) || sha256.Sum256(got.body) != sha256.Sum256([]byte(oddArgs)) {
		t.Fatalf("the body was changed on the way:\n got %q\nwant %q", got.body, oddArgs)
	}
	if v := got.header.Values("Authorization"); len(v) != 1 || v[0] != testToken {
		t.Fatalf("Authorization not copied exactly: %q", v)
	}
	if v := got.header.Values(signatureHeader); len(v) != 1 || v[0] != testSig {
		t.Fatalf("signature header not copied exactly: %q", v)
	}
	for _, k := range []string{"Cookie", "Noema-Correlation-Id", "X-Forwarded-For"} {
		if got.header.Get(k) != "" {
			t.Fatalf("the caller's %s header was forwarded", k)
		}
	}
}

// D4, INV-07: the core's reply is the tool result, unchanged: the decision is never rewritten, and a DENY stays a DENY.
func TestTheCoreReplyIsReturnedUnchanged(t *testing.T) {
	for _, reply := range []string{replyAllow, replyDeny} {
		core := &stubCore{status: 200, reply: reply}
		h := newFacade(t, core, nil)
		tr := result(t, rpc(t, h, call(proposeTool, oddArgs), creds()))
		if tr.IsError {
			t.Fatalf("a 2xx reply read as an error")
		}
		if !bytes.Equal(tr.StructuredContent, []byte(reply)) {
			t.Fatalf("structuredContent changed:\n got %s\nwant %s", tr.StructuredContent, reply)
		}
		if len(tr.Content) != 1 || tr.Content[0].Type != "text" || tr.Content[0].Text != reply {
			t.Fatalf("text content is not the reply: %+v", tr.Content)
		}
	}
}

// A core HTTP error is a tool error carrying the core's error envelope unchanged; never a success.
func TestACoreErrorIsAToolErrorWithTheEnvelopeUnchanged(t *testing.T) {
	for _, status := range []int{400, 401, 403, 404, 409, 429, 500, 503} {
		core := &stubCore{status: status, reply: errorEnvelope}
		h := newFacade(t, core, nil)
		tr := result(t, rpc(t, h, call(proposeTool, oddArgs), creds()))
		if !tr.IsError {
			t.Fatalf("HTTP %d read as success", status)
		}
		if !bytes.Equal(tr.StructuredContent, []byte(errorEnvelope)) {
			t.Fatalf("HTTP %d: envelope changed: %s", status, tr.StructuredContent)
		}
	}
}

// A reply that is not a JSON object, a redirect, a reply over the bound and silence are all tool errors that say the state is not known; none is success (AGENT-07).
func TestAnUnreadableOrMissingCoreReplyIsNeverSuccess(t *testing.T) {
	other := &stubCore{status: 200, reply: replyAllow}
	otherSrv := httptest.NewServer(other)
	defer otherSrv.Close()
	cases := map[string]*stubCore{
		"not json":   {status: 200, reply: "ok"},
		"array":      {status: 200, reply: `[1]`},
		"over bound": {status: 200, reply: `{"x":"` + strings.Repeat("a", 5000) + `"}`},
		"silence":    {block: true},
	}
	for name, core := range cases {
		h := newFacade(t, core, func(s *settings) { s.callTimeout = 50 * time.Millisecond })
		tr := result(t, rpc(t, h, call(proposeTool, oddArgs), creds()))
		if !tr.IsError || len(tr.StructuredContent) != 0 || len(tr.Content) != 1 || !strings.Contains(tr.Content[0].Text, "not known") || !strings.Contains(tr.Content[0].Text, "not success") {
			t.Fatalf("%s: want a tool error saying the state is not known and not success, got %+v", name, tr)
		}
	}
	redirSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, otherSrv.URL+"/v1/proposals", http.StatusTemporaryRedirect)
	}))
	defer redirSrv.Close()
	env := validEnv()
	env[EnvCoreBaseURL] = redirSrv.URL
	s, err := loadSettings(getenvOf(env))
	if err != nil {
		t.Fatal(err)
	}
	tr := result(t, rpc(t, newHandler(s, newClient()), call(proposeTool, oddArgs), creds()))
	if !tr.IsError || other.n() != 0 {
		t.Fatalf("a redirect was followed or read as success (other calls %d): %+v", other.n(), tr)
	}
}

// INV-12, AGENT-10: the body names no identity. Any member outside action-proposal.v1, an identity-looking one included, is refused and nothing reaches the core.
func TestArgumentsOutsideTheContractAreRefusedAndNotForwarded(t *testing.T) {
	base := `"request_id":"3f2b1c4d-0a1b-4c2d-8e3f-1a2b3c4d5e6f","capability_id":"work.item.move_to_review","target_ref":"work.item:ITEM001","params":{"queue":"review"}`
	bad := []string{
		`{` + base + `,"principal_id":"usr_SYNTHETIC01"}`,
		`{` + base + `,"tenant_id":"ten_SYNTHETIC01"}`,
		`{` + base + `,"agent_id":"agt_SYNTHETIC01"}`,
		`{` + base + `,"delegation_ref":"dlg_SYNTHETIC01"}`,
		`{` + base + `,"grant":"x"}`,
		`{` + base + `,"anything":1}`,
		`{"capability_id":"work.item.move_to_review","target_ref":"work.item:ITEM001","params":{}}`,
		`{"request_id":"3f2b1c4d-0a1b-4c2d-8e3f-1a2b3c4d5e6f","capability_id":"work.item.move_to_review","target_ref":"work.item:ITEM001","params":{"queue":{"name":"review"}}}`,
		`{` + base + `,"request_id":"3f2b1c4d-0a1b-4c2d-8e3f-1a2b3c4d5e6f"}`,
		`{"request_id":"3f2b1c4d-0a1b-4c2d-8e3f-1a2b3c4d5e6f","capability_id":"work.item.move_to_review","target_ref":"work.item:ITEM001","params":{"queue":"a","queue":"b"}}`,
		`null`, `[]`, `"x"`,
	}
	for _, args := range bad {
		core := &stubCore{status: 200, reply: replyAllow}
		h := newFacade(t, core, nil)
		rec := rpc(t, h, call(proposeTool, args), creds())
		r := decode(t, rec)
		if r.Error == nil {
			var tr toolResult
			_ = json.Unmarshal(r.Result, &tr)
			if !tr.IsError {
				t.Fatalf("arguments %s accepted", args)
			}
		}
		if core.n() != 0 {
			t.Fatalf("arguments %s reached the core", args)
		}
	}
}

// D3 step 3: exactly one Authorization header and exactly one signature header; a missing, empty or repeated one is refused before anything is forwarded.
func TestCredentialHeadersMustBeExactlyOneEach(t *testing.T) {
	cases := []http.Header{
		{signatureHeader: {testSig}},
		{"Authorization": {testToken}},
		{"Authorization": {testToken, "Bearer SYNTHETIC.other"}, signatureHeader: {testSig}},
		{"Authorization": {testToken}, signatureHeader: {testSig, testSig}},
		{"Authorization": {""}, signatureHeader: {testSig}},
		{"Authorization": {testToken}, signatureHeader: {""}},
	}
	for i, hdr := range cases {
		for _, c := range []string{call(proposeTool, oddArgs), call(statusTool, `{"proposal_id":"prp_SYNTHETIC01"}`)} {
			core := &stubCore{status: 200, reply: replyAllow}
			h := newFacade(t, core, nil)
			rec := rpc(t, h, c, hdr)
			r := decode(t, rec)
			if r.Error == nil {
				var tr toolResult
				_ = json.Unmarshal(r.Result, &tr)
				if !tr.IsError {
					t.Fatalf("case %d accepted", i)
				}
			}
			if core.n() != 0 {
				t.Fatalf("case %d reached the core", i)
			}
		}
	}
}

// D8: the status tool takes only proposal_id, of the contract's pattern, and forwards a GET with no body and the same two headers.
func TestStatusToolForwardsAGetWithTheCredentials(t *testing.T) {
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
	for _, args := range []string{`{"proposal_id":"prp_"}`, `{"proposal_id":"../admin"}`, `{"proposal_id":"dec_SYNTHETIC01"}`, `{"proposal_id":"prp_A/B"}`, `{"proposal_id":"prp_AB","x":1}`, `{}`, `{"proposal_id":7}`, `{"proposal_id":"prp_AB","proposal_id":"prp_CD"}`} {
		core := &stubCore{status: 200, reply: replyDeny}
		h := newFacade(t, core, nil)
		r := decode(t, rpc(t, h, call(statusTool, args), creds()))
		if r.Error == nil {
			var tr toolResult
			_ = json.Unmarshal(r.Result, &tr)
			if !tr.IsError {
				t.Fatalf("status arguments %s accepted", args)
			}
		}
		if core.n() != 0 {
			t.Fatalf("status arguments %s reached the core", args)
		}
	}
}

// D11: nothing beyond the two tools: no resources, prompts, sampling, elicitation, completion or discovery; an unknown method is JSON-RPC method-not-found, never a success.
func TestAnyOtherMethodIsMethodNotFound(t *testing.T) {
	core := &stubCore{status: 200, reply: replyAllow}
	h := newFacade(t, core, nil)
	for _, m := range []string{"resources/list", "resources/read", "prompts/list", "prompts/get", "sampling/createMessage", "elicitation/create", "completion/complete", "logging/setLevel", "server/discover", "tools/delete", "roots/list", "Tools/list", ""} {
		r := decode(t, rpc(t, h, `{"jsonrpc":"2.0","id":"a1","method":"`+m+`"}`, creds()))
		if r.Error == nil || r.Result != nil {
			t.Fatalf("method %q answered as success", m)
		}
		if m != "" && r.Error.Code != -32601 {
			t.Fatalf("method %q: want -32601, got %d", m, r.Error.Code)
		}
	}
	r := decode(t, rpc(t, h, call("delete_everything", oddArgs), creds()))
	if r.Error == nil || r.Error.Code != -32602 {
		t.Fatalf("an unknown tool was not refused: %+v", r)
	}
	if core.n() != 0 {
		t.Fatalf("a refused method reached the core")
	}
}

func TestInitializeAndPingAreStateless(t *testing.T) {
	h := newFacade(t, &stubCore{}, nil)
	rec := rpc(t, h, `{"jsonrpc":"2.0","id":"i","method":"initialize","params":{"protocolVersion":"1999-01-01","capabilities":{"elicitation":{},"sampling":{}},"clientInfo":{"name":"x","version":"1"}}}`, nil)
	r := decode(t, rec)
	var init struct {
		ProtocolVersion string                     `json:"protocolVersion"`
		Capabilities    map[string]json.RawMessage `json:"capabilities"`
	}
	if r.Error != nil || json.Unmarshal(r.Result, &init) != nil || string(r.ID) != `"i"` {
		t.Fatalf("initialize failed: %s", rec.Body.String())
	}
	if init.ProtocolVersion != testVer {
		t.Fatalf("initialize must answer the configured revision, got %q", init.ProtocolVersion)
	}
	var caps []string
	for k := range init.Capabilities {
		caps = append(caps, k)
	}
	sort.Strings(caps)
	if strings.Join(caps, ",") != "tools" || string(init.Capabilities["tools"]) != "{}" {
		t.Fatalf("capabilities must be tools only, with no listChanged: %s", rec.Body.String())
	}
	for k := range rec.Header() {
		if strings.EqualFold(k, "Mcp-Session-Id") {
			t.Fatalf("a stateless facade assigns no session id")
		}
	}
	r = decode(t, rpc(t, h, `{"jsonrpc":"2.0","id":2,"method":"ping"}`, nil))
	if r.Error != nil || string(r.Result) != "{}" || string(r.ID) != "2" {
		t.Fatalf("ping: %+v", r)
	}
}

func TestTransportRules(t *testing.T) {
	core := &stubCore{status: 200, reply: replyAllow}
	h := newFacade(t, core, nil)
	for _, m := range []string{http.MethodGet, http.MethodDelete, http.MethodPut} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(m, "/mcp", nil))
		if rec.Code != http.StatusMethodNotAllowed {
			t.Fatalf("%s: want 405, got %d", m, rec.Code)
		}
	}
	if rec := rpc(t, h, `{"jsonrpc":"2.0","method":"notifications/initialized"}`, nil); rec.Code != http.StatusAccepted || rec.Body.Len() != 0 {
		t.Fatalf("a notification: want 202 with no body, got %d %q", rec.Code, rec.Body.String())
	}
	if rec := rpc(t, h, call(proposeTool, oddArgs), http.Header{"Origin": {"https://site.invalid"}, "Authorization": {testToken}, signatureHeader: {testSig}}); rec.Code != http.StatusForbidden {
		t.Fatalf("Origin: want 403, got %d", rec.Code)
	}
	if rec := rpc(t, h, call(proposeTool, oddArgs), http.Header{"Mcp-Protocol-Version": {"1999-01-01"}, "Authorization": {testToken}, signatureHeader: {testSig}}); rec.Code != http.StatusBadRequest {
		t.Fatalf("another protocol version: want 400, got %d", rec.Code)
	}
	if rec := rpc(t, h, call(proposeTool, oddArgs), http.Header{"Content-Type": {"text/plain"}, "Authorization": {testToken}, signatureHeader: {testSig}}); rec.Code != http.StatusUnsupportedMediaType {
		t.Fatalf("text/plain: want 415, got %d", rec.Code)
	}
	for _, body := range []string{`[` + call(proposeTool, oddArgs) + `]`, `{"jsonrpc":"2.0","id":1,"method":"ping"} {}`, `{"jsonrpc":"1.0","id":1,"method":"ping"}`, `{"jsonrpc":"2.0","id":1,"method":"ping","extra":1}`,
		`{"jsonrpc":"2.0","id":null,"method":"ping"}`, `{"jsonrpc":"2.0","id":1.5,"method":"ping"}`, `{"jsonrpc":"2.0","id":1,"result":{}}`, `not json`, "{\"jsonrpc\":\"2.0\",\"id\":1,\"method\":\"ping\",\"params\":{\"a\":\"\xff\"}}",
		`{"jsonrpc":"2.0","id":7,"method":"tools/call","params":{"name":"propose_action","arguments":{"request_id":"x"},"arguments":` + oddArgs + `}}`,
		`{"jsonrpc":"2.0","id":7,"method":"tools/call","method":"ping"}`} {
		r := decode(t, rpc(t, h, body, creds()))
		if r.Error == nil || r.Result != nil {
			t.Fatalf("body %q accepted", body)
		}
	}
	if core.n() != 0 {
		t.Fatalf("a refused request reached the core")
	}
}

type countingReader struct{ n int64 }

func (c *countingReader) Read(p []byte) (int, error) {
	for i := range p {
		p[i] = ' '
	}
	c.n += int64(len(p))
	return len(p), nil
}

// The request body is read through the bound plus one byte and no further; a larger body is refused before anything is parsed or forwarded.
func TestABodyOverTheBoundIsRefusedAndNotReadPastIt(t *testing.T) {
	core := &stubCore{status: 200, reply: replyAllow}
	h := newFacade(t, core, nil)
	src := &countingReader{}
	req := httptest.NewRequest(http.MethodPost, "/mcp", io.LimitReader(src, 1<<30))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("want 413, got %d", rec.Code)
	}
	if src.n > 4096+1+64*1024 {
		t.Fatalf("read %d bytes past a bound of 4096", src.n)
	}
	exact := call(proposeTool, oddArgs)
	exact += strings.Repeat(" ", 4096-len(exact))
	if rec := rpc(t, h, exact, creds()); rec.Code != http.StatusOK {
		t.Fatalf("a body of exactly the bound was refused: %d", rec.Code)
	}
	if rec := rpc(t, h, exact+" ", creds()); rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("a body one byte over the bound: want 413, got %d", rec.Code)
	}
}

// The status tool's pattern is the contract's ProposalId pattern (common.v3), and the propose tool's members are action-proposal.v1's.
func TestTheToolShapesFollowTheContracts(t *testing.T) {
	var common struct {
		Defs map[string]struct {
			Pattern string `json:"pattern"`
		} `json:"$defs"`
	}
	readJSON(t, "../../../../contracts/schemas/common.v3.json", &common)
	if common.Defs["ProposalId"].Pattern == "" || common.Defs["ProposalId"].Pattern != proposalIDPattern {
		t.Fatalf("pattern %q is not common.v3 ProposalId %q", proposalIDPattern, common.Defs["ProposalId"].Pattern)
	}
	var proposal struct {
		Properties map[string]json.RawMessage `json:"properties"`
		Required   []string                   `json:"required"`
		Additional bool                       `json:"additionalProperties"`
	}
	readJSON(t, "../../../../contracts/schemas/action-proposal.v1.json", &proposal)
	h := newFacade(t, &stubCore{}, nil)
	r := decode(t, rpc(t, h, `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`, nil))
	var list struct {
		Tools []struct {
			Name        string `json:"name"`
			InputSchema struct {
				Properties map[string]json.RawMessage `json:"properties"`
				Required   []string                   `json:"required"`
				Additional *bool                      `json:"additionalProperties"`
			} `json:"inputSchema"`
		} `json:"tools"`
	}
	if err := json.Unmarshal(r.Result, &list); err != nil || len(list.Tools) != 2 {
		t.Fatalf("tools/list: %v", err)
	}
	in := list.Tools[0].InputSchema
	if keys(in.Properties) != keys(proposal.Properties) || strings.Join(sorted(in.Required), ",") != strings.Join(sorted(proposal.Required), ",") || in.Additional == nil || *in.Additional {
		t.Fatalf("propose_action's inputSchema does not follow action-proposal.v1")
	}
	st := list.Tools[1].InputSchema
	if keys(st.Properties) != "proposal_id" || strings.Join(st.Required, ",") != "proposal_id" || st.Additional == nil || *st.Additional {
		t.Fatalf("the status tool's inputSchema must be the closed {proposal_id}")
	}
	if !regexp.MustCompile(proposalIDPattern).MatchString("prp_SYNTHETIC01") {
		t.Fatalf("pattern rejects a valid id")
	}
}

func readJSON(t *testing.T, path string, v any) {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	if err := json.Unmarshal(raw, v); err != nil {
		t.Fatalf("parse %s: %v", path, err)
	}
}

func keys(m map[string]json.RawMessage) string {
	var ks []string
	for k := range m {
		ks = append(ks, k)
	}
	return strings.Join(sorted(ks), ",")
}

func sorted(s []string) []string { c := append([]string(nil), s...); sort.Strings(c); return c }
