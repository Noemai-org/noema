package main

// BEN-39 M3 case 11 (expected [200, 409]) through MCP: the core's HTTP status crosses the facade, so a runner can check it. It travels in the tool result's _meta
// under coreStatusMeta, beside the core's reply, which stays byte for byte (D4, INV-07). An answer in the facade's own words carries no status: none was read.
// Every reply here is SYNTHETIC.

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func metaOf(t *testing.T, body []byte) map[string]json.RawMessage {
	t.Helper()
	var r struct {
		Result struct {
			Meta map[string]json.RawMessage `json:"_meta"`
		} `json:"result"`
	}
	if err := json.Unmarshal(body, &r); err != nil {
		t.Fatalf("reply is not JSON: %v", err)
	}
	return r.Result.Meta
}

func TestTheCoresHTTPStatusCrossesTheFacade(t *testing.T) {
	for _, c := range []struct {
		status int
		reply  string
	}{{200, replyAllow}, {201, replyAllow}, {400, errorEnvelope}, {401, errorEnvelope}, {404, errorEnvelope}, {409, errorEnvelope}, {429, errorEnvelope}, {500, errorEnvelope}, {503, errorEnvelope}} {
		for _, tool := range []string{call(proposeTool, oddArgs), call(statusTool, `{"proposal_id":"prp_SYNTHETIC01"}`)} {
			core := &stubCore{status: c.status, reply: c.reply}
			h := newFacade(t, core, nil)
			rec := rpc(t, h, tool, creds())
			meta := metaOf(t, rec.Body.Bytes())
			if len(meta) != 1 || string(meta[coreStatusMeta]) != strings.TrimSpace(quoteInt(c.status)) {
				t.Fatalf("HTTP %d: want _meta {%q: %d}, got %s", c.status, coreStatusMeta, c.status, rec.Body.String())
			}
			if tr := result(t, rec); string(tr.StructuredContent) != c.reply || tr.IsError != (c.status >= 400) {
				t.Fatalf("HTTP %d: the reply or isError changed: %s", c.status, rec.Body.String())
			}
		}
	}
}

func TestAnAnswerInTheFacadesOwnWordsCarriesNoStatus(t *testing.T) {
	for name, core := range map[string]*stubCore{"not json": {status: 200, reply: "ok"}, "silence": {block: true}, "1xx-3xx": {status: 302, reply: replyAllow}} {
		h := newFacade(t, core, func(s *settings) { s.callTimeout = 50 * time.Millisecond })
		rec := rpc(t, h, call(proposeTool, oddArgs), creds())
		if meta := metaOf(t, rec.Body.Bytes()); meta != nil {
			t.Fatalf("%s: a status was claimed with no readable reply: %s", name, rec.Body.String())
		}
	}
}
