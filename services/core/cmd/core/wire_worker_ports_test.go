package main

// STM-04 wire lane, part 2: the real activity ports, the Trust-only route issuer, readiness and graceful shutdown of the worker.
// REQ-EXE-006, REQ-EXE-005, REQ-VER-004; INV-03, INV-30, INV-07, AGENT-08, AGENT-16. Every value is SYNTHETIC.

import (
	"context"
	"encoding/hex"
	"errors"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/execution/bridge"
	"github.com/Noemai-org/noema/services/core/platform/sigverify/sigtest"
	"github.com/Noemai-org/noema/services/core/workflows"
)

// ---- the route issuer ----

type deciderFake struct {
	got    []RouteDecision
	hasDL  bool
	result RouteDecisionResult
	err    error
}

func (d *deciderFake) DecideRoute(ctx context.Context, r RouteDecision) (RouteDecisionResult, error) {
	d.got = append(d.got, r)
	_, d.hasDL = ctx.Deadline()
	return d.result, d.err
}

func routeReq() workflows.RouteGrantRequest {
	return workflows.RouteGrantRequest{TenantID: "ten_a", CorrelationID: "cor_1", CaseID: "case_1", VersionToken: "v7", PlannedQueue: "disputes_l2", CreateReceiptID: "rcp_1"}
}

func allowOne() RouteDecisionResult {
	return RouteDecisionResult{Outcome: "ALLOW", DecisionID: "dec_1", GrantIDs: []string{"grt_route1"}}
}

// INV-03, REQ-EXE-006: the route grant is the id Trust's decision returned, asked for as its own decision on the route capability, bound to the case and the owner queue.
func TestRouteIssuerAsksTrustForTheRouteCapabilityAndReturnsTrustsGrant(t *testing.T) {
	d := &deciderFake{result: allowOne()}
	iss, err := newRouteGrantIssuer(d)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	id, err := iss.IssueRouteGrant(ctx, routeReq())
	if err != nil || id != "grt_route1" {
		t.Fatalf("id %q, err %v", id, err)
	}
	want := RouteDecision{TenantID: "ten_a", CorrelationID: "cor_1", CaseID: "case_1", OwnerQueue: "disputes_l2", CapabilityID: bridge.CapRouteToInternalOwner}
	if len(d.got) != 1 || d.got[0] != want || !d.hasDL {
		t.Fatalf("decider saw %+v (deadline %v), want one call %+v", d.got, d.hasDL, want)
	}
}

// INV-03, INV-01: anything but one ALLOW with a decision and exactly one well-formed grant is no grant; the workflow stops.
func TestRouteIssuerIssuesNothingUnlessTrustAllowsWithOneGrant(t *testing.T) {
	bad := map[string]RouteDecisionResult{}
	for _, o := range []string{"CLARIFY", "CONFIRM", "WAIT", "ESCALATE", "REJECT", "UNKNOWN", "", "allow"} {
		bad["outcome "+o] = RouteDecisionResult{Outcome: o, DecisionID: "dec_1", GrantIDs: []string{"grt_route1"}}
	}
	bad["no decision id"] = RouteDecisionResult{Outcome: "ALLOW", GrantIDs: []string{"grt_route1"}}
	bad["no grant"] = RouteDecisionResult{Outcome: "ALLOW", DecisionID: "dec_1"}
	bad["two grants"] = RouteDecisionResult{Outcome: "ALLOW", DecisionID: "dec_1", GrantIDs: []string{"grt_a", "grt_b"}}
	bad["empty grant id"] = RouteDecisionResult{Outcome: "ALLOW", DecisionID: "dec_1", GrantIDs: []string{""}}
	bad["not a grant id"] = RouteDecisionResult{Outcome: "ALLOW", DecisionID: "dec_1", GrantIDs: []string{"dec_1"}}
	for name, res := range bad {
		iss, err := newRouteGrantIssuer(&deciderFake{result: res})
		if err != nil {
			t.Fatal(err)
		}
		id, err := iss.IssueRouteGrant(context.Background(), routeReq())
		if err == nil || id != "" || !errors.Is(err, ErrRouteGrantRefused) {
			t.Errorf("%s: id %q, err %v; want no id and ErrRouteGrantRefused", name, id, err)
		}
	}
}

