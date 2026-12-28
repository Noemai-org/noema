package main

// STM-04 wire lane, part 2: the real activity ports, the Trust-only route issuer, readiness and graceful shutdown of the worker.
// REQ-EXE-006, REQ-EXE-005, REQ-VER-004; INV-03, INV-30, INV-07, AGENT-08, AGENT-16. Every value is SYNTHETIC.

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/execution/bridge"
	"github.com/Noemai-org/noema/services/core/execution/controller"
	"github.com/Noemai-org/noema/services/core/orchestrator"
	"github.com/Noemai-org/noema/services/core/platform/crypto"
	"github.com/Noemai-org/noema/services/core/platform/sigverify"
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
	iss, err := newRouteGrantIssuer(d, tstRoute)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	id, err := iss.IssueRouteGrant(ctx, routeReq())
	if err != nil || id != "grt_route1" {
		t.Fatalf("id %q, err %v", id, err)
	}
	want := RouteDecision{TenantID: "ten_a", CorrelationID: "cor_1", CaseID: "case_1", OwnerQueue: "disputes_l2", CapabilityID: tstRoute}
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
		iss, err := newRouteGrantIssuer(&deciderFake{result: res}, tstRoute)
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
	iss, err := newRouteGrantIssuer(&deciderFake{result: allowOne(), err: boom}, tstRoute)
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
		iss, _ := newRouteGrantIssuer(d, tstRoute)
		r := routeReq()
		cut(&r)
		if id, err := iss.IssueRouteGrant(context.Background(), r); err == nil || id != "" || len(d.got) != 0 {
			t.Errorf("%s: id %q, err %v, trust calls %d; want a refusal and no call", name, id, err, len(d.got))
		}
	}
}

func TestRouteIssuerNeedsADecider(t *testing.T) {
	if iss, err := newRouteGrantIssuer(nil, tstRoute); err == nil || iss != nil {
		t.Fatalf("issuer %v, err %v; want a refusal", iss, err)
	}
}

// INV-03: the files of the issuers and of the step activities mint nothing: they import no signing, grant or trust package and name no Sign call.
func TestRouteIssuerSourceNeverMintsAGrant(t *testing.T) {
	for _, file := range []string{"wire_worker_ports.go", "compose_steps.go", "compose_escalation.go", "compose_workeracts.go"} {
		f, err := parser.ParseFile(token.NewFileSet(), file, nil, parser.ImportsOnly)
		if err != nil {
			t.Fatal(err)
		}
		for _, im := range f.Imports {
			p := strings.Trim(im.Path.Value, `"`)
			if strings.Contains(p, "/trust/") && !strings.Contains(p, "/trust/grants") && file != "compose_workeracts.go" && file != "compose_escalation.go" { // the key ring types are the only trust import; compose_workeracts.go builds the Trust port and compose_escalation.go reads the clocks for the queue
				t.Errorf("%s imports %s: the issuer goes through the Trust port only", file, p)
			}
			if strings.Contains(p, "signing") || strings.Contains(p, "crypto/hmac") {
				t.Errorf("%s imports %s: nothing here signs", file, p)
			}
		}
		raw, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		for _, banned := range []string{"SignWith(", "NewIssuer(", "grants.Step", "INSERT INTO"} {
			if strings.Contains(string(raw), banned) {
				t.Errorf("%s contains %q: a grant is minted by Trust only", file, banned)
			}
		}
	}
}

// ---- the keys and the real ports ----

// workerRing is the synthetic ring whose public half the worker's directory holds.
func workerRing() *sigtest.Ring { return sigtest.Synthetic("worker", "trust.ed25519.1") }

// putPublicKey writes the public key of trust.ed25519.<n> of the worker ring as the public directory holds it (SEC-20): 64 hex characters, mode 0444. The worker is given no private key.
func putPublicKey(t *testing.T, dir string) {
	t.Helper()
	putPublicKeyOf(t, dir, "trust.ed25519.1")
}

// putPublicKeyOf writes the public half of one synthetic key; every key ID has its own key.
func putPublicKeyOf(t *testing.T, dir, id string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, id+".pub"), []byte(hex.EncodeToString(sigtest.Synthetic("worker", id).Public(id))+"\n"), 0o444); err != nil {
		t.Fatal(err)
	}
}

