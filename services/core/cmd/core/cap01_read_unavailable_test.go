package main

// CAP-01's done_when on the read side, end to end (REQ-CAP-003; EC-E08; INV-19, AGENT-07): the composed Evidence adapter, over the served pack, its own circuit limits, the pack's own rule
// set and real PostgreSQL. The source drops every connection: each of the policy's minimum of reads is UNAVAILABLE evidence, the circuit opens and is on the Record, and the next read is
// never sent. It is UNAVAILABLE evidence that says CIRCUIT_OPEN, and the sealed classification claims no outcome. SYNTHETIC data (AGENT-25).

import (
	"context"
	"net"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/evidence/injection"
	"github.com/Noemai-org/noema/services/core/evidence/readseal"
	"github.com/Noemai-org/noema/services/core/evidence/standinsource"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/internal/recordsig"
	"github.com/Noemai-org/noema/services/core/internal/testpg"
	"github.com/Noemai-org/noema/services/core/migrations"
	"github.com/Noemai-org/noema/services/core/orchestrator"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/db"
	"github.com/Noemai-org/noema/services/core/platform/ids"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

const (
	cruIntent    = "int_cap01read"
	cruCorr      = "corr_cap01read"
	cruPrincipal = "usr_100"
)

// droppingSource accepts a connection, counts it and closes it: a source that is up on the network and answers nothing.
func droppingSource(t *testing.T) (*standinsource.Source, *atomic.Int64) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	var dials atomic.Int64
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			dials.Add(1)
			_ = c.Close()
		}
	}()
	dir := t.TempDir()
	tok, key := filepath.Join(dir, "token"), filepath.Join(dir, "key")
	for f, body := range map[string]string{tok: "synthetic-runtime-token\n", key: "synthetic-principal-key\n"} {
		if err := os.WriteFile(f, []byte(body), 0o400); err != nil {
			t.Fatal(err)
		}
	}
	set := map[string]string{standinsource.EnvURL: "http://" + ln.Addr().String(), standinsource.EnvTenantID: capTenant, standinsource.EnvRuntimeTokenFile: tok, standinsource.EnvPrincipalKeyFile: key}
	src, gaps, err := standinsource.Build(func(n string) string { return set[n] }, func() time.Time { return time.Date(2026, 12, 19, 9, 0, 0, 0, time.UTC) })
	if err != nil || src == nil || len(gaps) != 0 {
		t.Fatalf("source %v, gaps %v, err %v", src, gaps, err)
	}
	return src, &dials
}

// cruWorld is the composed Evidence adapter of one tenant over a real database and the dropping source.
type cruWorld struct {
	admin *pgxpool.Pool
	ev    orchestrator.Evidence
	dials *atomic.Int64
	reads int // the policy's minimum of calls
}

func newCruWorld(t *testing.T) cruWorld {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Minute)
	t.Cleanup(cancel)
	admin, dsn := testpg.NewDatabase(t)
	if _, err := db.Migrate(ctx, admin, migrations.FS); err != nil {
		t.Fatal(err)
	}
	if _, err := admin.Exec(ctx, `INSERT INTO tenant (tenant_id, name) VALUES ($1, 'Synthetic tenant CAP-01 reads')`, capTenant); err != nil {
		t.Fatal(err)
	}
	trust, evidence := testpg.TenantLogin(t, admin, dsn, "trust_rw", capTenant), testpg.TenantLogin(t, admin, dsn, "evidence_rw", capTenant)
	signers := recordsig.All(t, admin, "cap01read", nil)
	clk := clock.NewManual(time.Date(2026, 12, 19, 9, 0, 0, 0, time.UTC))
	gen := ids.New(clk, nil)

	kind := packResourceKind
	doc := `{"intent_id":"` + cruIntent + `","tenant_id":"` + capTenant + `","correlation_id":"` + cruCorr + `","version":1,"status":"VALIDATED","intent_node":"` + firstPackID("node") + `","principal":{"principal_id":"` + cruPrincipal +
		`"},"slots":{"subject_resource":{"status":"RESOLVED","resolved_ref":"` + kind + `:TXREAD01"}}}`
	if _, err := admin.Exec(ctx, `INSERT INTO admitted_intent (tenant_id, intent_id, version, intent_node, intent_hash, correlation_id, json) VALUES ($1, $2, 1, $3, 'sha256:' || repeat('a', 64), $4, $5::jsonb)`,
		capTenant, cruIntent, firstPackID("node"), cruCorr, doc); err != nil {
		t.Fatal(err)
	}

	p := tiIn(t)
	pools := map[string]*pgxpool.Pool{capTenant: trust}
	p.Tenants, p.Pools, p.Clock, p.Timeout = []string{capTenant}, pools, clk, 10*time.Second
	p.Payloads = &trustPayloads{pools: pools, maxBytes: testPayloadMax}
	src, dials := droppingSource(t)
	in := eaIn(t)
	in.Settings = &evidenceAdapterSettings{TransactionSlot: "subject_resource", ResourceKind: kind, PrimarySource: firstPackID("src.core_ledger"), SwitchSource: firstPackID("src.switch"),
		DestinationSource: firstPackID("src.destination"), FinalitySource: firstPackID("src.core_ledger"), CaseSource: firstPackID("src.case_system"), ComplaintSource: firstPackID("src.case_system"),
		CaseKind: firstPackID("case"), ComplaintKind: firstPackID("complaint_ref"), MaxListBytes: 65536}
	in.Source, in.Pack, in.Clock, in.IDs, in.Trust, in.Signer, in.Classifier, in.Circuits = src, packReading(t, p.Verified.Pack, map[string]string{firstPackID("src.core_ledger"): firstPackID("cap.lookup_transaction"), firstPackID("src.switch"): firstPackID("cap.query_switch_status"),
		firstPackID("src.destination"): firstPackID("cap.lookup_beneficiary")}), clk, gen, pools, signers[trustRecordIdentity], us18ItemFacts(t, p).(readseal.Reconciler), capLimits(t)
	in.Evidence = tenantInjectionRecorder{capTenant: &injection.RecordRecorder{Pool: evidence, Appender: &chain.Appender{Clock: clk, IDs: gen,
		Signers: map[string]chain.Signer{evidenceIdentity: signers[evidenceIdentity]}}, Timeout: 30 * time.Second}}
	in.DBTimeout, in.ReadTimeout, in.SealTimeout, in.RecordTimeout = 10*time.Second, 10*time.Second, 30*time.Second, 30*time.Second
	router, gaps := buildEvidenceAdapters(in)
	if router == nil || len(gaps) != 0 {
		t.Fatalf("router %v, gaps %v; want the composed adapter", router, gaps)
	}
	return cruWorld{admin: admin, ev: router, dials: dials, reads: capLimits(t).policy.MinSamples}
}

