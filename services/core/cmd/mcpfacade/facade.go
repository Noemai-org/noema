package main

import (
	"bytes"
	"encoding/json"
	"io"
	"mime"
	"net/http"
	"regexp"
	"strings"

	"github.com/Noemai-org/noema/services/core/edge/proposalsig"
)

// JSON-RPC 2.0 error codes.
const (
	codeParseError     = -32700
	codeInvalidRequest = -32600
	codeMethodNotFound = -32601
	codeInvalidParams  = -32602
)

const (
	proposeTool = "propose_action"
	statusTool  = "get_proposal_status"
	// signatureHeader is the proposal-signature header of BEN-39 P2, taken from the core's own verifier so the two cannot drift. It is copied, never read or made here.
	signatureHeader = proposalsig.Header
	// proposalIDPattern is common.v3 ProposalId's pattern, shown in the status tool's input schema; a test holds it equal to the contract. The core checks it.
	proposalIDPattern = `^prp_[0-9A-Za-z]{2,32}$`
)

var (
	integerIDRe = regexp.MustCompile(`\A-?(0|[1-9][0-9]*)\z`)
)

// The two tools' fixed descriptions (A1490 D4, D8; INV-07, AGENT-07). They are text a client may show; they grant nothing.
const (
	proposeDescription = "Sends one action proposal to Noema under your own credentials (your Authorization header and your Noema-Agent-Signature header over these exact argument bytes). " +
		"The reply is a decision, not a result. ALLOW means authorised and execution started; it is not completion. OUTCOME_UNKNOWN, or progress EFFECT_NOT_ESTABLISHED, is not success: " +
		"only progress EFFECT_CONFIRMED says the effect is established. A refusal or an error is returned as it came from Noema. Read the proposal's later state with " + statusTool + "."
	statusDescription = "Reads the state of one proposal you sent, under your own credentials. Read-only. The reply is a decision and its progress, as Noema states them. " +
		"ALLOW is not completion. OUTCOME_UNKNOWN, or progress EFFECT_NOT_ESTABLISHED, is not success: only progress EFFECT_CONFIRMED says the effect is established."
)

// toolsList is the fixed tools/list result. propose_action's members are action-proposal.v1's (a test holds them equal); the core checks the full contract.
var toolsList = mustCompact(`{"tools":[
 {"name":"` + proposeTool + `","description":` + quote(proposeDescription) + `,"inputSchema":{"type":"object","additionalProperties":false,
  "required":["request_id","capability_id","target_ref","params"],
  "properties":{"request_id":{"type":"string"},"capability_id":{"type":"string"},"target_ref":{"type":"string"},
   "params":{"type":"object","additionalProperties":{"type":["string","integer","boolean"]}},"stated_reasoning":{"type":"string"}}}},
 {"name":"` + statusTool + `","description":` + quote(statusDescription) + `,"inputSchema":{"type":"object","additionalProperties":false,
  "required":["proposal_id"],"properties":{"proposal_id":{"type":"string","pattern":` + quote(proposalIDPattern) + `}}}}]}`)

func quote(s string) string {
	b, err := json.Marshal(s)
	if err != nil {
		panic(err)
	}
	return string(b)
}

func mustCompact(s string) []byte {
	var buf bytes.Buffer
	if err := json.Compact(&buf, []byte(s)); err != nil {
		panic(err)
	}
	return buf.Bytes()
}

type facade struct {
	s      settings
	client *http.Client
}

func newHandler(s settings, client *http.Client) http.Handler { return &facade{s: s, client: client} }

// ServeHTTP answers one JSON-RPC message. Nothing about the caller is kept after it returns, and no header value or body is logged.
// A1735 (A1682): a tools/call is forwarded whatever its Origin, Content-Type or MCP-Protocol-Version header: only a missing or duplicate credential header may be
// refused in the facade, and the core refuses those. The body bound (the intake's, A1742) and the message's own strictness stay local: past the bound, or with
// two arguments members, there is no one tool call to forward.
func (f *facade) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, f.s.maxBody+1))
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	if int64(len(body)) > f.s.maxBody {
		w.WriteHeader(http.StatusRequestEntityTooLarge)
		return
	}
	if strictMessage(body) != nil {
		writeError(w, http.StatusBadRequest, nil, codeParseError, "Parse error")
		return
	}
	var msg map[string]json.RawMessage
	if json.Unmarshal(body, &msg) != nil {
		writeError(w, http.StatusBadRequest, nil, codeInvalidRequest, "Invalid Request")
		return
	}
	id, method, params, ok := envelope(msg)
	if !ok {
		writeError(w, http.StatusBadRequest, nil, codeInvalidRequest, "Invalid Request")
		return
	}
	if id == nil {
		// A notification: JSON-RPC answers none; Streamable HTTP answers 202 with no body. The facade acts on none.
		w.WriteHeader(http.StatusAccepted)
		return
	}
	if method == "tools/call" {
		f.callTool(w, r, id, params)
		return
	}
	if status := f.transportStatus(r.Header); status != 0 {
		w.WriteHeader(status)
		return
	}
	f.answerLocally(w, id, method)
}

