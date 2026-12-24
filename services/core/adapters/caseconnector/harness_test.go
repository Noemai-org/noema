package caseconnector_test

// The harness of the parity proof (EXE-16, A1860): one SYNTHETIC case system over HTTP, the real client of it, and the two paths over that client: the old per-capability CaseDispatcher and
// CaseRevalidator, and the generic ConnectorDispatcher and ConnectorRevalidator over this package's connector, bound by the real pack's descriptors.

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/adapters/caseconnector"
	"github.com/Noemai-org/noema/services/core/adapters/synthetic_tushe"
	"github.com/Noemai-org/noema/services/core/execution/binding"
	"github.com/Noemai-org/noema/services/core/execution/bridge"
	"github.com/Noemai-org/noema/services/core/execution/controller"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/clock"
)

const (
	tenant    = "ten_aa"
	principal = "usr_100"
	subject   = "sim.transaction:TX1"
	caseID    = "case_01"
	version   = "v7"
	timeoutMS = 20000 // no answer but a hang comes near it, however loaded the machine is
)

var key = "idk_v1_" + strings.Repeat("ab", 32)

var capabilities = []string{bridge.CapCreateEscalationCase, bridge.CapRouteToInternalOwner, bridge.CapRecordInvestigationEvidence, bridge.CapLogComplaintReference}

// reply is what the target does with one request.
type reply struct {
	status  int
	headers map[string]string
	body    string
	mode    string // "" answer, "hang", "reset", "close", "truncate"
}

// target records every request byte for byte and answers with the scripted reply of its path.
type target struct {
	mu     sync.Mutex
	wire   []string
	script func(r *http.Request, body []byte) reply
	onHang func() // called when a request that is never answered has arrived
	url    string
}

func newTarget(t testing.TB) *target {
	t.Helper()
	g := &target{}
	srv := httptest.NewServer(http.HandlerFunc(g.serve))
	srv.Config.SetKeepAlivesEnabled(false) // Go's transport repeats a GET on a reused connection that drops, on either path; without reuse the count of reads is the path's own
	t.Cleanup(srv.Close)
	g.url = srv.URL
	return g
}

func (g *target) serve(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	var hs []string
	for k, v := range r.Header {
		hs = append(hs, k+": "+strings.Join(v, ","))
	}
	sort.Strings(hs)
	g.mu.Lock()
	g.wire = append(g.wire, r.Method+" "+r.RequestURI+"\n"+strings.Join(hs, "\n")+"\n\n"+string(body))
	script, onHang := g.script, g.onHang
	g.mu.Unlock()
	a := script(r, body)
	switch a.mode {
	case "hang":
		if onHang != nil {
			onHang()
		}
		select {
		case <-r.Context().Done():
		case <-time.After(5 * time.Second):
		}
		return
	case "reset", "close":
		conn, _, err := w.(http.Hijacker).Hijack()
		if err != nil {
			return
		}
		if tcp, ok := conn.(*net.TCPConn); ok && a.mode == "reset" {
			_ = tcp.SetLinger(0)
		}
		_ = conn.Close()
		return
	case "truncate":
		w.Header().Set("Content-Length", fmt.Sprint(len(a.body)+50))
	}
	w.Header().Set("Content-Type", "application/json")
	for k, v := range a.headers {
		w.Header().Set(k, v)
	}
	w.WriteHeader(a.status)
	_, _ = io.WriteString(w, a.body)
}

// during runs f with a script and gives the requests the target received.
func (g *target) during(script func(*http.Request, []byte) reply, f func()) []string {
	g.mu.Lock()
	g.wire, g.script = nil, script
	g.mu.Unlock()
	f()
	g.mu.Lock()
	defer g.mu.Unlock()
	return append([]string(nil), g.wire...)
}

