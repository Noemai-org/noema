package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/sandbox"
)

// The three settings of the attack job's folder protocol, beside the sandbox package's own three. Each is required when the sandbox is on, and none has a default in code (AGENT-16).
const (
	envSandboxAttackDir      = "NOEMA_SANDBOX_ATTACK_DIR"
	envSandboxAttackTimeout  = "NOEMA_SANDBOX_ATTACK_TIMEOUT"
	envSandboxAttackPoll     = "NOEMA_SANDBOX_ATTACK_POLL"
	envSandboxReadinessParts = "NOEMA_SANDBOX_READINESS_PARTS" // optional as a whole (OD-P-406): which starter scenario stands for each part of the Decurrent-run readiness test
)

var sandboxSettings = []string{sandbox.EnvOpenSignup, sandbox.EnvReadinessTTL, sandbox.EnvMaxBodyBytes, envSandboxAttackDir, envSandboxAttackTimeout, envSandboxAttackPoll}

// noSession is the session source until the accounts service exists (WEB's ACC-01): it knows no session, so every sandbox route answers signed-out. It never makes one (the sandbox package only reads sessions).
type noSession struct{}

func (noSession) Session(*http.Request) (sandbox.Session, bool) { return sandbox.Session{}, false }

// noDeployments is the deployment lookup until sandbox deployments are stored: it finds none, so an attack run on any deployment is "not found", never a run.
type noDeployments struct{}

func (noDeployments) Deployment(_ context.Context, _, _ string) (sandbox.Deployment, bool) {
	return sandbox.Deployment{}, false
}

// mountSandbox adds the sandbox routes (/sandbox/api/v1/...) in front of next when the sandbox is switched on, which is when any of its settings is set. A partly set sandbox stops the start and names what is missing, never a value.
// With none set the sandbox is off: next is returned as it is and the routes do not exist. The attack executor is the folder protocol of JobExecutor, answered by the sandbox profile's attack job (deploy/compose/sandbox-attack-job.yml).
func mountSandbox(env Env, clk clock.Clock, next http.Handler) (http.Handler, error) {
	var missing []string
	set := 0
	for _, n := range sandboxSettings {
		if env.Getenv(n) != "" {
			set++
		} else {
			missing = append(missing, n)
		}
	}
	if set == 0 {
		return next, nil
	}
	if len(missing) > 0 {
		return nil, fmt.Errorf("sandbox: not set: %s", strings.Join(missing, ", "))
	}
	cfg, err := sandbox.LoadConfig(func(k string) (string, bool) { v := env.Getenv(k); return v, v != "" })
	if err != nil {
		return nil, err
	}
	timeout, terr := time.ParseDuration(env.Getenv(envSandboxAttackTimeout))
	poll, perr := time.ParseDuration(env.Getenv(envSandboxAttackPoll))
	if terr != nil || perr != nil || timeout <= 0 || poll <= 0 {
		return nil, errors.New("sandbox: " + envSandboxAttackTimeout + " and " + envSandboxAttackPoll + " must be positive durations")
	}
	exec := &sandbox.JobExecutor{Dir: env.Getenv(envSandboxAttackDir), Timeout: timeout, Poll: poll, Clock: clk}
	var parts *sandbox.ReadinessParts
	if v := env.Getenv(envSandboxReadinessParts); v != "" {
		p, perr := sandbox.ParseReadinessParts(v)
		if perr != nil {
			return nil, perr
		}
		parts = &p
	}
	routes := sandbox.New(cfg, sandbox.Deps{Sessions: noSession{}, Deployments: noDeployments{}, Attacks: exec, Clock: clk, Ports: sandboxPorts(exec), Readiness: parts})
	mux := http.NewServeMux()
	mux.Handle("/sandbox/api/v1/", routes)
	mux.Handle("/", next)
	return mux, nil
}

// sandboxPorts are the workspace ports the job serves (services/core/sandbox JobPorts). The held store is not among them: a held action is a confirmation request of the core, and its adapter is the core's own Trust's.
func sandboxPorts(exec *sandbox.JobExecutor) sandbox.Ports {
	return sandbox.JobPorts{J: exec}.Ports()
}
