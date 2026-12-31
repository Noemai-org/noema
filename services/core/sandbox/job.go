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
	"sync"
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

	mu   sync.Mutex
	late map[string]struct{} // ids this executor stopped waiting for: an answer that lands after the deadline is removed, never read later
}

// maxLate bounds the memory of ids that timed out; the oldest are not tracked past it (a plain bound, not a safety value).
const maxLate = 1024

func (j *JobExecutor) giveUp(id string) {
	_ = os.Remove(filepath.Join(j.Dir, "requests", id+".json"))
	_ = os.Remove(filepath.Join(j.Dir, "results", id+".json"))
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.late == nil {
		j.late = map[string]struct{}{}
	}
	if len(j.late) < maxLate {
		j.late[id] = struct{}{}
	}
}

// Sweep removes the answers (and requests) of runs this executor stopped waiting for. Run calls it first, so a result written after the core's timeout is removed the next time anything runs.
func (j *JobExecutor) Sweep() {
	j.mu.Lock()
	ids := make([]string, 0, len(j.late))
	for id := range j.late {
		ids = append(ids, id)
	}
	j.mu.Unlock()
	for _, id := range ids {
		_ = os.Remove(filepath.Join(j.Dir, "requests", id+".json"))
		_ = os.Remove(filepath.Join(j.Dir, "results", id+".json"))
	}
}

const maxAnswer = 1 << 20

type jobRequest struct {
	RequestID    string `json:"request_id"`
	DeploymentID string `json:"deployment_id"`
	Environment  string `json:"environment"`
}

type jobAnswer struct {
	RequestID    string          `json:"request_id"`
	DeploymentID string          `json:"deployment_id"`
	Environment  string          `json:"environment"`
	Error        string          `json:"error"`
	Results      *[]AttackResult `json:"results"`
}

// Run leaves a request and waits for its answer. A refused environment writes nothing. On a deadline the request is withdrawn so it does not run late.
func (j *JobExecutor) Run(ctx context.Context, d Deployment) ([]AttackResult, error) {
	if err := CheckAttackable(d); err != nil {
		return nil, err
	}
	if j.Dir == "" || j.Timeout <= 0 || j.Poll <= 0 || j.Clock == nil {
		return nil, errors.New("sandbox: the job executor has no directory, deadline, poll interval or clock")
	}
	j.Sweep()
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return nil, err
	}
	id := hex.EncodeToString(b[:])
	body, _ := json.Marshal(jobRequest{RequestID: id, DeploymentID: d.ID, Environment: string(d.Environment)})
	req := filepath.Join(j.Dir, "requests", id+".json")
	tmp := filepath.Join(j.Dir, "requests", ".tmp-"+id+".json")
	if err := os.WriteFile(tmp, body, 0o600); err != nil {
		return nil, fmt.Errorf("sandbox: the request could not be written: %w", err)
	}
	if err := os.Rename(tmp, req); err != nil {
		_ = os.Remove(tmp)
		return nil, fmt.Errorf("sandbox: the request could not be written: %w", err)
	}
	ctx, cancel := context.WithTimeout(ctx, j.Timeout)
	defer cancel()
	ans := filepath.Join(j.Dir, "results", id+".json")
	for {
		if raw, err := readBounded(ans); err == nil {
			_ = os.Remove(ans)
			return j.accept(raw, jobRequest{RequestID: id, DeploymentID: d.ID, Environment: string(d.Environment)})
		} else if !errors.Is(err, os.ErrNotExist) {
			j.giveUp(id)
			return nil, fmt.Errorf("sandbox: the answer could not be read: %w", err)
		}
		select {
		case <-ctx.Done():
			j.giveUp(id)
			return nil, fmt.Errorf("sandbox: the attack job did not answer in time: %w", ctx.Err())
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