func TestRouteIssuerPassesTrustsErrorOnAndIssuesNothing(t *testing.T) {
	boom := errors.New("synthetic trust failure")
	iss, err := newRouteGrantIssuer(&deciderFake{result: allowOne(), err: boom})
	if err != nil {
		t.Fatal(err)
	}
	id, err := iss.IssueRouteGrant(context.Background(), routeReq())
	if id != "" || !errors.Is(err, boom) {
		t.Fatalf("id %q, err %v; want no id and the error", id, err)
	}
}

// AGENT-08, INV-12: a request that does not name its tenant, correlation, case, version token and queue is refused before Trust is asked.
func TestRouteIssuerRefusesAnIncompleteRequestWithoutAskingTrust(t *testing.T) {
	cuts := map[string]func(*workflows.RouteGrantRequest){
		"tenant":      func(r *workflows.RouteGrantRequest) { r.TenantID = "" },
		"correlation": func(r *workflows.RouteGrantRequest) { r.CorrelationID = "" },
		"case":        func(r *workflows.RouteGrantRequest) { r.CaseID = "" },
		"version":     func(r *workflows.RouteGrantRequest) { r.VersionToken = "" },
		"queue":       func(r *workflows.RouteGrantRequest) { r.PlannedQueue = "" },
	}
	for name, cut := range cuts {
		d := &deciderFake{result: allowOne()}
		iss, _ := newRouteGrantIssuer(d)
		r := routeReq()
		cut(&r)
		if id, err := iss.IssueRouteGrant(context.Background(), r); err == nil || id != "" || len(d.got) != 0 {
			t.Errorf("%s: id %q, err %v, trust calls %d; want a refusal and no call", name, id, err, len(d.got))
		}
	}
}

func TestRouteIssuerNeedsADecider(t *testing.T) {
	if iss, err := newRouteGrantIssuer(nil); err == nil || iss != nil {
		t.Fatalf("issuer %v, err %v; want a refusal", iss, err)
	}
}

// INV-03: the issuer file mints nothing: it imports no signing, grant or trust package and names no Sign call.
func TestRouteIssuerSourceNeverMintsAGrant(t *testing.T) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "wire_worker_ports.go", nil, parser.ImportsOnly)
	if err != nil {
		t.Fatal(err)
	}
	for _, im := range f.Imports {
		p := strings.Trim(im.Path.Value, `"`)
		if strings.Contains(p, "/trust/") && !strings.Contains(p, "/trust/grants") { // the key ring types and the key-file loader are the only trust imports
			t.Errorf("imports %s: the issuer goes through the Trust port only", p)
		}
		if strings.Contains(p, "signing") || strings.Contains(p, "crypto/hmac") {
			t.Errorf("imports %s: nothing here signs", p)
		}
	}
	raw, err := os.ReadFile("wire_worker_ports.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, banned := range []string{"SignWith(", "NewIssuer(", "grants.Step", "INSERT INTO"} {
		if strings.Contains(string(raw), banned) {
			t.Errorf("wire_worker_ports.go contains %q: a grant is minted by Trust only", banned)
		}
	}
}

// ---- the keys and the real ports ----

// workerRing is the synthetic ring whose public half the worker's directory holds.
func workerRing() *sigtest.Ring { return sigtest.Synthetic("worker", "trust.ed25519.1") }

// putPublicKey writes the public key of trust.ed25519.<n> of the worker ring as the public directory holds it (SEC-20): 64 hex characters, mode 0444. The worker is given no private key.
func putPublicKey(t *testing.T, dir string) {
	t.Helper()
	p := filepath.Join(dir, "trust.ed25519.1.pub")
	if err := os.WriteFile(p, []byte(hex.EncodeToString(workerRing().Public("trust.ed25519.1"))+"\n"), 0o444); err != nil {
		t.Fatal(err)
	}
}