func keyEnv(dir, maxActive string) Env {
	set := map[string]string{"NOEMA_GRANT_PUBLIC_KEY_DIR": dir, "NOEMA_GRANT_KEY_MAX_ACTIVE": maxActive}
	return workerEnv(set)
}

// SEC-09, SEC-20, AGENT-16: Trust's public keys come from NOEMA_GRANT_PUBLIC_KEY_DIR and NOEMA_GRANT_KEY_MAX_ACTIVE, both required, no default.
func TestGrantKeysComeFromTheKeyDirWithNoDefaults(t *testing.T) {
	dir := t.TempDir()
	putPublicKey(t, dir)
	load := func(env Env) (controller.KeyVerifier, error) {
		return writePathKeys(writePathIn{Env: env, Verifier: loadGrantVerifier})
	} // the write path's own load, whose Controllers the worker runs on
	if k, err := load(keyEnv(dir, "2")); err != nil || k == nil {
		t.Fatalf("keys %v, err %v", k, err)
	}
	for name, env := range map[string]Env{"no dir": keyEnv("", "2"), "no max": keyEnv(dir, "")} { // an absent setting is no ring: the Execution side names it a gap and builds no Controller
		if k, err := load(env); err != nil || k != nil {
			t.Errorf("%s: keys %v, err %v; want no ring and no default", name, k, err)
		}
	}
	threeKeys := t.TempDir()
	for i := 1; i <= 3; i++ {
		putPublicKeyOf(t, threeKeys, fmt.Sprintf("trust.ed25519.%d", i))
	}
	for name, env := range map[string]Env{
		"max zero":    keyEnv(dir, "0"),
		"max text":    keyEnv(dir, "two"),
		"max too big": keyEnv(dir, "3"),
		"three keys":  keyEnv(threeKeys, "3"), // a ring holds one key, or two during a rotation
		"missing dir": keyEnv(filepath.Join(dir, "nope"), "2"),
		"empty dir":   keyEnv(t.TempDir(), "2"),
	} {
		k, err := load(env)
		if err == nil || k != nil {
			t.Errorf("%s: keys %v, err %v; want a refusal", name, k, err)
		}
	}
	if _, err := load(keyEnv(t.TempDir(), "2")); err == nil || !strings.Contains(err.Error(), "NOEMA_GRANT_PUBLIC_KEY_DIR") {
		t.Errorf("a refused dir must name the setting, got %v", err)
	}
}

type readerFake struct{ workflows.CaseReader }

func goodStepParts(t *testing.T, dir string) stepParts {
	t.Helper()
	keys, err := writePathKeys(writePathIn{Env: keyEnv(dir, "2"), Verifier: loadGrantVerifier})
	if err != nil {
		t.Fatal(err)
	}
	return stepParts{Controllers: map[string]*controller.Controller{"ten_a": {Keys: keys, Metrics: &controller.Metrics{}}}, Reader: readerFake{}, Trust: &stepStub{res: allow()}, Capabilities: tstSteps,
		Ends: &escalationEnds{}, Sessions: tenantSessions{}, Verifier: verifierNamed{}}
}

type verifierNamed struct{ orchestrator.Verifier }

// A1734, A2053 (SR condition 1 on noema#1584): the worker executes with the Execution side's own Controllers, so a spend it refuses for an INVALID agent key list is counted in the one Metrics
// the side holds, where it can be read; a Controller of the worker's own would count into a counter nobody keeps.
func TestTheWorkersRefusalCountIsReadable(t *testing.T) {
	d, parts := sideParts(t, "ten_aa", "ten_bb")
	side, err := buildExecutionSide(sideEnv(d, nil), parts, sideSeams())
	if err != nil || side == nil || side.Metrics == nil || len(side.Controllers) != 2 {
		t.Fatalf("side %+v, err %v", side, err)
	}
	dir := t.TempDir()
	putPublicKey(t, dir)
	p := goodStepParts(t, dir)
	p.Controllers = side.Controllers
	acts, err := stepActivities(p)
	if err != nil {
		t.Fatal(err)
	}
	exec := acts.Executor.(tenantGrantExecutor)
	if len(exec) != 2 {
		t.Fatalf("%d executors; want one for each tenant", len(exec))
	}
	for tenant, e := range exec {
		ctl := e.(loggedExecutor).inner.(bridge.GrantExecutor).Controller
		if ctl != side.Controllers[tenant] || ctl.Metrics != side.Metrics {
			t.Errorf("%s: the worker's Controller counts into %p; want the side's %p", tenant, ctl.Metrics, side.Metrics)
		}
	}
}

