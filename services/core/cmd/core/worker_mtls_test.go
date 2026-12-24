package main

// STM-04: the worker reaches Temporal over mutual TLS (PERD 36.1, INV-29; A310's exception for a client with no certificate ends with DEBT-46). The server here is a real TLS 1.3 endpoint that
// requires a client certificate, as the bench Temporal does. Keys and certificates are made per test and are SYNTHETIC (AGENT-25).

import (
	"crypto/tls"
	"crypto/x509"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"go.temporal.io/sdk/client"
)

// temporalFiles writes a client certificate, its key and the CA the client trusts, as the core reads them.
func temporalFiles(t *testing.T, client, server testCA) WorkerTLS {
	t.Helper()
	cert, key := client.issue(t, "core-temporal", false)
	f := writeMTLS(t, cert, key, server.pem)
	return WorkerTLS{CertFile: f.cert, KeyFile: f.key, CAFile: f.ca}
}

// mutualEndpoint is a TLS 1.3 endpoint that requires a client certificate of its CA. It answers every call "unimplemented", which the SDK's first call accepts, so a dial succeeds exactly
// when the handshake does. calls counts what got through.
func mutualEndpoint(t *testing.T, ca testCA) (address string, calls *atomic.Int64) {
	t.Helper()
	certPEM, keyPEM := ca.issue(t, "temporal", true)
	pair, err := tls.X509KeyPair(certPEM, keyPEM)
	if err != nil {
		t.Fatal(err)
	}
	pool := x509.NewCertPool()
	pool.AddCert(ca.cert)
	calls = new(atomic.Int64)
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		w.Header().Set("Content-Type", "application/grpc")
		w.Header().Set("Grpc-Status", "12")
	}))
	srv.EnableHTTP2 = true
	srv.TLS = &tls.Config{Certificates: []tls.Certificate{pair}, ClientCAs: pool, ClientAuth: tls.RequireAndVerifyClientCert, MinVersion: tls.VersionTLS13}
	srv.StartTLS()
	t.Cleanup(srv.Close)
	return srv.Listener.Addr().String(), calls
}

func TestTheWorkerConnectsToATemporalThatRequiresItsCertificate(t *testing.T) {
	ca := newTestCA(t, "ca")
	addr, calls := mutualEndpoint(t, ca)
	conn, err := dialTemporal(t.Context(), &WorkerConfig{Address: addr, Namespace: "noema", TLS: temporalFiles(t, ca, ca)})
	if err != nil {
		t.Fatalf("the core's own certificate was refused: %v", err)
	}
	conn.Close()
	if calls.Load() == 0 {
		t.Fatal("no call reached the endpoint: the dial proves nothing")
	}
}

// A client with no certificate, or with one of another CA, is refused by the server, and a server of another CA is refused by the core. No call reaches the server in any of them.
func TestTemporalRefusesAClientWithoutItsCertificateAndTheCoreRefusesAnotherServer(t *testing.T) {
	ca, other := newTestCA(t, "ca"), newTestCA(t, "other")
	addr, calls := mutualEndpoint(t, ca)
	good := &WorkerConfig{Address: addr, Namespace: "noema", TLS: temporalFiles(t, ca, ca)}

	none, err := temporalTLS(good)
	if err != nil {
		t.Fatal(err)
	}
	none.Certificates = nil // the client the core refuses to build, built by hand: the server is what refuses it
	if c, err := client.Dial(temporalOptions(good, none)); err == nil {
		c.Close()
		t.Error("a client with no certificate was served")
	}
	for name, files := range map[string]WorkerTLS{
		"a certificate of another CA": temporalFiles(t, other, ca),
		"a server of another CA":      temporalFiles(t, ca, other),
	} {
		if c, err := dialTemporal(t.Context(), &WorkerConfig{Address: addr, Namespace: "noema", TLS: files}); err == nil {
			c.Close()
			t.Errorf("%s: connected", name)
		}
	}
	if n := calls.Load(); n != 0 {
		t.Errorf("%d calls reached the server from clients it must refuse", n)
	}
}

// A half-set TLS configuration starts no worker and is named: each of the three files missing, alone or together. The CA alone was allowed while the bench Temporal asked for no
// certificate (A310); it is a half configuration now.
func TestAHalfSetTemporalTLSConfigurationStartsNoWorker(t *testing.T) {
	const cert, key, ca = EnvTemporalTLSCert, EnvTemporalTLSKey, EnvTemporalTLSCA
	for _, missing := range [][]string{{cert}, {key}, {ca}, {cert, key}, {cert, ca}, {key, ca}, {cert, key, ca}} {
		set := goodWorker()
		for _, n := range missing {
			delete(set, n)
		}
		cfg, err := LoadWorkerConfig(workerEnv(set))
		if cfg != nil || err == nil || !strings.Contains(err.Error(), "NOEMA_TEMPORAL_TLS_") {
			t.Errorf("without %v: %+v, %v; want a refusal that names a TLS setting", missing, cfg, err)
		}
		set[EnvInvestigationStartTimeout] = "30000"
		named := strings.Join(workerMissing(workerEnv(set)), ",")
		for _, n := range missing {
			if !strings.Contains(named, n) {
				t.Errorf("without %v: readiness names %q, want %s in it", missing, named, n)
			}
		}
		var log []string
		if w, err := buildComposedWorker(t.Context(), workerEnv(set), mcWorkerDeps(&log, nil, true)); w != nil || err != nil || len(log) != 0 {
			t.Errorf("without %v: worker %v, error %v, events %v; want no worker and no dial", missing, w, err, log)
		}
	}
	files := temporalFiles(t, newTestCA(t, "ca"), newTestCA(t, "server"))
	if tc, err := temporalTLS(&WorkerConfig{Address: "temporal:7233", TLS: WorkerTLS{CAFile: files.CAFile}}); tc != nil || err == nil || !strings.Contains(err.Error(), cert) {
		t.Errorf("a configuration with no client pair: %v, %v; want a refusal that names it", tc, err)
	}
}
