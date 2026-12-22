package main

// A1742 (BEN-39 M2; A1718, A1685): the facade's bounds are the existing public intake routes' body limit and timeout, read from the same settings the core reads
// for them (NOEMA_MAX_BODY_BYTES and NOEMA_INPUT_RECORD_TIMEOUT, a Go duration), so one deployment value serves both and the facade adds no number. The per-agent
// request rate is the packs' hourly rate, which the core applies (REQUEST_RATE_LIMITED): the facade forwards every call and adds no rate of its own. SYNTHETIC.

import (
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/edge"
)

// The names are the core's own: the edge's body limit, and the timeout cmd/core reads for the intake and the agent routes (cmd/core is a main package, so its
// source is read).
func TestA1742TheSettingNamesAreTheCores(t *testing.T) {
	if EnvIntakeMaxBody != edge.EnvMaxBody {
		t.Fatalf("the body limit setting %q is not the edge's %q", EnvIntakeMaxBody, edge.EnvMaxBody)
	}
	src, err := os.ReadFile("../core/wire_gateway.go")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(src), `EnvInputRecordTimeout = "`+EnvIntakeTimeout+`"`) {
		t.Fatalf("cmd/core does not name the intake timeout %q", EnvIntakeTimeout)
	}
}

// intakeEnv is validEnv with the facade's own body and timeout settings taken out and the intake's given.
func intakeEnv(body, timeout string) map[string]string {
	env := validEnv()
	for _, own := range []string{"NOEMA_MCP_MAX_BODY_BYTES", "NOEMA_MCP_CALL_TIMEOUT_MS", "NOEMA_MCP_READ_TIMEOUT_MS"} {
		delete(env, own)
	}
	env["NOEMA_MAX_BODY_BYTES"] = body
	env["NOEMA_INPUT_RECORD_TIMEOUT"] = timeout
	return env
}

func TestA1742TheBodyLimitAndTimeoutAreTheIntakes(t *testing.T) {
	s, err := loadSettings(getenvOf(intakeEnv("1024", "5s")))
	if err != nil {
		t.Fatalf("the intake's settings refused: %v", err)
	}
	if s.maxBody != 1024 || s.callTimeout != 5*time.Second || s.readTimeout != 5*time.Second {
		t.Fatalf("want body 1024 and both timeouts 5s from the intake's settings, got %d, %v, %v", s.maxBody, s.callTimeout, s.readTimeout)
	}
	// The facade's former settings of its own are not read: setting them changes nothing.
	env := intakeEnv("1024", "5s")
	for _, own := range []string{"NOEMA_MCP_MAX_BODY_BYTES", "NOEMA_MCP_CALL_TIMEOUT_MS", "NOEMA_MCP_READ_TIMEOUT_MS"} {
		env[own] = "7"
	}
	if s, err := loadSettings(getenvOf(env)); err != nil || s.maxBody != 1024 || s.callTimeout != 5*time.Second || s.readTimeout != 5*time.Second {
		t.Fatalf("a facade-only bound was read: %+v, %v", s, err)
	}
}

func TestA1742TheIntakeSettingsAreRequired(t *testing.T) {
	for _, name := range []string{"NOEMA_MAX_BODY_BYTES", "NOEMA_INPUT_RECORD_TIMEOUT"} {
		env := intakeEnv("1024", "5s")
		delete(env, name)
		if _, err := loadSettings(getenvOf(env)); err == nil || !strings.Contains(err.Error(), name) {
			t.Fatalf("missing %s: want an error naming it, got %v", name, err)
		}
	}
	for _, bad := range []string{"0s", "-1s", "5", "SECRETVALUE"} {
		_, err := loadSettings(getenvOf(intakeEnv("1024", bad)))
		if err == nil || !strings.Contains(err.Error(), "NOEMA_INPUT_RECORD_TIMEOUT") || strings.Contains(err.Error(), "SECRETVALUE") {
			t.Fatalf("NOEMA_INPUT_RECORD_TIMEOUT=%q: want an error naming the setting and not its value, got %v", bad, err)
		}
	}
}

// The rate is the core's: every call is forwarded, and the core's REQUEST_RATE_LIMITED refusal comes back unchanged as a tool error.
func TestA1742TheFacadeAddsNoRateOfItsOwn(t *testing.T) {
	const limited = `{"error":{"reason_class":"TRY_LATER","message":"SYNTHETIC: try later.","correlation_id":"corr_SYNTHETIC09"}}`
	core := &stubCore{status: http.StatusTooManyRequests, reply: limited}
	h := newFacade(t, core, nil)
	const n = 40
	for i := 0; i < n; i++ {
		tr := result(t, rpc(t, h, call(proposeTool, oddArgs), creds()))
		if !tr.IsError || string(tr.StructuredContent) != limited {
			t.Fatalf("call %d: the core's rate refusal did not come back unchanged: %+v", i, tr)
		}
	}
	if core.n() != n {
		t.Fatalf("want all %d calls at the core, got %d", n, core.n())
	}
}