// REQ-EXE-006, INV-03: the executor is the bridge's over a Controller that verifies grants under the loaded ring; the reader is the supplied read-back; the issuers are Trust's.
func TestTheStepActivitiesAreTheRealOnesOverTheLoadedKeys(t *testing.T) {
	dir := t.TempDir()
	putPublicKey(t, dir)
	parts := goodStepParts(t, dir)
	acts, err := stepActivities(parts)
	if err != nil {
		t.Fatal(err)
	}
	ex, ok := acts.Executor.(tenantGrantExecutor)["ten_a"].(loggedExecutor).inner.(bridge.GrantExecutor)
	if !ok || ex.Controller == nil {
		t.Fatalf("executor %T, want bridge.GrantExecutor over a Controller", acts.Executor)
	}
	if _, ok := acts.Reader.(readerFake); !ok {
		t.Fatalf("reader %T, want the one supplied (the bridge's read-back, built where adapters may be imported)", acts.Reader)
	}
	if acts.Issuer == nil || acts.Evidence == nil || acts.Ends == nil || acts.Verifier == nil {
		t.Fatalf("activities %+v: a port is missing", acts)
	}
	if ex.Controller != parts.Controllers["ten_a"] || ex.Controller.Metrics == nil { // A1734, A1510: the worker runs on the Execution side's own Controller, so its INVALID-list refusals are counted and its mode gate, circuits and keys are that side's
		t.Fatal("the worker's Controller is not the tenant's own, or has no Metrics")
	}
	canon := []byte(`{"synthetic":"grant","tenant_id":"ten_aa"}`)
	msg := crypto.GrantSigningMessage(canon)
	good, _ := workerRing().Sign(msg)
	other, _ := sigtest.Synthetic("another", "trust.ed25519.1").Sign(msg)
	verify := func(keyID, sig string) error {
		return ex.Controller.Keys.Authorise(sigverify.Signed{Kind: sigverify.GrantV1, Tenant: "ten_aa", KeyID: keyID, Value: sig, Canon: canon})
	}
	if err := verify("trust.ed25519.1", good); err != nil {
		t.Fatalf("a signature under the loaded key was refused: %v", err)
	}
	if verify("trust.ed25519.1", other) == nil {
		t.Fatal("a signature under another key was accepted")
	}
	if verify("trust.ed25519.9", good) == nil {
		t.Fatal("a signature under an unknown key id was accepted")
	}
}

// AGENT-16: a missing piece is an error that names it; no half set of activities comes back. The parts of the Controller are named one by one by the Execution
// side (execution_side_test.go), which builds no Controller without all of them.
func TestTheStepActivitiesRefuseAMissingPiece(t *testing.T) {
	dir := t.TempDir()
	putPublicKey(t, dir)
	for name, cut := range map[string]func(*stepParts){
		"Controllers": func(p *stepParts) { p.Controllers = nil },
		"Reader":      func(p *stepParts) { p.Reader = nil },
		"Trust":       func(p *stepParts) { p.Trust = nil },
		"Ends":        func(p *stepParts) { p.Ends = nil },
		"Sessions":    func(p *stepParts) { p.Sessions = nil },
	} {
		p := goodStepParts(t, dir)
		cut(&p)
		if acts, err := stepActivities(p); err == nil || !strings.Contains(err.Error(), name) || acts != nil {
			t.Errorf("%s: activities %+v, err %v; want a refusal naming it", name, acts, err)
		}
	}
	p := goodStepParts(t, dir)
	p.Controllers["ten_b"] = nil
	if acts, err := stepActivities(p); err == nil || acts != nil {
		t.Errorf("a tenant with no Controller: activities %+v, err %v", acts, err)
	}
	p = goodStepParts(t, dir)
	p.Verifier, p.Sessions = nil, nil
	if acts, err := stepActivities(p); err != nil || acts.Verifier != nil { // the steps then stop at the first verdict they need
		t.Errorf("no verifier: activities %+v, err %v", acts, err)
	}
}
