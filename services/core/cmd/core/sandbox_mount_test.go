package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/sandbox"
)

// SBX-04 (REQ-SBX-004; E18, E23, AGENT-16, INV-12): the sandbox routes are mounted only when every sandbox setting is given, answer no one until a verified session exists, and leave every other path to the core.

func sandboxEnv(over map[string]string) Env {
	m := map[string]string{
		sandbox.EnvOpenSignup: "false", sandbox.EnvReadinessTTL: "24h", sandbox.EnvMaxBodyBytes: "65536",
		envSandboxAttackDir: "/run/attack", envSandboxAttackTimeout: "30s", envSandboxAttackPoll: "250ms",
	}
	for k, v := range over {
		m[k] = v
	}
	return Env{Getenv: func(k string) string { return m[k] }}
}

func rest() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusTeapot) })
}

func sandboxGet(h http.Handler, path string) int {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	return rec.Code
}

func TestTheSandboxIsOffWhenNoSettingIsSet(t *testing.T) {
	h, err := mountSandbox(Env{Getenv: func(string) string { return "" }}, clock.System{}, rest())
	if err != nil {
		t.Fatal(err)
	}
	if got := sandboxGet(h, "/sandbox/api/v1/scenarios"); got != http.StatusTeapot {
		t.Fatalf("with the sandbox off its paths are the core's own: %d", got)
	}
}

func TestAPartlySetSandboxStopsTheStartAndNamesNoValue(t *testing.T) {
	for _, n := range sandboxSettings {
		_, err := mountSandbox(sandboxEnv(map[string]string{n: ""}), clock.System{}, rest())
		if err == nil || !strings.Contains(err.Error(), n) {
			t.Errorf("%s missing must stop the start and be named: %v", n, err)
		}
		if err != nil && (strings.Contains(err.Error(), "/run/attack") || strings.Contains(err.Error(), "65536")) {
			t.Errorf("an error names a setting, never its value: %v", err)
		}
	}
}

func TestBadValuesStopTheStart(t *testing.T) {
	for _, kv := range [][2]string{{envSandboxAttackTimeout, "0s"}, {envSandboxAttackPoll, "-1s"}, {envSandboxAttackPoll, "soon"}, {sandbox.EnvOpenSignup, "yes"}, {sandbox.EnvMaxBodyBytes, "0"}} {
		if _, err := mountSandbox(sandboxEnv(map[string]string{kv[0]: kv[1]}), clock.System{}, rest()); err == nil {
			t.Errorf("%s=%s must stop the start", kv[0], kv[1])
		}
	}
}

// Until the accounts service gives a verified session, nobody is signed in, and nothing outside the sandbox's own paths changes.
func TestTheMountedRoutesKnowNoSessionAndTheRestIsTheCores(t *testing.T) {
	h, err := mountSandbox(sandboxEnv(nil), clock.System{}, rest())
	if err != nil {
		t.Fatal(err)
	}
	if got := sandboxGet(h, "/sandbox/api/v1/scenarios"); got != http.StatusUnauthorized {
		t.Fatalf("no session is signed out: %d", got)
	}
	for _, p := range []string{"/healthz", "/v1/proposals", "/sandbox", "/sandbox/api/v2/scenarios"} {
		if got := sandboxGet(h, p); got != http.StatusTeapot {
			t.Errorf("%s must be the core's own: %d", p, got)
		}
	}
}

func TestNoSessionAndNoDeploymentAreClosed(t *testing.T) {
	if _, ok := (noSession{}).Session(httptest.NewRequest(http.MethodGet, "/", nil)); ok {
		t.Fatal("the stand-in knows no session")
	}
	if _, ok := (noDeployments{}).Deployment(t.Context(), "w", "d"); ok {
		t.Fatal("the stand-in finds no deployment")
	}
}

// SBX-02 (REQ-SBX-002; INV-29): the mount gives the workspace routes the job's adapters, and leaves the held store to the core's own Trust adapter.
func TestTheMountServesTheWorkspacePortsFromTheJobAndNotTheHeldStore(t *testing.T) {
	p := sandboxPorts(&sandbox.JobExecutor{})
	if p.Runs == nil || p.Reset == nil || p.Faults == nil || p.Signer == nil || p.Receipts == nil {
		t.Fatalf("a workspace port is not served: %+v", p)
	}
	if p.Held != nil {
		t.Fatal("the held store is the core's own, not the job's")
	}
}

// SBX-02 (OD-P-406): the readiness parts are optional as a whole. Unset, the attestation route answers 503; set, they must name four real starter scenarios or the start stops.
func TestTheReadinessPartsAreOptionalAndBadOnesStopTheStart(t *testing.T) {
	if _, err := mountSandbox(sandboxEnv(nil), clock.System{}, rest()); err != nil {
		t.Fatal(err)
	}
	good := "read=valid-workforce,ask=personal-confirmation,act=read-back-no-effect,unknown=timeout-after-send"
	if _, err := mountSandbox(sandboxEnv(map[string]string{envSandboxReadinessParts: good}), clock.System{}, rest()); err != nil {
		t.Fatal(err)
	}
	if _, err := mountSandbox(sandboxEnv(map[string]string{envSandboxReadinessParts: "read=nope"}), clock.System{}, rest()); err == nil {
		t.Fatal("bad parts started the sandbox")
	}
}