func TestCAP01AnOpenReadCircuitGivesUnavailableEvidenceAndNoGuessedState(t *testing.T) {
	w := newCruWorld(t)
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Minute)
	defer cancel()
	sess := orchestrator.Session{TenantID: capTenant, PrincipalID: cruPrincipal}
	read := func() string {
		ref, err := w.ev.Read(ctx, sess, cruIntent+"@1")
		if err != nil {
			t.Fatalf("read: %v", err)
		}
		if !ref.Unavailable {
			t.Errorf("snapshot %s is not marked unavailable", ref.SnapshotID)
		}
		var class string
		if err := w.admin.QueryRow(ctx, `SELECT reconciliation_classification FROM context_snapshot WHERE tenant_id = $1 AND snapshot_id = $2`, capTenant, ref.SnapshotID).Scan(&class); err != nil {
			t.Fatal(err)
		}
		if class != "INSUFFICIENT_EVIDENCE" {
			t.Errorf("sealed classification %s; want INSUFFICIENT_EVIDENCE: no source answered, so no state is claimed", class)
		}
		return ref.SnapshotID
	}
	for i := 0; i < w.reads; i++ {
		read()
	}
	if w.dials.Load() == 0 {
		t.Fatal("the source was never asked while the circuits were closed")
	}
	// The three circuits opened on the policy's own minimum, each once, as core-evidence.
	minor, _ := contracts.EventMinor(circuitEventType)
	var opened int
	if err := w.admin.QueryRow(ctx, `SELECT count(*) FROM record_event WHERE tenant_id = $1 AND event_type = $2 AND written_by = $3 AND schema_version = $4 AND payload->>'to_state' = 'OPEN'`,
		capTenant, circuitEventType, evidenceIdentity, minor).Scan(&opened); err != nil || opened != 3 {
		t.Fatalf("%d circuits opened, %v; want the three roles' own", opened, err)
	}

	before := w.dials.Load()
	snap := read()
	if got := w.dials.Load(); got != before {
		t.Errorf("the source was dialled %d times behind open circuits; want none", got-before)
	}
	rows, err := w.admin.Query(ctx, `SELECT i.source, i.fact_status, p.json->>'read_class' FROM context_snapshot s JOIN evidence_item i ON i.tenant_id = s.tenant_id AND i.evidence_id = ANY(s.evidence_ids)
		JOIN evidence_payload p ON p.tenant_id = i.tenant_id AND p.payload_ref = i.payload_ref WHERE s.tenant_id = $1 AND s.snapshot_id = $2`, capTenant, snap)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	refused := map[string]bool{firstPackID("src.core_ledger"): false, firstPackID("src.switch"): false, firstPackID("src.destination"): false}
	for rows.Next() {
		var source, status string
		var class *string
		if err := rows.Scan(&source, &status, &class); err != nil {
			t.Fatal(err)
		}
		if status == "KNOWN" {
			t.Errorf("%s is KNOWN behind an open circuit", source)
		}
		if _, ok := refused[source]; ok && status == "UNAVAILABLE" && class != nil && *class == "CIRCUIT_OPEN" {
			refused[source] = true
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	for source, ok := range refused {
		if !ok {
			t.Errorf("%s has no UNAVAILABLE item that says CIRCUIT_OPEN", source)
		}
	}
	if _, err := chain.Verify(ctx, w.admin, capTenant); err != nil {
		t.Errorf("the tenant's chain does not verify: %v", err)
	}
}
