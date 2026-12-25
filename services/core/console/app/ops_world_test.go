package app

// UI-08 slice 3 (REQ-UI-003, REQ-SEC-001, REQ-TRU-010; INV-03, INV-12; A1891, A2021): the world the handoff tests run in. Everything the console reaches is the REAL thing: the console's own process, the
// console_read login of a migrated database, the control plane's listener (cmd/ops/opslistener) over mutual TLS with its real operator-token verifier and the real once-only opening of HO's store, and the
// SYNTHETIC identity provider that issues the token for an action. Only the kill switch, freeze, brake and qualification routes of the listener, which the console never calls, are stubs that refuse.

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/cmd/ops/opslistener"
	"github.com/Noemai-org/noema/services/core/console/settings"
	"github.com/Noemai-org/noema/services/core/execution/brake"
	"github.com/Noemai-org/noema/services/core/execution/controlplane"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/internal/recordsig"
	"github.com/Noemai-org/noema/services/core/internal/testpg"
	"github.com/Noemai-org/noema/services/core/orchestrator/handoff/openstore"
	hsettings "github.com/Noemai-org/noema/services/core/orchestrator/handoff/settings" // the handoff builder's setting store, to say where a tenant's handoffs go
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/ids"
	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/trust/modes"
	"github.com/Noemai-org/noema/services/core/trust/modes/modestore"
	"github.com/Noemai-org/noema/services/core/trust/operator"
)

// pki is a SYNTHETIC operator CA: it signs the control plane's certificate and the console's client certificate.
type pki struct {
	ca    *x509.Certificate
	caKey *ecdsa.PrivateKey
	pem   []byte
}

func newPKI(t *testing.T) *pki {
	t.Helper()
	k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tpl := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "synthetic operator ca"}, NotBefore: clock.System{}.Now().Add(-time.Hour), NotAfter: clock.System{}.Now().Add(time.Hour),
		KeyUsage: x509.KeyUsageCertSign | x509.KeyUsageDigitalSignature, BasicConstraintsValid: true, IsCA: true}
	der, err := x509.CreateCertificate(rand.Reader, tpl, tpl, &k.PublicKey, k)
	if err != nil {
		t.Fatal(err)
	}
	ca, _ := x509.ParseCertificate(der)
	return &pki{ca: ca, caKey: k, pem: pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})}
}

// issue writes a certificate and its key (0400) for a common name, for server or client use, and returns the two paths.
func (p *pki) issue(t *testing.T, dir, name string, server bool, validity time.Duration) (crt, key string) {
	t.Helper()
	k, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	tpl := &x509.Certificate{SerialNumber: big.NewInt(clock.System{}.Now().UnixNano()), Subject: pkix.Name{CommonName: name}, NotBefore: clock.System{}.Now().Add(-time.Minute), NotAfter: clock.System{}.Now().Add(validity),
		KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth}}
	if server {
		tpl.ExtKeyUsage = []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}
		tpl.IPAddresses = []net.IP{net.ParseIP("127.0.0.1")}
	}
	der, err := x509.CreateCertificate(rand.Reader, tpl, p.ca, &k.PublicKey, p.caKey)
	if err != nil {
		t.Fatal(err)
	}
	kd, _ := x509.MarshalECPrivateKey(k)
	crt, key = filepath.Join(dir, name+".crt"), filepath.Join(dir, name+".key")
	if err := os.WriteFile(crt, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0o444); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(key, pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: kd}), 0o400); err != nil {
		t.Fatal(err)
	}
	return crt, key
}

// A pack with one reason the page can put in words. SYNTHETIC; the smallest the loader accepts (manifest version 1).
const packDoc = `{"pack_id":"demo","pack_version":"1.0.0","reason_catalogue":[{"code":"demo.reason.stale","meaning":"The evidence was too old to act on.","produced_by":"POLICY_RULE"}]}`

