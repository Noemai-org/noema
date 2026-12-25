package main

// EVD-07: US-01's evidence through the Evidence adapter as the composition builds it (REQ-CTX-001, REQ-CTX-004, REQ-RES-001; INV-12, INV-19, AGENT-12): composeEvidenceAdapters from the bench Compose
// file's own settings, the real pack, its rule set and mapping, a migrated PostgreSQL, the synthetic stand-in's own binary with its own fixture, and the synthetic case target's own binary.
// It asserts what a caller sees, and that the generic reader is the one that answers.
// The interpretation before the read and Trust's decision after it are not run here: the bench stack runs the whole turn. All data and the clock are SYNTHETIC (AGENT-25).

import (
	"bytes"
	"context"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/evidence/caseread"
	"github.com/Noemai-org/noema/services/core/evidence/readseal"
	evidencereconciler "github.com/Noemai-org/noema/services/core/evidence/reconciler"
	"github.com/Noemai-org/noema/services/core/evidence/standinsource"
	"github.com/Noemai-org/noema/services/core/internal/recordsig"
	"github.com/Noemai-org/noema/services/core/internal/testpg"
	"github.com/Noemai-org/noema/services/core/migrations"
	"github.com/Noemai-org/noema/services/core/orchestrator"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trustpack"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/db"
	"github.com/Noemai-org/noema/services/core/platform/ids"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

const us01User = "usr_aa"

// us01Corr is the correlation of one story intent: one admitted intent has one.
func us01Corr(intentID string) string { return "corr_" + strings.TrimPrefix(intentID, "int_") }

// us01Now is the fixture's own instant.
var us01Now = time.Date(2026, 10, 1, 8, 40, 0, 0, time.UTC)

type us01World struct {
	admin *pgxpool.Pool
	port  orchestrator.Evidence
}

// us01Address is a free loopback address: the stand-in takes a port by its number only.
func us01Address(t *testing.T) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	return l.Addr().String()
}

// us01Target starts the synthetic stand-in's own binary, loaded with its own fixture, and returns the settings that name it.
func us01Target(t *testing.T) envMap {
	t.Helper()
	module, dir := filepath.Join(rcvRepoRoot(), "synthetic", "standin"), t.TempDir()
	bin := filepath.Join(dir, "standin")
	build := exec.Command("go", "build", "-o", bin, "./cmd/standin")
	build.Dir = module
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build the stand-in: %v: %s", err, out)
	}
	write := func(name, v string) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(v+"\n"), 0o400); err != nil {
			t.Fatal(err)
		}
		return p
	}
	secret := func(name string) string { return strings.TrimPrefix(us18Hash(t.Name()+name), "sha256:") } // SYNTHETIC, made here
	bench, token, key := secret("bench"), write("runtime", secret("runtime")), write("principal", secret("principal"))
	data, control := us01Address(t), us01Address(t)
	logs := &rcvLog{}
	cmd := exec.Command(bin)
	cmd.Env = append(os.Environ(), "STANDIN_DATA_LISTEN="+data, "STANDIN_CONTROL_LISTEN="+control, "STANDIN_BENCH_TOKEN_FILE="+write("bench", bench),
		"STANDIN_RUNTIME_TOKEN_FILE="+token, "STANDIN_PRINCIPAL_KEY_FILE="+key, "STANDIN_TENANT_ID="+fullTenant, "STANDIN_CLOCK_START="+us01Now.Format(time.RFC3339))
	cmd.Stdout, cmd.Stderr = logs, logs
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cmd.Process.Kill(); _ = cmd.Wait() })
	for i := 0; !strings.Contains(logs.String(), "listening"); i++ {
		if i == 600 {
			t.Fatalf("the stand-in did not start: %s", logs.String())
		}
		time.Sleep(50 * time.Millisecond)
	}
	load, err := os.ReadFile(filepath.Join(module, "internal", "standin", "testdata", "derive-golden.json"))
	if err != nil {
		t.Fatal(err)
	}
	req, err := http.NewRequestWithContext(g2pCtx(t), http.MethodPut, "http://"+control+"/control/v1/standin", bytes.NewReader(load))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+bench)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if body, _ := io.ReadAll(res.Body); res.StatusCode != http.StatusOK {
		t.Fatalf("load the fixture: %d %s", res.StatusCode, body)
	}
	return envMap{standinsource.EnvURL: "http://" + data, standinsource.EnvTenantID: fullTenant, standinsource.EnvRuntimeTokenFile: token, standinsource.EnvPrincipalKeyFile: key}
}

