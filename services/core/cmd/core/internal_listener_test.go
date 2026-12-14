package main

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
)

type fakeRead struct {
	resp contracts.CandidatesResponseV3
	err  error
	got  contracts.CandidatesRequestV2
}

func (f *fakeRead) Read(_ context.Context, req contracts.CandidatesRequestV2) (contracts.CandidatesResponseV3, error) {
	f.got = req
	return f.resp, f.err
}

const evidenceBody = `{"schema_version":"2.0","tenant_id":"ten_alpha","principal_ref":"usr_one","correlation_id":"corr_one","resource_kind":"res.item","filters":{}}`

func postEvidence(h http.Handler, method, body string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(method, evidenceCandidatesPath, strings.NewReader(body)))
	return rec
}

// REQ-CTX-006, REQ-AMB-002, INV-29: the model's Evidence link is answered by the core's read, and each refusal has its status.
func TestEvidenceHandlerAnswersAndRefuses(t *testing.T) {
	ok := &fakeRead{resp: contracts.CandidatesResponseV3{SchemaVersion: "3.0"}}
	if rec := postEvidence(evidenceHandler(ok), http.MethodPost, evidenceBody); rec.Code != 200 || !strings.Contains(rec.Body.String(), `"3.0"`) || ok.got.TenantId != "ten_alpha" {
		t.Fatalf("answer: %d %s", rec.Code, rec.Body.String())
	}
	if rec := postEvidence(evidenceHandler(&fakeRead{err: errReadTenant}), http.MethodPost, evidenceBody); rec.Code != 403 {
		t.Fatalf("tenant: %d", rec.Code)
	}
	if rec := postEvidence(evidenceHandler(&fakeRead{err: context.DeadlineExceeded}), http.MethodPost, evidenceBody); rec.Code != 503 || strings.Contains(rec.Body.String(), "deadline") {
		t.Fatalf("failure: %d %s", rec.Code, rec.Body.String())
	}
	for name, body := range map[string]string{"unknown field": `{"schema_version":"2.0","extra":1}`, "not json": `x`, "two documents": evidenceBody + evidenceBody} {
		if rec := postEvidence(evidenceHandler(ok), http.MethodPost, body); rec.Code != 400 {
			t.Fatalf("%s: %d", name, rec.Code)
		}
	}
	if rec := postEvidence(evidenceHandler(ok), http.MethodGet, ""); rec.Code != 404 {
		t.Fatalf("get: %d", rec.Code)
	}
}

// INV-29: no setting means no listener; some but not all is a refusal that names the missing settings and never a value.
func TestInternalListenerSettingsAreAllOrNone(t *testing.T) {
	env := func(m map[string]string) Env { return Env{Getenv: func(k string) string { return m[k] }} }
	if s, err := newInternalServer(env(nil), &fakeRead{}); s != nil || err != nil {
		t.Fatalf("off: %v %v", s, err)
	}
	_, err := newInternalServer(env(map[string]string{EnvInternalAddr: ":8443"}), &fakeRead{})
	if err == nil || !strings.Contains(err.Error(), EnvInternalCertFile) || strings.Contains(err.Error(), ":8443") {
		t.Fatalf("partial: %v", err)
	}
}

func testPKI(t *testing.T) (caPEM, srvCert, srvKey, cliCert, cliKey []byte, ca *x509.Certificate) {
	t.Helper()
	caKey, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	caTmpl := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "test synthetic ca"}, NotBefore: time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC), NotAfter: time.Date(2100, 1, 1, 0, 0, 0, 0, time.UTC), IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign}
	caDER, err := x509.CreateCertificate(rand.Reader, caTmpl, caTmpl, &caKey.PublicKey, caKey)
	if err != nil {
		t.Fatal(err)
	}
	ca, _ = x509.ParseCertificate(caDER)
	leaf := func(serial int64, usage x509.ExtKeyUsage) (c, k []byte) {
		key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		tmpl := &x509.Certificate{SerialNumber: big.NewInt(serial), Subject: pkix.Name{CommonName: "leaf"}, NotBefore: time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC), NotAfter: time.Date(2100, 1, 1, 0, 0, 0, 0, time.UTC), ExtKeyUsage: []x509.ExtKeyUsage{usage}, KeyUsage: x509.KeyUsageDigitalSignature, DNSNames: []string{"localhost"}, IPAddresses: []net.IP{net.ParseIP("127.0.0.1")}}
		der, err := x509.CreateCertificate(rand.Reader, tmpl, ca, &key.PublicKey, caKey)
		if err != nil {
			t.Fatal(err)
		}
		kd, _ := x509.MarshalECPrivateKey(key)
		return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: kd})
	}
	srvCert, srvKey = leaf(2, x509.ExtKeyUsageServerAuth)
	cliCert, cliKey = leaf(3, x509.ExtKeyUsageClientAuth)
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: caDER}), srvCert, srvKey, cliCert, cliKey, ca
}

// INV-29: the listener answers a caller with a certificate of the service CA and refuses one without.
func TestInternalListenerRequiresAClientCertificate(t *testing.T) {
	caPEM, sc, sk, cc, ck, ca := testPKI(t)
	files := map[string][]byte{"cert": sc, "key": sk, "ca": caPEM}
	env := Env{
		Getenv: func(k string) string {
			return map[string]string{EnvInternalAddr: "127.0.0.1:0", EnvInternalCertFile: "cert", EnvInternalKeyFile: "key", EnvInternalCAFile: "ca"}[k]
		},
		ReadFile: func(n string) ([]byte, error) { return files[n], nil },
	}
	srv, err := newInternalServer(env, &fakeRead{resp: contracts.CandidatesResponseV3{SchemaVersion: "3.0"}})
	if err != nil || srv == nil {
		t.Fatalf("build: %v", err)
	}
	ts := httptest.NewUnstartedServer(srv.Handler)
	ts.TLS = srv.TLSConfig
	ts.StartTLS()
	defer ts.Close()
	pool := x509.NewCertPool()
	pool.AddCert(ca)
	pair, err := tls.X509KeyPair(cc, ck)
	if err != nil {
		t.Fatal(err)
	}
	with := &http.Client{Transport: &http.Transport{TLSClientConfig: &tls.Config{RootCAs: pool, Certificates: []tls.Certificate{pair}}}}
	resp, err := with.Post(ts.URL+evidenceCandidatesPath, "application/json", strings.NewReader(evidenceBody))
	if err != nil || resp.StatusCode != 200 {
		t.Fatalf("with certificate: %v %v", err, resp)
	}
	_ = resp.Body.Close()
	without := &http.Client{Transport: &http.Transport{TLSClientConfig: &tls.Config{RootCAs: pool}}}
	if r, err := without.Post(ts.URL+evidenceCandidatesPath, "application/json", strings.NewReader(evidenceBody)); err == nil {
		_ = r.Body.Close()
		t.Fatal("a caller with no certificate was answered")
	}
}