func writePack(t *testing.T, dir string) (root, manifest string) {
	t.Helper()
	root = filepath.Join(dir, "pack")
	files := map[string]string{
		"demo_v1.json": packDoc, "demo/evidence_mapping/mapping.v1.json": `{"mapping_id":"demo.map.v1","version":1,"ruleset":"demo.rules@1"}`,
		"demo/recon_rules/rules.v1.json":          `{"ruleset_id":"demo.rules","version":1}`,
		"demo/context/injection_patterns.v1.json": `{"pack_id":"demo.ctx.injection_patterns","version":1,"label":"SYNTHETIC","note":"n","patterns":[]}`,
	}
	kinds := map[string]string{"demo_v1.json": "pack", "demo/evidence_mapping/mapping.v1.json": "evidence_mapping", "demo/recon_rules/rules.v1.json": "recon_rules", "demo/context/injection_patterns.v1.json": "injection_patterns"}
	var list []map[string]string
	for rel, body := range files {
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		sum := sha256.Sum256([]byte(body))
		list = append(list, map[string]string{"kind": kinds[rel], "path": rel, "sha256": hex.EncodeToString(sum[:])})
	}
	b, _ := json.Marshal(map[string]any{"manifest_id": "demo.manifest", "version": 1, "label": "SYNTHETIC", "note": "synthetic",
		"expected": map[string]string{"evidence_mapping_id": "demo.map.v1@1", "recon_rule_set_id": "demo.rules@1", "injection_patterns_id": "demo.ctx.injection_patterns@1"}, "files": list})
	if err := os.WriteFile(filepath.Join(root, "demo", "manifest.v1.json"), b, 0o644); err != nil {
		t.Fatal(err)
	}
	return root, "demo/manifest.v1.json"
}

// opsFiles writes what the console needs to reach the control plane and the pack its words come from, and puts their settings in the world's environment. The control plane is not started yet.
func (w *world) opsFiles(t *testing.T) {
	t.Helper()
	w.pki = newPKI(t)
	w.opsPort = freePort(t)
	srvCrt, srvKey := w.pki.issue(t, w.dir, "ops-server", true, time.Hour)
	cliCrt, cliKey := w.pki.issue(t, w.dir, "console-synthetic", false, time.Hour)
	caFile := filepath.Join(w.dir, "ops_ca.pem")
	if err := os.WriteFile(caFile, w.pki.pem, 0o444); err != nil {
		t.Fatal(err)
	}
	w.opsServer = [2]string{srvCrt, srvKey}
	w.opsCA = caFile
	root, manifest := writePack(t, w.dir)
	for k, v := range map[string]string{
		settings.EnvOpsURL: "https://127.0.0.1:" + strconv.Itoa(w.opsPort), settings.EnvOpsCAFile: caFile, settings.EnvOpsClientCertFile: cliCrt, settings.EnvOpsClientKeyFile: cliKey, settings.EnvOpsTimeoutMS: "5000",
		settings.EnvPackDir: root, settings.EnvPackManifest: manifest, settings.EnvPackMaxBytes: "1048576",
	} {
		w.env[k] = v
	}
}

// refusing is a route of the listener the console never calls. It refuses, so a call to it is a visible failure.
type refusing struct{}

var errNotHere = errors.New("this route is not part of the handoff tests")

func (refusing) Set(context.Context, string, string, controlplane.Caller) error   { return errNotHere }
func (refusing) Clear(context.Context, string, string, controlplane.Caller) error { return errNotHere }
func (refusing) Engage(context.Context, string, string, brake.Scope, controlplane.Caller) error {
	return errNotHere
}
func (refusing) Resolve(context.Context, string, string, string, string, controlplane.Caller) error {
	return errNotHere
}
func (refusing) Provision(context.Context, string, contracts.ConnectorQualificationRecordV1, controlplane.Caller) error {
	return errNotHere
}

// opener is the control plane's open route as cmd/ops composes it (cmd/ops/handoffs.go): the token is verified against this tenant and this handoff, its once-only id is spent in the transaction that
// opens the handoff, and the opening is the handoff builder's store. It is written out here because that composition is in package main.
type opener struct {
	verifier *operator.Verifier
	logins   map[string]*pgxpool.Pool
	app      *chain.Appender
	clock    clock.Clock
}