func newUS01World(t *testing.T) *us01World {
	t.Helper()
	ctx := g2pCtx(t)
	set := envMap{}
	for k, v := range benchCoreSettings(t) {
		if strings.HasPrefix(k, "NOEMA_EVIDENCE_") || k == EnvReadTimeoutMS || k == EnvTrustDBTimeout {
			set[k] = v
		}
	}
	cases := g2pStartTarget(t)
	set[caseread.EnvURL], set[caseread.EnvReadTokenFile] = cases.URL, cases.TokenFile
	for k, v := range us01Target(t) {
		set[k] = v
	}
	env := Env{Getenv: set.get, ReadFile: os.ReadFile, ReadDir: os.ReadDir}

	admin, dsn := testpg.NewDatabase(t)
	if _, err := db.Migrate(ctx, admin, migrations.FS); err != nil {
		t.Fatal(err)
	}
	if _, err := admin.Exec(ctx, `INSERT INTO tenant (tenant_id, name) VALUES ($1, 'Synthetic tenant EVD-07')`, fullTenant); err != nil {
		t.Fatal(err)
	}
	clk := clock.NewManual(us01Now)
	gen := ids.New(clk, nil)
	signers := recordsig.All(t, admin, "evd07", nil)
	trust := map[string]*pgxpool.Pool{fullTenant: testpg.TenantLogin(t, admin, dsn, "trust_rw", fullTenant)}
	evidence := map[string]*pgxpool.Pool{fullTenant: testpg.TenantLogin(t, admin, dsn, "evidence_rw", fullTenant)}

	maxPayload, err := strconv.ParseInt(benchCoreSettings(t)[EnvPayloadMaxBytes], 10, 64)
	if err != nil {
		t.Fatal(err)
	}
	in := tiIn(t) // the real pack, its rule set and its mapping
	payloads, err := buildScreenedPayloads(&trustPayloads{pools: trust, maxBytes: maxPayload}, in.Screen)
	if err != nil {
		t.Fatal(err)
	}
	classifier, err := evidencereconciler.New(evidencereconciler.Config{RuleSet: in.RuleSet, Mapping: in.Mapping, Payloads: payloads, Clock: clk})
	if err != nil {
		t.Fatal(err)
	}
	c := &Components{Understanding: UnderstandingParts{SealTimeout: 5 * time.Second}}
	if c.EvidenceSettings, c.EvidenceUnbuilt, err = buildEvidenceAdapterSettings(env.Getenv); err != nil {
		t.Fatal(err)
	}
	circuits, err := circuitLimitsOf([]*trustpack.Pack{capPack(t)}) // CAP-01: the pack names the circuit of each source's read
	if err != nil {
		t.Fatal(err)
	}
	rec := perTenant(evidence, &chain.Appender{Clock: clk, IDs: gen, Signers: signers}, 5*time.Second)
	if err := composeEvidenceAdapters(env, clk, gen, rec, evidenceFromTrust{Signer: signers[trustRecordIdentity], Classifier: classifier, Logins: trust, Pack: in.Pack.PackBytes(), Circuits: circuits}, c); err != nil {
		t.Fatal(err)
	}
	if len(c.EvidenceUnbuilt) > 0 || c.Ports.Evidence == nil {
		t.Fatalf("the composition left the Evidence adapter out: %v", c.EvidenceUnbuilt)
	}
	return &us01World{admin: admin, port: c.Ports.Evidence}
}

// admit stores an admitted intent of the story's user over one resolved subject.
func (w *us01World) admit(t *testing.T, id, subject string) string {
	t.Helper()
	ci := map[string]any{"tenant_id": fullTenant, "correlation_id": us01Corr(id), "principal_ref": us01User, "session_id": "ses_" + strings.Repeat("a", 32)}
	doc := intentFor(ci, 1, func(m map[string]any) {
		m["intent_id"] = id
		m["slots"].(map[string]any)["subject_resource"].(map[string]any)["resolved_ref"] = packResourceKind + ":" + subject
	})
	if _, err := w.admin.Exec(g2pCtx(t), `INSERT INTO admitted_intent (tenant_id, intent_id, version, intent_node, intent_hash, correlation_id, json, created_at) VALUES ($1, $2, 1, $3, $4, $5, $6::jsonb, $7)`,
		fullTenant, id, us18Pack.IntentNode, us18Hash(id), us01Corr(id), string(doc), us01Now); err != nil {
		t.Fatal(err)
	}
	return id + "@1"
}

func (w *us01World) read(t *testing.T, user, ref string) (orchestrator.EvidenceRef, error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	return w.port.Read(ctx, orchestrator.Session{TenantID: fullTenant, PrincipalID: user}, ref)
}