// transportStatus is the local transport answer to a message the core has no route for (initialize, ping, tools/list and any other method): 403 for an Origin
// header, 400 for an MCP-Protocol-Version other than the configured revision or more than one, 415 for a Content-Type other than JSON; 0 when none applies.
func (f *facade) transportStatus(h http.Header) int {
	if len(h.Values("Origin")) > 0 {
		return http.StatusForbidden
	}
	if v := h.Values("Mcp-Protocol-Version"); len(v) > 1 || (len(v) == 1 && v[0] != f.s.protocolVersion) {
		return http.StatusBadRequest
	}
	if mt, _, err := mime.ParseMediaType(h.Get("Content-Type")); err != nil || !strings.EqualFold(mt, "application/json") {
		return http.StatusUnsupportedMediaType
	}
	return 0
}

// answerLocally answers the methods that never reach the core.
func (f *facade) answerLocally(w http.ResponseWriter, id json.RawMessage, method string) {
	switch method {
	case "initialize":
		writeResult(w, id, mustCompact(`{"protocolVersion":`+quote(f.s.protocolVersion)+`,"capabilities":{"tools":{}},"serverInfo":{"name":"noema-mcp-facade","version":"BEN-39-M2"}}`))
	case "ping":
		writeResult(w, id, []byte(`{}`))
	case "tools/list":
		writeResult(w, id, toolsList)
	default:
		writeError(w, http.StatusOK, id, codeMethodNotFound, "Method not found")
	}
}

// envelope reads a JSON-RPC 2.0 request or notification: only jsonrpc, id, method and params; jsonrpc is "2.0"; method is a string; id, when present, is a string or an
// integer (never null); params, when present, is an object. A response (result or error) is not accepted: the facade sends no request to answer.
func envelope(msg map[string]json.RawMessage) (id json.RawMessage, method string, params map[string]json.RawMessage, ok bool) {
	for k := range msg {
		if k != "jsonrpc" && k != "id" && k != "method" && k != "params" {
			return nil, "", nil, false
		}
	}
	var version string
	if json.Unmarshal(msg["jsonrpc"], &version) != nil || version != "2.0" || json.Unmarshal(msg["method"], &method) != nil {
		return nil, "", nil, false
	}
	if raw, present := msg["id"]; present {
		var s string
		isString := len(raw) > 0 && raw[0] == '"' && json.Unmarshal(raw, &s) == nil
		if !isString && !integerIDRe.Match(raw) {
			return nil, "", nil, false
		}
		id = raw
	}
	if raw, present := msg["params"]; present {
		if len(raw) == 0 || raw[0] != '{' || json.Unmarshal(raw, &params) != nil {
			return nil, "", nil, false
		}
	}
	return id, method, params, true
}

func writeJSON(w http.ResponseWriter, status int, b []byte) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = w.Write(b)
}

func writeResult(w http.ResponseWriter, id json.RawMessage, result []byte) {
	var b bytes.Buffer
	b.WriteString(`{"jsonrpc":"2.0","id":`)
	b.Write(id)
	b.WriteString(`,"result":`)
	b.Write(result)
	b.WriteString(`}`)
	writeJSON(w, http.StatusOK, b.Bytes())
}

func writeError(w http.ResponseWriter, status int, id json.RawMessage, code int, message string) {
	if id == nil {
		id = json.RawMessage(`null`)
	}
	var b bytes.Buffer
	b.WriteString(`{"jsonrpc":"2.0","id":`)
	b.Write(id)
	b.WriteString(`,"error":{"code":`)
	b.WriteString(quoteInt(code))
	b.WriteString(`,"message":`)
	b.WriteString(quote(message))
	b.WriteString(`}}`)
	writeJSON(w, status, b.Bytes())
}

func quoteInt(n int) string {
	b, _ := json.Marshal(n)
	return string(b)
}
