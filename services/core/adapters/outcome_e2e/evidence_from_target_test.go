package outcomee2e_test

// EVD-01, G1 story: evidence built from reads of the real ledger, with real faults on the wire between the connector and the target (AGENT-12: no mocked failure mode). REQ-CTX-001, REQ-CTX-002,
// REQ-AUD-001, INV-19, INV-23, EC-S11; noema#390. All data is SYNTHETIC.

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/evidence/layer"
	"github.com/Noemai-org/noema/services/core/internal/recordsig"
	"github.com/Noemai-org/noema/services/core/internal/testpg"
	"github.com/Noemai-org/noema/services/core/migrations"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/connectorsdk/conformance/wire"
	"github.com/Noemai-org/noema/services/core/platform/db"
	"github.com/Noemai-org/noema/services/core/platform/ids"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

// recordEntity is the evidence entity these tests read about the debit: the binding serves it from the ledger's own state of the record.
const recordEntity = "correction"

// newEvidence is the real evidence builder over a migrated database with one tenant, on a clock the test moves.
func newEvidence(t *testing.T) (*pgxpool.Pool, *clock.Manual, *layer.Builder) {
	t.Helper()
	admin, dsn := testpg.NewDatabase(t)
	if _, err := db.Migrate(bg(t), admin, migrations.FS); err != nil {
		t.Fatal(err)
	}
	if _, err := admin.Exec(bg(t), `INSERT INTO tenant (tenant_id, name) VALUES ($1, 'Synthetic bank A')`, tenant); err != nil {
		t.Fatal(err)
	}
	clk := clock.NewManual(time.Date(2026, 11, 5, 9, 0, 0, 0, time.UTC)) // SYNTHETIC
	gen := ids.New(clk, nil)
	return admin, clk, &layer.Builder{Pool: testpg.TenantLogin(t, admin, dsn, "evidence_rw", tenant), Clock: clk, IDs: gen, RollbackTimeout: 5 * time.Second,
		Rec: &chain.Appender{Clock: clk, IDs: gen, Signers: recordsig.For(t, admin, "evidence-e2e", nil, "core-evidence")}}
}

// observation is one read of a ledger record as the evidence layer takes it.
func observation(record string, at time.Time) layer.Observation {
	return layer.Observation{TenantID: tenant, CorrelationID: "corr_synthetic01", Source: ledgerSource, SourceRecordID: record, ReadBy: "TRUST", EffectiveAt: at,
		AuthorityClass: "AUTHORITATIVE_FOR:transaction_status", ResourceScope: "res_synthetic", PrincipalScope: "prn_synthetic", Sensitivity: "S2_internal", Synthetic: true,
		Src: layer.Source{Authority: layer.AuthAuthoritative, SourceLimit: 300 * time.Second}}
}