// sealed is the status and payload of each source of a sealed snapshot.
func (w *us01World) sealed(t *testing.T, snapshotID string) (map[string]string, map[string]string) {
	t.Helper()
	rows, err := w.admin.Query(g2pCtx(t), `SELECT i.source, i.fact_status, COALESCE(p.json::text, '') FROM context_snapshot s JOIN evidence_item i ON i.tenant_id = s.tenant_id AND i.evidence_id = ANY (s.evidence_ids)
		LEFT JOIN evidence_payload p ON p.tenant_id = i.tenant_id AND p.payload_ref = i.payload_ref WHERE s.snapshot_id = $1`, snapshotID)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	status, payload := map[string]string{}, map[string]string{}
	for rows.Next() {
		var src, st, p string
		if err := rows.Scan(&src, &st, &p); err != nil {
			t.Fatal(err)
		}
		status[src], payload[src] = st, p
	}
	if rows.Err() != nil {
		t.Fatal(rows.Err())
	}
	return status, payload
}

// us01Sealed is the status of each source the settings name, in the order primary, switch, destination, finality, case; "" where the snapshot has no such item.
func us01Sealed(t *testing.T, w *us01World, snapshotID string) [5]string {
	t.Helper()
	set, out := benchCoreSettings(t), [5]string{}
	status, _ := w.sealed(t, snapshotID)
	for i, name := range []string{EnvEvidenceSourcePrimary, EnvEvidenceSourceSwitch, EnvEvidenceSourceDestination, EnvEvidenceSourceFinality, EnvEvidenceSourceCase} {
		out[i] = status[set[name]]
	}
	return out
}

// US-01: the user's one transaction is read, every item is KNOWN, and the snapshot is sealed over all of them.
func TestEVD07US01TheComposedEvidenceIsKnownAndSealed(t *testing.T) {
	w := newUS01World(t)
	if router, ok := w.port.(tenantEvidence); !ok || !isGenericRead(router[fullTenant].(*readseal.Adapter).Transactions) {
		t.Fatalf("the composed read of %T is not the generic one", w.port)
	}
	got, err := w.read(t, us01User, w.admit(t, "int_evd07us01", "TX1"))
	if err != nil || got.SnapshotID == "" || got.Unavailable {
		t.Fatalf("read %+v, %v; want a sealed snapshot", got, err)
	}
	if st := us01Sealed(t, w, got.SnapshotID); st != [5]string{"KNOWN", "KNOWN", "KNOWN", "KNOWN", "KNOWN"} {
		t.Errorf("statuses %v, want every source KNOWN", st)
	}
	set := benchCoreSettings(t)
	_, payload := w.sealed(t, got.SnapshotID)
	if d := payload[set[EnvEvidenceSourceDestination]]; d == "" || d != payload[set[EnvEvidenceSourceFinality]] {
		t.Errorf("the one destination answer fills two sources (A1250): %q and %q", d, payload[set[EnvEvidenceSourceFinality]])
	}
}

// INV-19: an answer the target calls not final is never KNOWN, and a source that cannot answer supports nothing.
func TestEVD07US01WhatIsNotFinalIsNotKnownInTheSealedSnapshot(t *testing.T) {
	w := newUS01World(t)
	got, err := w.read(t, us01User, w.admit(t, "int_evd07open", "TX2"))
	if err != nil {
		t.Fatal(err)
	}
	if st := us01Sealed(t, w, got.SnapshotID); st[2] != "UNKNOWN" || st[3] != "UNKNOWN" {
		t.Errorf("statuses %v, want the pending destination and finality UNKNOWN", st)
	}
	if got, err := w.read(t, us01User, w.admit(t, "int_evd07away", "TX3")); err == nil {
		if st := us01Sealed(t, w, got.SnapshotID); st[0] == "KNOWN" || !got.Unavailable {
			t.Errorf("read %+v, statuses %v; a source that could not answer is not KNOWN", got, st)
		}
	}
}

// INV-11, INV-12: another principal's intent, another tenant's session and a transaction of someone else give no KNOWN evidence.
func TestEVD07US01NobodyElsesTransactionIsRead(t *testing.T) {
	w := newUS01World(t)
	ref := w.admit(t, "int_evd07mine", "TX1")
	if got, err := w.read(t, "usr_bb", ref); err == nil || got.SnapshotID != "" {
		t.Errorf("another principal: %+v, %v", got, err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if got, err := w.port.Read(ctx, orchestrator.Session{TenantID: "ten_beta", PrincipalID: us01User}, ref); err == nil || got.SnapshotID != "" {
		t.Errorf("another tenant: %+v, %v", got, err)
	}
	if got, err := w.read(t, us01User, w.admit(t, "int_evd07theirs", "TX9")); err == nil {
		for i, st := range us01Sealed(t, w, got.SnapshotID) {
			if st == "KNOWN" && i < 4 { // the case list is the caller's own, and empty
				t.Errorf("source %d of another principal's transaction is KNOWN", i)
			}
		}
	}
}