// packTable is the binding table of the real pack's case capabilities, with one synthetic binding for the complaint, which the pack does not bind.
func packTable(t testing.TB) *binding.Table {
	t.Helper()
	raw, err := os.ReadFile("../../../../packs/fintech_v1.json")
	if err != nil {
		t.Fatal(err)
	}
	var pack struct {
		Capabilities []json.RawMessage `json:"capabilities"`
	}
	if err := json.Unmarshal(raw, &pack); err != nil {
		t.Fatal(err)
	}
	var ds []binding.Descriptor
	for _, rc := range pack.Capabilities {
		var d contracts.CapabilityDescriptorV3
		if err := json.Unmarshal(rc, &d); err != nil {
			t.Fatal(err)
		}
		if string(d.CapabilityId) == bridge.CapLogComplaintReference {
			if d.AdapterBinding != nil {
				t.Fatal("the pack binds the complaint now: use its own binding here and drop the listed difference")
			}
			d.AdapterBinding = &contracts.CapabilityDescriptorV3AdapterBinding{ConnectorRef: "fin_case_system", Command: caseconnector.CommandComplaint, ParamMap: map[string]string{"case_id": "case_id"}}
		}
		if d.AdapterBinding == nil || d.AdapterBinding.ConnectorRef != "fin_case_system" {
			continue
		}
		b, err := binding.FromDescriptor(&d)
		if err != nil {
			t.Fatal(err)
		}
		ds = append(ds, b)
	}
	if len(ds) != len(capabilities) {
		t.Fatalf("%d bindings of the case system, want %d", len(ds), len(capabilities))
	}
	table, err := binding.New(ds)
	if err != nil {
		t.Fatal(err)
	}
	return table
}

// path is one of the two sides.
type path struct {
	d controller.Dispatcher
	r controller.Revalidator
}

// checked fails the test when an answer of the connector is not a message of the contract.
type checked struct {
	*caseconnector.Connector
	t testing.TB
}

func (c checked) ApplyReport(ctx context.Context, req contracts.ActionConnectorV1ApplyRequest) (contracts.ActionConnectorV1ApplyResponse, string, string, bool) {
	raw, err := json.Marshal(req)
	var back contracts.ActionConnectorV1ApplyRequest
	if err != nil || json.Unmarshal(raw, &back) != nil || req.ExpectedVersion == "" || req.SlotKey == "" {
		c.t.Errorf("the apply request is not the contract's: %s", raw)
	}
	a, class, code, collision := c.Connector.ApplyReport(ctx, req)
	var read contracts.ActionConnectorV1ApplyResponse
	if err := json.Unmarshal(a, &read); err != nil {
		c.t.Errorf("the apply answer is not the contract's: %s: %v", a, err)
	}
	return a, class, code, collision
}

func (c checked) ReadState(ctx context.Context, req contracts.ActionConnectorV1ReadStateRequest) (contracts.ActionConnectorV1ReadStateResponse, error) {
	s, err := c.Connector.ReadState(ctx, req)
	if err == nil {
		raw, merr := json.Marshal(s)
		var back contracts.ActionConnectorV1ReadStateResponse
		if merr != nil || json.Unmarshal(raw, &back) != nil {
			c.t.Errorf("the state answer is not the contract's: %s", raw)
		}
	}
	return s, err
}

func scopeOf(t testing.TB, sys caseconnector.System) bridge.Scope {
	return func(p, cmd string, params map[string]caseconnector.Param, timeout time.Duration) bridge.ScopedConnector {
		return checked{sys.For(p, cmd, params, timeout), t}
	}
}

