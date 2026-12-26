package main

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"os"
	"sync"
	"sync/atomic"

	"go.temporal.io/sdk/client"
	temporallog "go.temporal.io/sdk/log"
	"go.temporal.io/sdk/worker"

	"github.com/Noemai-org/noema/services/core/platform/redaction"
	"github.com/Noemai-org/noema/services/core/trust/grants/keyfiles"
)

// worker_dial.go: the real connection to Temporal (STM-04 slice 2). Always TLS with the server verified; the client certificate is sent only when configured (A310, DEBT-46: the bench
// Temporal does not authenticate clients for now). There is no plain connection to fall back to.

type sdkConnection struct {
	c client.Client
	f *fatalState
}

func (s sdkConnection) NewWorker(taskQueue string) temporalWorker {
	return worker.New(s.c, taskQueue, workerOptions(s.f))
}

// Fatal delivers, once, the error that stopped the worker on its own.
func (s sdkConnection) Fatal() <-chan error { return s.f.Fatal() }

// Ready is false once the worker has died on its own.
func (s sdkConnection) Ready() bool { return s.f.Ready() }

// fatalState records the one fatal error of a worker (REQ-OPS-003, AGENT-07). The SDK calls OnFatalError from its own goroutines, so report never blocks and starts no goroutine: the
// first error goes into a channel of one, later ones are dropped, and readiness turns false. Nothing in the error is logged or rewritten here.
type fatalState struct {
	once sync.Once
	ch   chan error
	dead atomic.Bool
}

func newFatalState() *fatalState { return &fatalState{ch: make(chan error, 1)} }

func (f *fatalState) report(err error) {
	if err == nil {
		return
	}
	f.once.Do(func() {
		f.dead.Store(true)
		f.ch <- err
	})
}

// Fatal delivers the first fatal error once. It is never closed.
func (f *fatalState) Fatal() <-chan error { return f.ch }

// Ready is false once a fatal error was reported.
func (f *fatalState) Ready() bool { return !f.dead.Load() }

// workerOptions wires the SDK's fatal callback into f, and gives the work in flight the process's existing shutdownTimeout to finish on stop (A2278: no new value). Nothing else
// about the worker is set here (no option is a safety setting, AGENT-16).
func workerOptions(f *fatalState) worker.Options {
	return worker.Options{OnFatalError: f.report, WorkerStopTimeout: shutdownTimeout}
}

func (s sdkConnection) Close() { s.c.Close() }

// CheckHealth asks the Temporal server whether it is serving (the SDK's own health check): the readiness probe of the workflow engine (OBS-05). The error is never shown to a caller.
func (s sdkConnection) CheckHealth(ctx context.Context) error {
	_, err := s.c.CheckHealth(ctx, &client.CheckHealthRequest{})
	return err
}

// temporalWorkerIdentity is the identity the core gives the Temporal client, in place of the SDK's default (the process id and the host name). The default is printed on every worker line of the
// core's log and can hold a long digit run that the leak scan refuses (A1260); a fixed name carries no host and no process.
const temporalWorkerIdentity = "noema-core"

// temporalOptions are the client's options: the address, the namespace, the TLS configuration and the fixed identity.
func temporalOptions(cfg *WorkerConfig, tc *tls.Config) client.Options {
	return client.Options{HostPort: cfg.Address, Namespace: cfg.Namespace, Identity: temporalWorkerIdentity, Logger: temporalLogger(os.Stderr), ConnectionOptions: client.ConnectionOptions{TLS: tc}}
}

// temporalLogger is the SDK's logger behind the mandatory redactor (REQ-SEC-003, AGENT-13). The SDK's own default logger prints the workflow and run identifiers as they are, and a run
// identifier can hold a digit run of eight that the leak scan refuses; through the redactor every run is masked to its last four, and the level stays as the SDK's default (A1264).
func temporalLogger(w io.Writer) temporallog.Logger {
	h := redaction.New().Handler(slog.NewJSONHandler(w, &slog.HandlerOptions{Level: slog.LevelDebug}))
	return temporallog.NewStructuredLogger(slog.New(h))
}

// dialTemporal connects as the configured namespace. The ConnectionOptions carry the TLS configuration when there is one.
func dialTemporal(_ context.Context, cfg *WorkerConfig) (Connection, error) {
	tc, err := temporalTLS(cfg)
	if err != nil {
		return nil, err
	}
	c, err := client.Dial(temporalOptions(cfg, tc))
	if err != nil {
		return nil, err
	}
	return sdkConnection{c: c, f: newFatalState()}, nil
}

// temporalTLS builds the client's TLS configuration from the CA that signs the server and, when configured, the client certificate and key. TLS 1.3 at least, the server name is the host
// of the address, and a CA file with no certificate in it is refused. Errors name the setting and never a path or file content.
func temporalTLS(cfg *WorkerConfig) (*tls.Config, error) {
	var certs []tls.Certificate
	if cfg.TLS.CertFile != "" || cfg.TLS.KeyFile != "" {
		certPEM, err := os.ReadFile(cfg.TLS.CertFile)
		if err != nil {
			return nil, fmt.Errorf("%s and %s: the client certificate and key cannot be loaded", EnvTemporalTLSCert, EnvTemporalTLSKey)
		}
		keyPEM, err := keyfiles.ReadFile(cfg.TLS.KeyFile, privateKeyMaxBytes) // a private key is a secret: the shared checked reader (SEC-09, REQ-SEC-009, INV-29)
		if err != nil {
			return nil, fmt.Errorf("%s: the file cannot be used as a secret (a regular file you own, mode 0400, no link)", EnvTemporalTLSKey)
		}
		cert, err := tls.X509KeyPair(certPEM, keyPEM)
		if err != nil {
			return nil, fmt.Errorf("%s and %s: the client certificate and key cannot be loaded", EnvTemporalTLSCert, EnvTemporalTLSKey)
		}
		certs = []tls.Certificate{cert}
	}
	pem, err := os.ReadFile(cfg.TLS.CAFile)
	if err != nil {
		return nil, fmt.Errorf("%s: the CA file cannot be read", EnvTemporalTLSCA)
	}
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(pem) {
		return nil, fmt.Errorf("%s: the file holds no certificate", EnvTemporalTLSCA)
	}
	host, _, err := net.SplitHostPort(cfg.Address)
	if err != nil || host == "" {
		return nil, errors.New(EnvTemporalAddress + ": must be host:port")
	}
	return &tls.Config{Certificates: certs, RootCAs: pool, ServerName: host, MinVersion: tls.VersionTLS13}, nil
}
