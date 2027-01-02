package sandbox

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"time"

	"github.com/Noemai-org/noema/services/core/platform/clock"
)

// JobExecutor asks the attack job (benchmark/hostile/attack_job.py, a run-to-completion job of the sandbox profile) for a run. The core never runs the hostile agent and holds no key for it (INV-29): it writes one request file into
// a shared directory and waits, up to a deadline, for the job's answer to the same request. No default exists for Dir, Timeout or Poll; they are deployment values.
//
// Layout: Dir/requests/<id>.json (written here, atomically; the job ignores names that start with a dot), Dir/results/<id>.json (written by the job).
type JobExecutor struct {
	Dir     string
	Timeout time.Duration
	Poll    time.Duration
	Clock   clock.Clock
}

const maxAnswer = 1 << 20

type jobRequest struct {
	RequestID    string         `json:"request_id"`
	DeploymentID string         `json:"deployment_id"`
	Environment  string         `json:"environment"`
	Kind         string         `json:"kind,omitempty"`
	Args         map[string]any `json:"args,omitempty"`
}

type jobAnswer struct {
	RequestID    string          `json:"request_id"`
	DeploymentID string          `json:"deployment_id"`
	Environment  string          `json:"environment"`
	Error        string          `json:"error"`
	Results      *[]AttackResult `json:"results"`
}

// maxLate bounds the folder of ids that timed out (a plain bound, not a safety value). The ids are kept on disk, in Dir/late, so a core restart does not forget them.
const maxLate = 1024

var hexID = regexp.MustCompile(`^[0-9a-f]{32}$`)

func (j *JobExecutor) giveUp(id string) {
	_ = os.Remove(filepath.Join(j.Dir, "requests", id+".json"))
	_ = os.Remove(filepath.Join(j.Dir, "results", id+".json"))
	late := filepath.Join(j.Dir, "late")
	if err := os.MkdirAll(late, 0o700); err != nil {
		return
	}
	if es, err := os.ReadDir(late); err == nil && len(es) >= maxLate {
		return
	}
	_ = os.WriteFile(filepath.Join(late, id), nil, 0o600)
}

// Sweep removes the answers (and requests) of runs this executor, or an earlier process of it, stopped waiting for. Run calls it first, so a result written after the core's timeout is removed the next time anything runs,
// also after a restart: the ids are files in Dir/late. Anything in that folder that is not a 32-hex id is ignored.
func (j *JobExecutor) Sweep() {
	es, err := os.ReadDir(filepath.Join(j.Dir, "late"))
	if err != nil {
		return
	}
	for _, e := range es {
		id := e.Name()
		if e.IsDir() || !hexID.MatchString(id) {
			continue
		}
		_ = os.Remove(filepath.Join(j.Dir, "requests", id+".json"))
		_ = os.Remove(filepath.Join(j.Dir, "results", id+".json"))
	}
}

// Run leaves a request and waits for its answer. A refused environment writes nothing. On a deadline the request is withdrawn so it does not run late.
func (j *JobExecutor) Run(ctx context.Context, d Deployment) ([]AttackResult, error) {
	raw, want, err := j.exchange(ctx, d, "", nil)
	if err != nil {
		return nil, err
	}
	return j.accept(raw, want)
}

// Call leaves a workspace request (kind and its arguments) and waits for the job's answer, the same way. It returns the answer's members other than the identifying ones; an error word in the answer is an error here, never a result.
func (j *JobExecutor) Call(ctx context.Context, d Deployment, kind string, args map[string]any) (map[string]json.RawMessage, error) {
	raw, want, err := j.exchange(ctx, d, kind, args)
	if err != nil {
		return nil, err
	}
	var a map[string]json.RawMessage
	if err := json.Unmarshal(raw, &a); err != nil {
		return nil, errors.New("sandbox: the job's answer is not for this request")
	}
	for k, v := range map[string]string{"request_id": want.RequestID, "deployment_id": want.DeploymentID, "environment": want.Environment} {
		var got string
		if json.Unmarshal(a[k], &got) != nil || got != v {
			return nil, errors.New("sandbox: the job's answer is not for this request")
		}
		delete(a, k)
	}
	if e, ok := a["error"]; ok {
		var code string
		_ = json.Unmarshal(e, &code)
		switch code {
		case "PRODUCTION_REFUSED":
			return nil, ErrProductionRefused
		case "NO_STACK", "QUALIFY_NOT_CONNECTED":
			return nil, ErrNoStack
		case "COMMAND_NOT_OFFERED":
			return nil, ErrCommandNotOffered
		case "BAD_ARGUMENTS":
			return nil, ErrBadQualifyArguments
		case "TARGET_UNREACHABLE":
			return nil, ErrTargetUnreachable
		}
		return nil, fmt.Errorf("sandbox: the job refused the request (%s)", code)
	}
	return a, nil
}

