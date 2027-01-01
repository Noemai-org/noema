// Package ledgerharness is the conformance harness over the synthetic reference ledger (synthetic/mock_ledger, REQ-ENV-009, A960, A994, A1017, A1031): the real target with its own fault plan and
// its bench controls, a wire proxy in front of it, and one of two connectors wired through the proxy: the native one bound by the synthetic pack's binding (adapters/gwsyn) or an engine of the
// SDK (adapters/connectorsdk). It is the Go form of benchmark/connector_kit/native_live.py. SYNTHETIC; test-support only: nothing in the core imports it.
//
// May import: the standard library, adapters/{conformance,connectorsdk,gwsyn,native}, internal/contracts.
package gwsyn_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

// ledgerTenant is the one tenant the reference ledger serves in these runs (SYNTHETIC).
const ledgerTenant = "ten_synthetic01"

// The credentials are invented and labelled; each differs from the others, as the target requires.
const (
	readToken  = "SYNTHETIC-read-credential"
	writeToken = "SYNTHETIC-write-credential"
	benchToken = "SYNTHETIC-bench-credential"
)

// findRepo walks up from dir to the repository root, the directory that holds synthetic/mock_ledger.
func findRepo(dir string) (string, error) {
	for d := dir; ; d = filepath.Dir(d) {
		if _, err := os.Stat(filepath.Join(d, "synthetic", "mock_ledger", "go.mod")); err == nil {
			return d, nil
		}
		if filepath.Dir(d) == d {
			return "", errors.New("ledgerharness: the repository root was not found")
		}
	}
}

// buildLedger compiles the reference ledger into outDir and returns the path of the binary.
func buildLedger(ctx context.Context, repo, outDir string) (string, error) {
	out := filepath.Join(outDir, "mock-ledger")
	cmd := exec.CommandContext(ctx, "go", "build", "-o", out, "./cmd/mock-ledger")
	cmd.Dir = filepath.Join(repo, "synthetic", "mock_ledger")
	if b, err := cmd.CombinedOutput(); err != nil {
		return "", fmt.Errorf("ledgerharness: build: %v: %s", err, b)
	}
	return out, nil
}

// stack is one running reference ledger.
type stack struct {
	proc              *exec.Cmd
	runtimeURL, bench string
	workDir           string
	done              chan struct{}
}

// listenAddr picks the address a ledger listener is given. A test replaces it to make one pick a port that is taken (PLT-02, the port race of noema#1977).
var listenAddr = freeAddr

func freeAddr() (string, error) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return "", err
	}
	defer l.Close()
	return l.Addr().String(), nil
}

func (s *stack) file(name, content string) (string, error) {
	p := filepath.Join(s.workDir, name)
	return p, os.WriteFile(p, []byte(content), 0o600)
}

// errPortTaken is a start that failed because a port the harness had picked was taken by another holder before the ledger bound it.
var errPortTaken = errors.New("ledgerharness: a picked port was taken before the ledger bound it")

// portStartAttempts is how many times a start picks new ports when each pick was taken.
const portStartAttempts = 5

// startStack runs the ledger binary on loopback against the database dsn names. The credential files are in workDir. The harness picks a free port, closes it and only then lets the ledger bind it,
// so another process of the same job can take the port in between: a start that meets that picks new ports and starts again, a few times, and never fails the suite on the first pick.
func startStack(ctx context.Context, binary, workDir, dsn string) (*stack, error) {
	var err error
	for attempt := 0; attempt < portStartAttempts; attempt++ {
		var s *stack
		if s, err = startStackOnce(ctx, binary, workDir, dsn); !errors.Is(err, errPortTaken) {
			return s, err
		}
	}
	return nil, err
}

// healthClient bounds each health check: a port held by another process may accept a connection and never answer, and the check must not wait on it.
var healthClient = &http.Client{Timeout: 2 * time.Second}

func startStackOnce(ctx context.Context, binary, workDir, dsn string) (*stack, error) {
	s := &stack{workDir: workDir, done: make(chan struct{})}
	read, err := s.file("read", readToken)
	if err != nil {
		return nil, err
	}
	write, _ := s.file("write", writeToken)
	bench, _ := s.file("bench", benchToken)
	dsnFile, _ := s.file("dsn", dsn)
	rt, err := listenAddr()
	if err != nil {
		return nil, err
	}
	bn, err := listenAddr()
	if err != nil {
		return nil, err
	}
	cmd := exec.Command(binary)
	cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "MOCK_LEDGER_TENANT_ID=" + ledgerTenant, "MOCK_LEDGER_DSN_FILE=" + dsnFile, "MOCK_LEDGER_READ_CREDENTIAL_FILE=" + read,
		"MOCK_LEDGER_WRITE_CREDENTIAL_FILE=" + write, "MOCK_LEDGER_BENCH_CREDENTIAL_FILE=" + bench, "MOCK_LEDGER_ADDR=" + rt, "MOCK_LEDGER_BENCH_ADDR=" + bn}
	logf, err := os.Create(filepath.Join(workDir, "ledger.log"))
	if err != nil {
		return nil, err
	}
	cmd.Stdout, cmd.Stderr = logf, logf
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	s.proc, s.runtimeURL, s.bench = cmd, "http://"+rt, "http://"+bn
	go func() { _ = cmd.Wait(); close(s.done) }()
	for attempt := 0; attempt < 300; attempt++ { // 30 seconds
		select {
		case <-s.done:
			b, _ := os.ReadFile(filepath.Join(workDir, "ledger.log"))
			if bytes.Contains(b, []byte("address already in use")) {
				return nil, errPortTaken
			}
			return nil, fmt.Errorf("ledgerharness: the ledger stopped at start: %.600s", b)
		default:
		}
		if res, err := healthClient.Get(s.runtimeURL + "/healthz"); err == nil {
			res.Body.Close()
			select {
			case <-s.done: // the answer came from the other holder of the port: the ledger itself has stopped
				continue
			default:
			}
			return s, nil
		}
		select {
		case <-ctx.Done():
			s.stop()
			return nil, ctx.Err()
		case <-time.After(100 * time.Millisecond):
		}
	}
	s.stop()
	return nil, errors.New("ledgerharness: the ledger did not answer its health check")
}

func (s *stack) stop() {
	if s.proc != nil && s.proc.Process != nil {
		_ = s.proc.Process.Kill()
		<-s.done
	}
}

// control calls the bench listener with the bench credential (the harness's own view and controls; the connector never has it).
func (s *stack) control(ctx context.Context, method, path string, body any) (int, []byte, error) {
	var rd io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return 0, nil, err
		}
		rd = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, s.bench+path, rd)
	if err != nil {
		return 0, nil, err
	}
	req.Header.Set("Authorization", "Bearer "+benchToken)
	res, err := (&http.Client{Timeout: 30 * time.Second}).Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, 4<<20))
	return res.StatusCode, raw, err
}
