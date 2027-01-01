package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strconv"
)

// unknownState is the facade's one answer in its own words: no readable reply came from the core. It echoes nothing of the caller's.
const unknownState = "No readable reply came from Noema. The proposal's state is not known; this is not success."

// replyUnbounded is the facade's answer to every tool call while the reply bound is not configured (A1783): the call was forwarded, its reply is not passed on, and
// the state is not known. It carries no number and nothing of the reply.
const replyUnbounded = "Noema's reply cannot be passed on: the facade's reply bound is not configured. The proposal's state is not known; this is not success."

var errReplyTooLarge = errors.New("mcpfacade: the core's reply is over the bound")

// callTool answers tools/call. params holds name, optionally arguments and, optionally, _meta (which the facade ignores); an unknown tool is a protocol error.
// A1682, A1735: the facade refuses no tool call of its own. Whatever the arguments and the credential and transport headers, the call is forwarded, so a refusal
// is the core's and the core records and counts it (A1500, A1490(a)). A call with no arguments is a call with no argument bytes: an empty body, or an empty segment.
func (f *facade) callTool(w http.ResponseWriter, r *http.Request, id json.RawMessage, params map[string]json.RawMessage) {
	for k := range params {
		if k != "name" && k != "arguments" && k != "_meta" {
			writeError(w, http.StatusOK, id, codeInvalidParams, "Invalid params")
			return
		}
	}
	var name string
	if json.Unmarshal(params["name"], &name) != nil {
		writeError(w, http.StatusOK, id, codeInvalidParams, "Invalid params")
		return
	}
	args := params["arguments"]
	if args == nil {
		args = json.RawMessage{}
	}
	if name != proposeTool && name != statusTool {
		writeError(w, http.StatusOK, id, codeInvalidParams, "Unknown tool")
		return
	}
	creds := credentialsOf(r.Header)
	if name == proposeTool {
		// args are the bytes of the arguments value exactly as the caller sent them (json.RawMessage copies the literal); they are never checked or re-serialised here.
		writeResult(w, id, f.forward(r.Context(), http.MethodPost, proposalsPath, "", args, creds))
		return
	}
	writeResult(w, id, f.forward(r.Context(), http.MethodGet, proposalsPath+"/", statusSegment(args), nil, creds))
}

// proposalsPath is the core's proposal route (A1490 D8).
const proposalsPath = "/v1/proposals"

// coreStatusMeta is the _meta member of a tool result that carries the HTTP status the core answered with (an MCP _meta key: a prefix, a slash and a name).
const coreStatusMeta = "noema/coreHttpStatus"

// statusSegment is the one path segment of a status read: the proposal_id when the arguments are exactly {"proposal_id": <string>} in strict JSON, and otherwise the
// arguments' own bytes. Either way the core reads it and refuses what it does not allow; the facade judges no handle.
func statusSegment(args json.RawMessage) string {
	var a map[string]json.RawMessage
	var proposalID string
	if strictJSON(args) == nil && len(args) > 0 && args[0] == '{' && json.Unmarshal(args, &a) == nil && len(a) == 1 && json.Unmarshal(a["proposal_id"], &proposalID) == nil {
		return proposalID
	}
	return string(args)
}

// credentials are the caller's Authorization and signature header values exactly as sent: none, one or more of each, in order.
type credentials struct{ auth, sig []string }

func credentialsOf(h http.Header) credentials {
	return credentials{auth: append([]string(nil), h.Values("Authorization")...), sig: append([]string(nil), h.Values(signatureHeader)...)}
}

// forward makes one call to the core under the call deadline, with the two credential headers copied exactly (none, one or more of each, as sent) and no other header
// of the caller's, and turns the reply
// into the tool result: a 2xx JSON object is the result unchanged; any other JSON object is a tool error carrying it unchanged; anything else is a tool error that says
// the state is not known.
func (f *facade) forward(parent context.Context, method, path, segment string, body []byte, c credentials) []byte {
	ctx, cancel := context.WithTimeout(parent, f.s.callTimeout)
	defer cancel()
	target := *f.s.base
	// The segment is escaped as one segment: it adds no segment, query or fragment.
	target.Path, target.RawPath = path+segment, path+url.PathEscape(segment)
	var reader io.Reader = http.NoBody
	if body != nil {
		reader = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, target.String(), reader)
	if err != nil {
		return facadeError(unknownState)
	}
	if len(c.auth) > 0 {
		req.Header["Authorization"] = c.auth
	}
	if len(c.sig) > 0 {
		req.Header[signatureHeader] = c.sig
	}
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := f.client.Do(req)
	if err != nil {
		return facadeError(unknownState)
	}
	defer func() { _ = resp.Body.Close() }()
	if !f.s.replyBounded {
		// A1783: forwarded, as with the bound set (A1682), but no byte of the reply is read or passed on.
		return facadeError(replyUnbounded)
	}
	reply, err := readBounded(resp.Body, f.s.maxReply)
	if lead := bytes.TrimLeft(reply, " \t\r\n"); err != nil || len(lead) == 0 || lead[0] != '{' || strictJSON(reply) != nil {
		return facadeError(unknownState)
	}
	ok2xx := resp.StatusCode >= 200 && resp.StatusCode <= 299
	if !ok2xx && (resp.StatusCode < 400 || resp.StatusCode > 599) {
		return facadeError(unknownState)
	}
	return passThrough(reply, !ok2xx, resp.StatusCode)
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

// passThrough is a tool result whose structuredContent is the core's reply byte for byte, whose one text content is the same reply as a string, and whose _meta
// carries the HTTP status the core answered with (so a caller can check it, as case 11 does; it is the core's status, never the facade's).
func passThrough(reply []byte, isError bool, status int) []byte {
	var b bytes.Buffer
	b.WriteString(`{"content":[{"type":"text","text":`)
	b.WriteString(quote(string(reply)))
	b.WriteString(`}],"structuredContent":`)
	b.Write(reply)
	b.WriteString(`,"isError":`)
	b.WriteString(strconv.FormatBool(isError))
	b.WriteString(`,"_meta":{`)
	b.WriteString(quote(coreStatusMeta))
	b.WriteString(`:`)
	b.WriteString(strconv.Itoa(status))
	b.WriteString(`}}`)
	return b.Bytes()
}

// facadeError is a tool error in the facade's own fixed words, with no structured content.
func facadeError(text string) []byte {
	return []byte(`{"content":[{"type":"text","text":` + quote(text) + `}],"isError":true}`)
}
