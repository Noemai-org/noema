package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
)

// The facade's own refusals. Each is fixed text: none echoes the caller's input, a header or a body.
const (
	refuseCredentials = "Refused by the facade before anything was sent: exactly one Authorization header and exactly one " + signatureHeader + " header are required."
	refuseProposal    = "Refused by the facade before anything was sent: the arguments must be one closed action-proposal.v1 object (request_id, capability_id, target_ref, params with scalar values, and optionally stated_reasoning; nothing else, no identity)."
	refuseStatus      = "Refused by the facade before anything was sent: the arguments must be exactly {\"proposal_id\": \"prp_...\"}."
	unknownState      = "No readable reply came from Noema. The proposal's state is not known; this is not success."
)

var errReplyTooLarge = errors.New("mcpfacade: the core's reply is over the bound")

// callTool answers tools/call. params holds exactly name, arguments and, optionally, _meta (which the facade ignores); an unknown tool is a protocol error.
func (f *facade) callTool(w http.ResponseWriter, r *http.Request, id json.RawMessage, params map[string]json.RawMessage) {
	for k := range params {
		if k != "name" && k != "arguments" && k != "_meta" {
			writeError(w, http.StatusOK, id, codeInvalidParams, "Invalid params")
			return
		}
	}
	var name string
	args, present := params["arguments"]
	if json.Unmarshal(params["name"], &name) != nil || !present {
		writeError(w, http.StatusOK, id, codeInvalidParams, "Invalid params")
		return
	}
	if name != proposeTool && name != statusTool {
		writeError(w, http.StatusOK, id, codeInvalidParams, "Unknown tool")
		return
	}
	auth, sig, ok := credentials(r.Header)
	if !ok {
		writeResult(w, id, facadeError(refuseCredentials))
		return
	}
	if name == proposeTool {
		// args are the bytes of the arguments value exactly as the caller sent them (json.RawMessage copies the literal); they are checked, never re-serialised.
		var p contracts.ActionProposalV1
		if len(args) == 0 || args[0] != '{' || json.Unmarshal(args, &p) != nil {
			writeResult(w, id, facadeError(refuseProposal))
			return
		}
		writeResult(w, id, f.forward(r.Context(), http.MethodPost, "/v1/proposals", args, auth, sig))
		return
	}
	var a map[string]json.RawMessage
	var proposalID string
	if len(args) == 0 || args[0] != '{' || json.Unmarshal(args, &a) != nil || len(a) != 1 || json.Unmarshal(a["proposal_id"], &proposalID) != nil || !proposalIDRe.MatchString(proposalID) {
		writeResult(w, id, facadeError(refuseStatus))
		return
	}
	writeResult(w, id, f.forward(r.Context(), http.MethodGet, "/v1/proposals/"+proposalID, nil, auth, sig))
}

// credentials returns the caller's Authorization and signature header values when each appears exactly once and is not empty (A1490 D3 step 3).
func credentials(h http.Header) (auth, sig string, ok bool) {
	a, s := h.Values("Authorization"), h.Values(signatureHeader)
	if len(a) != 1 || len(s) != 1 || a[0] == "" || s[0] == "" {
		return "", "", false
	}
	return a[0], s[0], true
}

// forward makes one call to the core under the call deadline, with the two credential headers copied exactly and no other header of the caller's, and turns the reply
// into the tool result: a 2xx JSON object is the result unchanged; any other JSON object is a tool error carrying it unchanged; anything else is a tool error that says
// the state is not known.
func (f *facade) forward(parent context.Context, method, path string, body []byte, auth, sig string) []byte {
	ctx, cancel := context.WithTimeout(parent, f.s.callTimeout)
	defer cancel()
	target := *f.s.base
	target.Path = path
	var reader io.Reader = http.NoBody
	if body != nil {
		reader = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, target.String(), reader)
	if err != nil {
		return facadeError(unknownState)
	}
	req.Header["Authorization"] = []string{auth}
	req.Header[signatureHeader] = []string{sig}
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := f.client.Do(req)
	if err != nil {
		return facadeError(unknownState)
	}
	defer func() { _ = resp.Body.Close() }()
	reply, err := readBounded(resp.Body, f.s.maxReply)
	if lead := bytes.TrimLeft(reply, " \t\r\n"); err != nil || len(lead) == 0 || lead[0] != '{' || strictJSON(reply) != nil {
		return facadeError(unknownState)
	}
	ok2xx := resp.StatusCode >= 200 && resp.StatusCode <= 299
	if !ok2xx && (resp.StatusCode < 400 || resp.StatusCode > 599) {
		return facadeError(unknownState)
	}
	return passThrough(reply, !ok2xx)
}

func readBounded(r io.Reader, max int64) ([]byte, error) {
	b, err := io.ReadAll(io.LimitReader(r, max+1))
	if err != nil {
		return nil, err
	}
	if int64(len(b)) > max {
		return nil, errReplyTooLarge
	}
	return b, nil
}

// passThrough is a tool result whose structuredContent is the core's reply byte for byte, and whose one text content is the same reply as a string.
func passThrough(reply []byte, isError bool) []byte {
	var b bytes.Buffer
	b.WriteString(`{"content":[{"type":"text","text":`)
	b.WriteString(quote(string(reply)))
	b.WriteString(`}],"structuredContent":`)
	b.Write(reply)
	b.WriteString(`,"isError":`)
	b.WriteString(strconv.FormatBool(isError))
	b.WriteString(`}`)
	return b.Bytes()
}

// facadeError is a tool error in the facade's own fixed words, with no structured content.
func facadeError(text string) []byte {
	return []byte(`{"content":[{"type":"text","text":` + quote(text) + `}],"isError":true}`)
}