// No read that failed is a fact, each failure is recorded as what it was, and the Record says whether the target sent bytes: a body that arrived is never stored as the hash of nothing.
func TestEvidenceFromARealFaultedReadIsNeverKnown(t *testing.T) {
	tg := startLedger(t)
	conn := newConnector(t, tg.URL, tg.ReadFile, tg.WriteFile)
	admin, clk, builder := newEvidence(t)
	read := func(effect wire.Effect, params map[string]string) *wire.Rule {
		return &wire.Rule{Effect: effect, Method: http.MethodGet, Count: 1, Params: params}
	}
	steps := []struct {
		name      string
		record    string
		fault     *wire.Rule
		timeout   time.Duration
		wantClass layer.ReadClass
		wantState string
		wantBody  bool // whether the real fault leaves response bytes for the connector to hash
	}{
		{"503", txRecord, read(wire.HTTP5xx, map[string]string{"status": "503"}), 5 * time.Second, layer.ReadServerError, "UNAVAILABLE", true},
		{"429 with Retry-After", txRecord, read(wire.HTTP429, map[string]string{"retry_after_seconds": "2"}), 5 * time.Second, layer.ReadRateLimited, "UNAVAILABLE", true},
		{"no answer within the read's deadline", txRecord, read(wire.TimeoutBeforeCommit, map[string]string{"delay_ms": "4000"}), time.Second, layer.ReadTimeout, "UNAVAILABLE", false},
		{"a dropped connection", txRecord, read(wire.RefuseBeforeCommit, nil), 5 * time.Second, layer.ReadServerError, "UNAVAILABLE", false},
		{"a refused credential", txRecord, read(wire.AuthRejected, nil), 5 * time.Second, layer.ReadOutOfScope, "", true},
		{"an answer that is not the contract's", txRecord, read(wire.OKWithErrorBody, nil), 5 * time.Second, layer.ReadMalformed, "", true},
		{"a real 404 for a record the target does not hold", "MISSING1", nil, 5 * time.Second, layer.ReadNotFound, "UNKNOWN", true}, // absence is never a negative fact
	}
	for _, s := range steps {
		if s.fault != nil {
			tg.fault(t, *s.fault)
		}
		rctx, stop := context.WithTimeout(context.Background(), s.timeout)
		_, readErr := conn.ReadEntity(rctx, tenant, recordEntity, "fin.transaction:"+s.record)
		stop()
		if class := layer.ClassifyError(readErr); class != s.wantClass {
			t.Errorf("%s: class = %s (err %v), want %s", s.name, class, readErr, s.wantClass)
			continue
		}
		o := observation(s.record, clk.Now())
		o.RawHash, o.NoBytes = layer.BodyOf(readErr) // the connector's own record of the bytes it received (noema#262)
		o.Read = layer.Read{Class: s.wantClass, ReadAt: clk.Now()}
		item, err := builder.Record(bg(t), o)
		if err != nil {
			t.Fatalf("%s: %v", s.name, err)
		}
		if s.wantState != "" && string(item.Status) != s.wantState {
			t.Errorf("%s: status = %s, want %s", s.name, item.Status, s.wantState)
		}
		var received bool
		var stored string
		if err := admin.QueryRow(bg(t), `SELECT (e.payload->>'body_received')::boolean, p.raw_hash FROM record_event e JOIN evidence_item i ON i.evidence_id = e.payload->>'evidence_id'
			JOIN evidence_payload p ON p.tenant_id = i.tenant_id AND p.payload_ref = i.payload_ref WHERE e.payload->>'evidence_id' = $1`, item.EvidenceID).Scan(&received, &stored); err != nil {
			t.Fatalf("%s: %v", s.name, err)
		}
		if received != s.wantBody || o.NoBytes == s.wantBody {
			t.Errorf("%s: the Record says body_received = %v and the connector noBytes = %v, want a body: %v", s.name, received, o.NoBytes, s.wantBody)
		}
		if received && stored != o.RawHash {
			t.Errorf("%s: stored raw hash %s, want the connector's %s", s.name, stored, o.RawHash)
		}
	}
	for q, want := range map[string]int{
		`SELECT count(*) FROM record_event WHERE event_type = 'EVIDENCE_READ'`:                                    len(steps),
		`SELECT count(*) FROM record_event WHERE event_type = 'EVIDENCE_READ' AND payload->>'synthetic' = 'true'`: len(steps), // AGENT-25
		`SELECT count(*) FROM evidence_item WHERE fact_status = 'KNOWN'`:                                          0,
	} {
		if got := countOf(t, admin, q); got != want {
			t.Errorf("%s = %d, want %d", q, got, want)
		}
	}
	if _, err := chain.Verify(bg(t), admin, tenant); err != nil {
		t.Fatalf("the Record chain does not verify: %v", err)
	}
}

// captureProxy keeps the exact bytes of every response body it relays, in order, and changes nothing on the way: compression is off, so the bytes are the ones the target wrote.
type captureProxy struct {
	mu     sync.Mutex
	bodies [][]byte
}

func newCaptureProxy(t testing.TB, upstream string) (string, *captureProxy) {
	t.Helper()
	u, err := url.Parse(upstream)
	if err != nil {
		t.Fatal(err)
	}
	c := &captureProxy{}
	rp := httputil.NewSingleHostReverseProxy(u)
	rp.Transport = &http.Transport{DisableCompression: true}
	rp.ModifyResponse = func(resp *http.Response) error {
		b, err := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		if err != nil {
			return err
		}
		c.mu.Lock()
		c.bodies = append(c.bodies, b)
		c.mu.Unlock()
		resp.Body = io.NopCloser(bytes.NewReader(b))
		return nil
	}
	srv := httptest.NewServer(rp)
	t.Cleanup(srv.Close)
	return srv.URL, c
}