func (o *opener) Open(ctx context.Context, tenantID, bearer, ref string) (opslistener.HandoffOpening, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	v, err := o.verifier.VerifyOpen(bearer, tenantID, ref)
	if err != nil {
		return opslistener.HandoffOpening{}, err
	}
	if !slices.Contains(v.Operator.Permissions, operator.PermissionOpen) {
		return opslistener.HandoffOpening{}, &modes.Refusal{Code: modes.CodeNotPermitted, Reason: "the operator may not open a handoff"}
	}
	login, ok := o.logins[tenantID]
	if !ok {
		return opslistener.HandoffOpening{}, errors.New("no login")
	}
	tx, err := login.Begin(ctx)
	if err != nil {
		return opslistener.HandoffOpening{}, err
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()
	if err := modestore.SpendToken(ctx, tx, v.Operator, o.clock.Now().UTC()); err != nil {
		return opslistener.HandoffOpening{}, err
	}
	op, first, err := (&openstore.Store{Appender: o.app}).Open(ctx, tx, v.Operator.TenantID, v.Operator.PrincipalID, ref)
	switch {
	case errors.Is(err, openstore.ErrNotFound):
		return opslistener.HandoffOpening{}, opslistener.ErrHandoffNotFound
	case errors.Is(err, openstore.ErrShadow):
		return opslistener.HandoffOpening{}, opslistener.ErrHandoffShadow
	case errors.Is(err, openstore.ErrMode):
		return opslistener.HandoffOpening{}, opslistener.ErrHandoffMode
	case err != nil:
		return opslistener.HandoffOpening{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return opslistener.HandoffOpening{}, err
	}
	return opslistener.HandoffOpening{HandoffRef: op.HandoffRef, OpenedBy: op.OpenedBy, OpenedAt: op.OpenedAt, First: first}, nil
}

// ops is a running control plane.
type ops struct {
	stop   func()
	opener *opener
}

// startOps runs the real listener on the port the console's settings name, trusting the tokens the SYNTHETIC provider issues.
func (w *world) startOps(t *testing.T) *ops {
	t.Helper()
	ver, err := operator.NewVerifier(operator.Config{Keys: map[string]*ecdsa.PublicKey{w.idp.Kid: w.idp.ECPublicKey()}, Issuer: w.idp.Issuer(), MaxLifetime: 15 * time.Minute, Skew: 30 * time.Second, Clock: clock.System{}})
	if err != nil {
		t.Fatal(err)
	}
	clk := clock.System{}
	op := &opener{verifier: ver, logins: map[string]*pgxpool.Pool{"ten_aa": w.adminLogin(t, "ten_aa"), "ten_bb": w.adminLogin(t, "ten_bb")}, app: w.appender(t), clock: clk}
	idsGen := ids.New(clk, nil)
	l, err := opslistener.New(opslistener.Config{
		ServerCertFile: w.opsServer[0], ServerKeyFile: w.opsServer[1], ClientCAFile: w.opsCA, ReadFile: os.ReadFile, ReadSecret: os.ReadFile, Clock: clk, Switch: refusing{},
		CorrelationIDs: func() (string, error) { return idsGen.ID("corr") }, HeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 16384,
		WriteTimeout: 10 * time.Second, MaxCertValidity: 2 * time.Hour, Freezes: refusing{}, Brakes: refusing{}, Qualifications: refusing{}, Handoffs: op,
	})
	if err != nil {
		t.Fatal(err)
	}
	ln, err := net.Listen("tcp", "127.0.0.1:"+strconv.Itoa(w.opsPort))
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { defer close(done); _ = l.Serve(ctx, ln) }()
	o := &ops{opener: op}
	var once sync.Once
	o.stop = func() { once.Do(func() { cancel(); <-done }) }
	t.Cleanup(o.stop)
	return o
}

// adminLogin is the tenant's admin emitter login, made once: the control plane opens with it and the seeds say where handoffs go with it.
func (w *world) adminLogin(t *testing.T, tenant string) *pgxpool.Pool {
	t.Helper()
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.admins == nil {
		w.admins = map[string]*pgxpool.Pool{}
	}
	if p, ok := w.admins[tenant]; ok {
		return p
	}
	p := testpg.EmitterLogin(t, w.admin, w.baseDSN, tenant, "admin")
	w.admins[tenant] = p
	return p
}

func (w *world) appender(t *testing.T) *chain.Appender {
	t.Helper()
	clk := clock.System{}
	return &chain.Appender{Clock: clk, IDs: ids.New(clk, nil), Signers: recordsig.All(t, w.admin, "console-handoffs", nil)}
}

// seeds puts handoffs on the Record the way Trust does: an ESCALATE decision in a mode, bound to the tenant's setting.
type seeds struct {
	t     *testing.T
	w     *world
	rec   *chain.Appender
	trust map[string]*pgxpool.Pool
	admin map[string]*pgxpool.Pool
}

func (w *world) seeds(t *testing.T) *seeds {
	t.Helper()
	s := &seeds{t: t, w: w, rec: w.appender(t), trust: map[string]*pgxpool.Pool{}, admin: map[string]*pgxpool.Pool{}}
	for _, tenant := range []string{"ten_aa", "ten_bb"} {
		s.trust[tenant] = testpg.EmitterLogin(t, w.admin, w.baseDSN, tenant, "core-trust")
		s.admin[tenant] = w.adminLogin(t, tenant)
		s.setting(tenant)
	}
	return s
}

func (s *seeds) tx(p *pgxpool.Pool, f func(context.Context, pgx.Tx) error) {
	s.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	tx, err := p.Begin(ctx)
	if err != nil {
		s.t.Fatal(err)
	}
	defer tx.Rollback(ctx) //nolint:errcheck // a commit makes it a no-op
	if err := f(ctx, tx); err != nil {
		s.t.Fatal(err)
	}
	if err := tx.Commit(ctx); err != nil {
		s.t.Fatal(err)
	}
}

// setting says where the tenant's handoffs go: its own console, which is what this build has.
func (s *seeds) setting(tenant string) {
	s.t.Helper()
	r, err := hsettings.Parse([]byte(`{"schema_version":"1.0","capability_id":"","expected_version":0,"destination":"CONSOLE_ONLY","label":"Operator console"}`))
	if err != nil {
		s.t.Fatal(err)
	}
	s.tx(s.admin[tenant], func(ctx context.Context, tx pgx.Tx) error {
		_, err := (&hsettings.Store{Appender: s.rec}).Set(ctx, tx, tenant, "operator:op_synthetic_1", "corr_setting01", r)
		return err
	})
}

// escalated is a handoff of the tenant: an ESCALATE decision in the mode, with the reason and whether its target was confirmed.
func (s *seeds) escalated(tenant, suffix, mode string, confirmed bool) string {
	s.t.Helper()
	return s.escalatedWith(tenant, suffix, mode, confirmed, "****8213", "demo.reason.stale")
}

// escalatedWith is escalated with the target's masked last four and the reason code of the decision, so a browser test can tell its own handoff from the others on the page.
func (s *seeds) escalatedWith(tenant, suffix, mode string, confirmed bool, mask, reason string) string {
	s.t.Helper()
	p := map[string]any{"decision_id": "dec_" + suffix, "decision_outcome": "ESCALATE", "mode": mode, "handoff_setting": map[string]any{"capability_id": "", "config_version": 1},
		"reason_codes": []string{reason}, "handoff": map[string]any{"unresolved": "syn.cap.one", "target_confirmed": confirmed, "target_masked": "syn.item:" + mask, "evidence_ref": "ctx_01"}}
	version, _ := contracts.EventMinor("DECISION_MADE")
	s.tx(s.trust[tenant], func(ctx context.Context, tx pgx.Tx) error {
		_, err := s.rec.Append(ctx, tx, chain.Event{TenantID: tenant, CorrelationID: "corr_" + suffix, WrittenBy: "core-trust", Actor: "core-trust", EventType: "DECISION_MADE", ObjectRef: "dec_" + suffix, SchemaVersion: version, Payload: p})
		return err
	})
	return "hof_" + suffix
}

// recorded counts what the database holds of the openings: the Record's HANDOFF_OPENED events and the handoff_opened rows of a tenant, and the once-only ids spent.
func (w *world) recorded(t *testing.T, tenant string) (events, rows, spent int) {
	t.Helper()
	ctx := context.Background()
	for q, dst := range map[string]*int{
		`SELECT count(*) FROM record_event WHERE tenant_id = '` + tenant + `' AND event_type = 'HANDOFF_OPENED'`: &events,
		`SELECT count(*) FROM handoff_opened WHERE tenant_id = '` + tenant + `'`:                                 &rows,
		`SELECT count(*) FROM operator_token_spent`:                                                              &spent,
	} {
		if err := w.admin.QueryRow(ctx, q).Scan(dst); err != nil {
			t.Fatal(err)
		}
	}
	return
}
