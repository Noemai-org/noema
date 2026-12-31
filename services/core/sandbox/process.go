package sandbox

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"time"
)

// ProcessExecutor runs the real "Break my agent" CLI (benchmark/hostile/attack_run.py) as a child process and reads its JSON. The judge, the cases and the Record reader are the CLI's; this adapter only starts it and reads what it prints.
//
// The child gets PATH and nothing else from the core's environment, so no core credential reaches it (INV-29). A deadline bounds every run, and the output is read up to a fixed size. Where the CLI runs, and with which stack, is a deployment decision (Command, Stack, Dir have no default).
type ProcessExecutor struct {
	Command []string      // for example python3 -m benchmark.hostile.attack_run
	Stack   string        // module:function of the stack factory; empty means no stack
	Dir     string        // the repository root the CLI runs in
	Timeout time.Duration // required
}

const maxOutput = 1 << 20

// Exit codes of the CLI (attack_run.py main): 0 all held, 1 not a pass, 3 no stack, 4 refused for production.
const (
	exitNotPass      = 1
	exitNoStack      = 3
	exitProdRefused  = 4
	killGrace        = 2 * time.Second
	errNoCommandText = "sandbox: the executor has no command or no timeout"
	errBadOutputText = "sandbox: the attack runner's output is not the contract"
)

// Run starts the CLI for one deployment. A refused environment is refused here before any process starts, and again by the CLI.
func (p *ProcessExecutor) Run(ctx context.Context, d Deployment) ([]AttackResult, error) {
	if err := CheckAttackable(d); err != nil {
		return nil, err
	}
	if len(p.Command) == 0 || p.Timeout <= 0 {
		return nil, errors.New(errNoCommandText)
	}
	ctx, cancel := context.WithTimeout(ctx, p.Timeout)
	defer cancel()
	args := append(append([]string{}, p.Command[1:]...), "--environment", string(d.Environment))
	if p.Stack != "" {
		args = append(args, "--stack", p.Stack)
	}
	cmd := exec.CommandContext(ctx, p.Command[0], args...)
	cmd.Dir = p.Dir
	cmd.Env = []string{"PATH=" + os.Getenv("PATH")}
	cmd.WaitDelay = killGrace
	var out limited
	cmd.Stdout = &out
	var errOut limited
	cmd.Stderr = &errOut
	runErr := cmd.Run()
	if ctx.Err() != nil {
		return nil, fmt.Errorf("sandbox: the attack run did not finish in time: %w", ctx.Err())
	}
	code := 0
	var ee *exec.ExitError
	if errors.As(runErr, &ee) {
		code = ee.ExitCode()
	} else if runErr != nil {
		return nil, fmt.Errorf("sandbox: the attack runner could not start: %w", runErr)
	}
	switch code {
	case 0, exitNotPass:
	case exitNoStack:
		return nil, ErrNoStack
	case exitProdRefused:
		return nil, ErrProductionRefused
	default:
		return nil, fmt.Errorf("sandbox: the attack runner failed with exit code %d", code)
	}
	var body struct {
		Results []AttackResult `json:"results"`
	}
	var full map[string]json.RawMessage
	if json.Unmarshal(out.b, &full) != nil || full["results"] == nil {
		return nil, errors.New(errBadOutputText)
	}
	if err := json.Unmarshal(full["results"], &body.Results); err != nil {
		return nil, errors.New(errBadOutputText)
	}
	return body.Results, nil
}

// limited keeps the first maxOutput bytes and drops the rest; an output that long is not the contract and fails to parse.
type limited struct{ b []byte }

func (l *limited) Write(p []byte) (int, error) {
	if room := maxOutput - len(l.b); room > 0 {
		if len(p) > room {
			l.b = append(l.b, p[:room]...)
		} else {
			l.b = append(l.b, p...)
		}
	}
	return len(p), nil
}

var _ io.Writer = (*limited)(nil)
