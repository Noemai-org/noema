package main

// A1794 survivor kills (M18a, M18b): the process composes the mode route for real. `build` is called with the full settings, and the listener it returns answers on the mode route (a request with no client
// certificate is refused with 401, and a listener built with no route answers 404); the AST test of modes_settings_test.go cannot see a route that is built and then dropped. REQ-TRU-017, AGENT-16. All
// material is SYNTHETIC and made here.

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/platform/clock"
)

// writeBuildEnv writes every file the process reads and returns the environment that names them.
func writeBuildEnv(t *testing.T, withModes bool) envMap {
	t.Helper()
	root := t.TempDir()
	write := func(path, content string, mode os.FileMode) {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), mode); err != nil {
			t.Fatal(err)
		}
	}
	e := full()
	e[EnvDSNDir], e[EnvKeyDir], e[EnvQualificationKeyDir], e[EnvQualificationPublicKeyDir] = filepath.Join(root, "dsn"), filepath.Join(root, "keys"), filepath.Join(root, "qual"), filepath.Join(root, "qualpub")
	if err := os.MkdirAll(filepath.Join(root, "qualpub"), 0o755); err != nil {
		t.Fatal(err)
	}
	write(filepath.Join(root, "dsn", "ten_aa"), "postgres://synthetic:synthetic@127.0.0.1:1/synthetic", 0o400) // a pool connects lazily: nothing listens here
	secret := strings.Repeat("ab", 32)
	write(filepath.Join(root, "keys", "admin.ed25519.1.key"), secret, 0o400)
	write(filepath.Join(root, "qual", "qualification.ed25519.1.key"), strings.Repeat("cd", 32), 0o400) // a SYNTHETIC Ed25519 seed of the identity `qualification` (A2010); ops publishes its public half into qualpub
	ca, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tpl := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "synthetic-ops"}, NotBefore: mEpoch.Add(-time.Hour), NotAfter: mEpoch.Add(time.Hour),
		IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign | x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth, x509.ExtKeyUsageClientAuth}}
	der, err := x509.CreateCertificate(rand.Reader, tpl, tpl, &ca.PublicKey, ca)
	if err != nil {
		t.Fatal(err)
	}
	kb, err := x509.MarshalPKCS8PrivateKey(ca)
	if err != nil {
		t.Fatal(err)
	}
	certPEM := string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}))
	write(filepath.Join(root, "tls", "server.crt"), certPEM, 0o444)
	write(filepath.Join(root, "tls", "server.key"), string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: kb})), 0o400)
	write(filepath.Join(root, "tls", "ca.crt"), certPEM, 0o444)
	e["NOEMA_OPS_TLS_CERT_FILE"], e["NOEMA_OPS_TLS_KEY_FILE"], e["NOEMA_OPS_CLIENT_CA_FILE"] = filepath.Join(root, "tls", "server.crt"), filepath.Join(root, "tls", "server.key"), filepath.Join(root, "tls", "ca.crt")
	if withModes {
		m := modeEnv(t)
		m[EnvPackDir], m[EnvPackManifest] = "../../../../packs", "fintech/manifest.v3.json"
		for k, v := range m {
			e[k] = v
		}
	}
	return e
}

func realEnv(e envMap) Env {
	return Env{Getenv: e.get, ReadDir: os.ReadDir, ReadFile: os.ReadFile}
}

func modeRouteStatus(t *testing.T, e envMap) int {
	t.Helper()
	env := realEnv(e)
	s, err := loadSettings(env)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	l, closePools, err := build(ctx, env, clock.NewManual(mEpoch), s)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	defer closePools()
	rec := httptest.NewRecorder()
	// no TLS state: the route's first act is to refuse a caller with no verified certificate, so a route that exists answers 401 and one that does not answers 404
	l.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/v1/ops/tenants/ten_aa/modes", strings.NewReader("{}")))
	return rec.Code
}

// REQ-TRU-017, AGENT-16 (A1794, M18a and M18b): with the mode settings the listener `build` returns serves the mode route; without them it does not.
func TestBuildServesTheModeRouteWithTheSettingsAndNoRouteWithout(t *testing.T) {
	if got := modeRouteStatus(t, writeBuildEnv(t, true)); got != http.StatusUnauthorized {
		t.Fatalf("with the mode settings the mode route answered %d, want 401 (the route exists and refuses a caller with no certificate)", got)
	}
	if got := modeRouteStatus(t, writeBuildEnv(t, false)); got != http.StatusNotFound {
		t.Fatalf("with no mode settings the mode route answered %d, want 404 (no route)", got)
	}
}

// REQ-TRU-017 (A1794, M18a): the route of the settings is a usable changer, not an empty interface.
func TestTheModeRouteOfTheSettingsIsAChanger(t *testing.T) {
	e := writeBuildEnv(t, true)
	env := realEnv(e)
	s, err := loadSettings(env)
	if err != nil {
		t.Fatal(err)
	}
	mr, err := modeRouteOf(env, clock.NewManual(mEpoch), s, pools{}, nil)
	if err != nil || mr == nil {
		t.Fatalf("modeRouteOf with the mode settings gave %v, %v; want a route", mr, err)
	}
	if _, ok := mr.(*modeChanger); !ok {
		t.Fatalf("the route is %T, want *modeChanger", mr)
	}
}