func bothPaths(t testing.TB, g *target) (old, generic path) {
	t.Helper()
	file := filepath.Join(t.TempDir(), "runtime")
	if err := os.WriteFile(file, []byte("synthetic-not-a-secret\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	c, err := synthetic_tushe.NewCaseClient(g.url, file, nil)
	if err != nil {
		t.Fatal(err)
	}
	table := packTable(t)
	scope := scopeOf(t, caseconnector.System{Case: c, Records: c, Clock: clock.NewManual(time.Date(2026, 12, 24, 9, 0, 0, 0, time.UTC))}) // SYNTHETIC clock
	return path{bridge.CaseDispatcher{Case: c, Records: c}, bridge.CaseRevalidator{Case: c, Records: c}},
		path{bridge.ConnectorDispatcher{Table: table, Scope: scope}, bridge.ConnectorRevalidator{Table: table, Scope: scope, Unread: caseconnector.Unread()}}
}

func paramsOf(capability string) map[string]any {
	switch capability {
	case bridge.CapCreateEscalationCase:
		return map[string]any{"transaction_ref": subject, "reason_code": "REASON_ONE", "created_by_intent": "int_01", "epoch": "2", "owner_queue": "q_one", "priority": "HIGH"}
	case bridge.CapRouteToInternalOwner:
		return map[string]any{"case_id": caseID, "reason_code": "REASON_ONE", "owner_queue": "q_two"}
	case bridge.CapRecordInvestigationEvidence:
		return map[string]any{"case_id": caseID, "reason_code": "REASON_ONE", "payload": "{\"note\":\"<seen> & \u2028 kept\"}"}
	}
	return map[string]any{"case_id": caseID}
}

func requestOf(capability string) controller.DispatchRequest {
	return controller.DispatchRequest{TenantID: tenant, GrantID: "grt_1", PrincipalID: principal, IdempotencyKey: key, Attempt: 1, CapabilityID: capability, TargetRef: subject, Params: paramsOf(capability), TimeoutMS: timeoutMS,
		ExpectedFrom: []controller.TargetVersion{{ResourceRef: subject, Source: "synthetic", VersionToken: version}}}
}

type dispatched struct {
	result controller.TransportResult
	wire   []string
}

func dispatch(g *target, p path, req controller.DispatchRequest, script func(*http.Request, []byte) reply) dispatched {
	var out dispatched
	out.wire = g.during(script, func() { out.result = p.d.Dispatch(context.Background(), req) })
	return out
}

type revalidated struct {
	passed  bool
	changed []string
	tokens  []string
	failed  bool
	wire    []string
}

func revalidate(g *target, p path, capability string, params map[string]any, script func(*http.Request, []byte) reply) revalidated {
	ctx, cancel := context.WithTimeout(context.Background(), timeoutMS*time.Millisecond)
	defer cancel()
	g.mu.Lock()
	g.onHang = cancel // the caller gives up on a read only once the target holds it, so the count of reads does not hang on the clock
	g.mu.Unlock()
	grant := controller.Grant{TenantID: tenant, PrincipalID: principal, CapabilityID: capability, TargetRef: subject, TargetVersions: []controller.TargetVersion{{ResourceRef: subject, VersionToken: "t1"}}}
	var out revalidated
	out.wire = g.during(script, func() {
		rev, err := p.r.Revalidate(ctx, grant, controller.PlanStep{CapabilityID: capability, Params: params})
		out.passed, out.changed, out.failed = rev.Passed, rev.ChangedFacts, err != nil
		for _, v := range rev.ExpectedFrom {
			out.tokens = append(out.tokens, v.VersionToken)
		}
	})
	return out
}

func jsonOf(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return string(b)
}

// aCase is the case the target holds; edits change members.
func aCase(edits map[string]any) map[string]any {
	c := map[string]any{"case_id": caseID, "reference": "CMP-1", "status": "OPEN", "owner_queue": "q_one", "priority": "HIGH", "idempotency_key": key, "route_idempotency_key": "", "version_token": version,
		"created_at": "2026-12-24T08:00:00Z", "tenant_id": tenant, "principal_id": principal, "transaction_ref": subject, "reason_code": "REASON_ONE", "created_by_intent": "int_01", "epoch": 2}
	for k, v := range edits {
		c[k] = v
	}
	return c
}

func aComplaint() map[string]any {
	return map[string]any{"complaint_ref": "cmp_1", "case_id": caseID, "idempotency_key": key, "logged_at": "2026-12-24T08:00:00Z", "clock_started_at": "2026-12-24T08:00:00Z", "tenant_id": tenant}
}

func anAttachment(payload string) map[string]any {
	sum := sha256.Sum256([]byte(payload))
	return map[string]any{"attachment_id": "att_1", "case_id": caseID, "payload_hash": "sha256:" + hex.EncodeToString(sum[:]), "idempotency_key": key, "attached_at": "2026-12-24T08:00:00Z", "tenant_id": tenant, "payload": payload}
}

// recordFor is the record the target would answer this write with, with edits.
func recordFor(r *http.Request, body []byte, edits map[string]any) string {
	var rec map[string]any
	switch {
	case strings.HasSuffix(r.URL.Path, "/evidence"):
		var in struct {
			Payload string `json:"payload"`
		}
		_ = json.NewDecoder(bytes.NewReader(body)).Decode(&in)
		rec = anAttachment(in.Payload)
	case strings.HasSuffix(r.URL.Path, "/complaints"):
		rec = aComplaint()
	default:
		rec = aCase(nil)
	}
	for k, v := range edits {
		if _, ok := rec[k]; ok {
			rec[k] = v
		}
	}
	return jsonOf(rec)
}

func apiError(code string, details map[string]string) string {
	ds := []map[string]string{}
	for f, i := range details {
		ds = append(ds, map[string]string{"field": f, "issue": i})
	}
	return jsonOf(map[string]any{"error": map[string]any{"code": code, "retryable": false, "details": ds}})
}