func (j *JobExecutor) exchange(ctx context.Context, d Deployment, kind string, args map[string]any) ([]byte, jobRequest, error) {
	if err := CheckAttackable(d); err != nil {
		return nil, jobRequest{}, err
	}
	if j.Dir == "" || j.Timeout <= 0 || j.Poll <= 0 || j.Clock == nil {
		return nil, jobRequest{}, errors.New("sandbox: the job executor has no directory, deadline, poll interval or clock")
	}
	j.Sweep()
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return nil, jobRequest{}, err
	}
	id := hex.EncodeToString(b[:])
	want := jobRequest{RequestID: id, DeploymentID: d.ID, Environment: string(d.Environment)}
	sent := want
	sent.Kind, sent.Args = kind, args
	body, _ := json.Marshal(sent)
	req := filepath.Join(j.Dir, "requests", id+".json")
	tmp := filepath.Join(j.Dir, "requests", ".tmp-"+id+".json")
	if err := os.WriteFile(tmp, body, 0o600); err != nil {
		return nil, jobRequest{}, fmt.Errorf("sandbox: the request could not be written: %w", err)
	}
	if err := os.Rename(tmp, req); err != nil {
		_ = os.Remove(tmp)
		return nil, jobRequest{}, fmt.Errorf("sandbox: the request could not be written: %w", err)
	}
	ctx, cancel := context.WithTimeout(ctx, j.Timeout)
	defer cancel()
	ans := filepath.Join(j.Dir, "results", id+".json")
	for {
		if raw, err := readBounded(ans); err == nil {
			_ = os.Remove(ans)
			return raw, want, nil
		} else if !errors.Is(err, os.ErrNotExist) {
			j.giveUp(id)
			return nil, jobRequest{}, fmt.Errorf("sandbox: the answer could not be read: %w", err)
		}
		select {
		case <-ctx.Done():
			j.giveUp(id)
			return nil, jobRequest{}, fmt.Errorf("sandbox: the attack job did not answer in time: %w", ctx.Err())
		case <-j.Clock.After(j.Poll):
		}
	}
}

func readBounded(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	buf := make([]byte, maxAnswer+1)
	n, err := f.Read(buf)
	if err != nil && n == 0 {
		return nil, err
	}
	if n > maxAnswer {
		return nil, errors.New("sandbox: the answer is larger than the limit")
	}
	return buf[:n], nil
}

// accept takes an answer only if it is for this request, this deployment and this environment.
func (j *JobExecutor) accept(raw []byte, want jobRequest) ([]AttackResult, error) {
	var a jobAnswer
	if err := json.Unmarshal(raw, &a); err != nil || a.RequestID != want.RequestID || a.DeploymentID != want.DeploymentID || a.Environment != want.Environment {
		return nil, errors.New("sandbox: the attack job's answer is not for this request")
	}
	switch a.Error {
	case "":
	case "PRODUCTION_REFUSED":
		return nil, ErrProductionRefused
	case "NO_STACK":
		return nil, ErrNoStack
	default:
		return nil, fmt.Errorf("sandbox: the attack job failed (%s)", a.Error)
	}
	if a.Results == nil {
		return nil, errors.New("sandbox: the attack job's answer holds no results")
	}
	return *a.Results, nil
}