// onlyHash is the SHA-256 of the one response captured; any other count fails the test, so a read that made two calls is not hashed as if it made one.
func (c *captureProxy) onlyHash(t testing.TB) string {
	t.Helper()
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.bodies) != 1 {
		t.Fatalf("the proxy captured %d responses, want exactly 1", len(c.bodies))
	}
	sum := sha256.Sum256(c.bodies[0])
	return "sha256:" + hex.EncodeToString(sum[:])
}

// A healthy read is KNOWN with its payload hash on the Record, and the same read judged after its freshness window is STALE, never KNOWN (INV-23). The raw hash is the hash of the exact bytes the
// target sent (noema#390: compared with a capturing proxy's copy, not with itself) and is found again in the stored evidence payload (INV-19).
func TestEvidenceFromAHealthyRealReadIsKnownThenStale(t *testing.T) {
	tg := startLedger(t)
	proxy, sent := newCaptureProxy(t, tg.URL)
	conn := newConnector(t, proxy, tg.ReadFile, tg.WriteFile)
	admin, clk, builder := newEvidence(t)
	got, err := conn.ReadEntity(within(t, 10*time.Second), tenant, recordEntity, txRef)
	if layer.ClassifyError(err) != layer.ReadOK || len(got.Rows) != 1 || !got.Synthetic {
		t.Fatalf("a healthy read: %+v, %v", got, err)
	}
	if want := sent.onlyHash(t); got.RawHash != want {
		t.Fatalf("the read's RawHash %q is not the SHA-256 of the response bytes on the wire %q", got.RawHash, want)
	}
	readAt := clk.Now()
	obs := func(id string) layer.Observation {
		o := observation(id, readAt)
		o.Read = layer.Read{Class: layer.ReadOK, Determinate: true, ReadAt: readAt}
		o.RawHash, o.Payload = got.RawHash, got.Rows[0]
		return o
	}
	known, err := builder.Record(bg(t), obs("known"))
	if err != nil || known.Status != "KNOWN" {
		t.Fatalf("a healthy authoritative read: %+v %v, want KNOWN", known, err)
	}
	clk.Advance(301 * time.Second) // one second past the window, on the injected clock
	stale, err := builder.Record(bg(t), obs("stale"))
	if err != nil || stale.Status != "STALE" {
		t.Fatalf("the same read after its window: %+v %v, want STALE", stale, err)
	}
	// Both reads have the same content, so the same hash; each has its own event, which carries the status and the hash and not the payload.
	for _, item := range []layer.Item{known, stale} {
		var n int
		if err := admin.QueryRow(bg(t), `SELECT count(*) FROM record_event WHERE event_type = 'EVIDENCE_READ' AND payload->>'evidence_id' = $1
			AND payload->>'fact_status' = $2 AND payload->>'payload_hash' = $3 AND payload->>'synthetic' = 'true' AND payload::text NOT LIKE '%' || $4 || '%'`,
			item.EvidenceID, string(item.Status), item.PayloadHash, txRef).Scan(&n); err != nil || n != 1 {
			t.Fatalf("EVIDENCE_READ for %s (%s): %d matching events (%v), want 1 carrying the hash and not the record", item.EvidenceID, item.Status, n, err)
		}
	}
	var stored int
	if err := admin.QueryRow(bg(t), `SELECT count(*) FROM evidence_payload WHERE tenant_id = $1 AND raw_hash = $2`, tenant, got.RawHash).Scan(&stored); err != nil || stored < 1 {
		t.Fatalf("evidence_payload rows holding the connector's RawHash: %d (%v), want at least 1", stored, err)
	}
	if _, err := chain.Verify(bg(t), admin, tenant); err != nil {
		t.Fatalf("the Record chain does not verify: %v", err)
	}
}
