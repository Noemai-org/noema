package main

// EXE-18, the composed delivery with Trust's own evaluation in place of the stand-in of wire_handoff_world_test.go (REQ-TRU-009, REQ-TRU-010, REQ-RES-002, REQ-EXE-010; INV-03, INV-17, INV-19, INV-20,
// INV-25; A1853, A1855, A1865). Trust is built by the production wiring over the same pack, database and logins. Two of its reads of the enterprise are stand-ins: who owns the target and the candidate
// list. All data is SYNTHETIC (AGENT-25).

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/evidence/snapshot"
	"github.com/Noemai-org/noema/services/core/internal/testpg"
	trustport "github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trust"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trustpack"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/crypto"
	"github.com/Noemai-org/noema/services/core/record/reconstruct"
	"github.com/Noemai-org/noema/services/core/trust/decide"
	"github.com/Noemai-org/noema/services/core/trust/grants"
	"github.com/Noemai-org/noema/services/core/trust/intake"
	"github.com/Noemai-org/noema/services/core/trust/policy"
)

const whrGrantKey = "grant.hmac.1"

// whrReads is the Record's read login of each tenant.
type whrReads map[string]*pgxpool.Pool

func (r whrReads) For(tenantID string) (reconstruct.TxBeginner, error) {
	p, ok := r[tenantID]
	if !ok {
		return nil, os.ErrNotExist
	}
	return p, nil
}

// realTrust gives the world Trust's own service, over an enterprise in which the principal given owns the target, and starts it again.
func (w *whdWorld) realTrust(t *testing.T, targetOwner string) {
	t.Helper()
	dir := t.TempDir()
	seed := sha256.Sum256([]byte("SYNTHETIC recordsig escalation_end core-trust")) // the key the world registered for core-trust
	if err := os.WriteFile(filepath.Join(dir, "core-trust.ed25519.1.key"), []byte(hex.EncodeToString(seed[:])+"\n"), 0o400); err != nil {
		t.Fatal(err)
	}
	secret := []byte("synthetic-exe18-trust-key-not-a-secret")
	keys, err := grants.NewKeys([]grants.Key{{ID: whrGrantKey, Secret: secret}})
	if err != nil {
		t.Fatal(err)
	}
	w.keys = crypto.NewKeyRing(map[string][]byte{whrGrantKey: secret})
	set := envMap{EnvTrustKeyDir: dir, EnvTrustKeyMaxActive: "2", EnvPayloadMaxBytes: "1048576", EnvTrustReconcileTimeout: "5000", EnvPlanTextMaxBytes: "256", EnvTrustGrantLifetimeMS: "600000",
		EnvTrustRecordLifetimeMS: "600000", EnvTrustTxTimeoutMS: "5000", EnvTrustEscalationGraph: syntheticEscalationGraph}
	base := w.env.Getenv
	w.env.Getenv = func(n string) string {
		if v, ok := set[n]; ok {
			return v
		}
		return base(n)
	}
	v := tiVerified(t)
	v.Pack = w.pack.PackBytes()
	rs, m := tiParts(t, v)
	w.whrPublish(t)
	reads := whrReads{endTenant: testpg.TenantLogin(t, w.admin, w.dsn, "record_read", endTenant)}
	logins := map[string]*pgxpool.Pool{endTenant: w.trust.pool}
	owner := &tiCandidates{rows: []tiOwned{{endTenant, targetOwner, whdTarget}}}
	wired, err := wireTrustInputs(trustWiringIn{Verified: v, Env: w.env, Clock: clock.System{}, Pack: w.pack, Tenants: []string{endTenant}, Pools: logins, Keys: keys, OwnershipReader: owner,
		Understanding: UnderstandingParts{RuleSet: rs, Mapping: m, PackRef: w.pack.Ref()}, Screen: tiScreen(), ListEntities: tiLists(), RecordReads: reads})
	if err != nil {
		t.Fatal(err)
	}
	adapters, err := trustAdaptersSource(func(Env) (*trustpack.Pack, error) { return w.pack, nil })(w.env, reads, clock.System{})
	if adapters.Capabilities == nil {
		t.Fatal(err) // the error always names the adapters the wiring fills
	}
	adapters = wired.fill(adapters)
	adapters.Candidates = &candStub{err: intake.ErrCandidatesNotNeeded} // the enterprise ranks nothing for this matter
	if err := checkTrustAdapters(adapters); err != nil {
		t.Fatalf("%v; the wiring says %v", err, wired.Reasons)
	}
	parts, err := buildTrustOver(reads, adapters, 5*time.Second, keys, logins)
	if err != nil {
		t.Fatal(err)
	}
	if err := plugHandoffSteps(w.deps, w.env, Components{TrustLogins: logins}, parts); err != nil {
		t.Fatal(err)
	}
	w.service = parts.Service
	w.boot(t)
}

// whrPublish puts the pack's own policy document in force for the tenant, as the publish command does.
func (w *whdWorld) whrPublish(t *testing.T) {
	t.Helper()
	var doc struct{ Policy json.RawMessage }
	var pol struct {
		ID      string `json:"policy_id"`
		Version string `json:"version"`
	}
	if json.Unmarshal(w.pack.PackBytes(), &doc) != nil || json.Unmarshal(doc.Policy, &pol) != nil {
		t.Fatal("the pack's policy does not decode")
	}
	hash, err := policy.DocumentHash(doc.Policy)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.trust.pool.Exec(endCtx(t), `INSERT INTO policy_publication (tenant_id, policy_id, version, version_key, published_by, published_at, document_hash)
		VALUES ($1, $2, $3, policy_version_key($3), 'adm_synthetic', now() - interval '1 hour', $4)`, endTenant, pol.ID, pol.Version, hash); err != nil {
		t.Fatal(err)
	}
}

// whrRead is one read of a source about the matter's target.
type whrRead struct {
	Source    string         `json:"source"`
	Status    string         `json:"status"`
	Authority string         `json:"authority"`
	Payload   map[string]any `json:"payload"`
}

// whrMatter is a matter Noema cannot act on: what its sources said and what the pack's rules make of it.
type whrMatter struct {
	Name           string    `json:"name"`
	Classification string    `json:"classification"`
	Reads          []whrRead `json:"reads"`
}

// whrMatters reads the SYNTHETIC matters. They are the pack's words, so they are data and not code (INV-14).
func whrMatters(t *testing.T) map[string]whrMatter {
	t.Helper()
	raw, err := os.ReadFile("testdata/handoff_matters.synthetic.json")
	if err != nil {
		t.Fatal(err)
	}
	var list []whrMatter
	if err := json.Unmarshal(raw, &list); err != nil {
		t.Fatal(err)
	}
	out := map[string]whrMatter{}
	for _, m := range list {
		out[m.Name] = m
	}
	return out
}

// whrSeal seals the matter's evidence, as the named matter has it. The facts are twenty minutes old and were read just now, so they are fresh and every convergence window is over.
func (w *whdWorld) whrSeal(t *testing.T, name string) {
	t.Helper()
	m, known := whrMatters(t)[name]
	if !known || len(m.Reads) == 0 {
		t.Fatalf("no matter %q", name)
	}
	ctx, layer := endCtx(t), testpg.TenantLogin(t, w.admin, w.dsn, "evidence_rw", endTenant)
	var pairs []snapshot.Pair
	var ids []string
	for i, r := range m.Reads {
		canon, err := crypto.CanonicalJSON(r.Payload)
		if err != nil {
			t.Fatal(err)
		}
		sum := sha256.Sum256(canon)
		hash, ev, now := "sha256:"+hex.EncodeToString(sum[:]), fmt.Sprintf("ev_whr%d", i+1), clock.System{}.Now().UTC()
		if _, err := layer.Exec(ctx, `INSERT INTO evidence_payload (payload_ref, tenant_id, json, raw_hash, sensitivity, created_at) VALUES ($1, $2, $3::jsonb, $4, 'S2_internal', $5)`, "pay_"+ev, endTenant,
			string(canon), hash, now); err != nil {
			t.Fatal(err)
		}
		if _, err := layer.Exec(ctx, `INSERT INTO evidence_item (evidence_id, tenant_id, correlation_id, source, source_record_id, read_by, read_at, effective_at, freshness_sla_seconds, authority_class,
			resource_scope, principal_scope, sensitivity, fact_status, payload_hash, payload_ref, created_at)
			VALUES ($1, $2, $3, $4, 'txnsynth1', 'TRUST', $5, $6, 600, $11, $7, 'prn_synthetic', 'S2_internal', $8, $9, $10, $5)`,
			ev, endTenant, endCorrelation, firstPackID("src."+r.Source), now, now.Add(-20*time.Minute), whdTarget, r.Status, hash, "pay_"+ev, r.Authority); err != nil {
			t.Fatal(err)
		}
		pairs, ids = append(pairs, snapshot.Pair{EvidenceID: ev, PayloadHash: hash}), append(ids, ev)
	}
	set, err := snapshot.SetHash(pairs)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.trust.pool.Exec(ctx, `INSERT INTO context_snapshot (snapshot_id, tenant_id, correlation_id, evidence_ids, reconciliation_id, reconciliation_classification, evidence_set_hash, sealed_at)
		VALUES ('evs_whr1', $1, $2, $3, 'rec_synthetic', $4, $5, $6)`, endTenant, endCorrelation, ids, m.Classification, set, clock.System{}.Now().UTC()); err != nil {
		t.Fatal(err)
	}
}

// whrReconciled is the classification Trust recorded with the delivery's decision.
func (w *whdWorld) whrReconciled(t *testing.T) (c string) {
	t.Helper()
	if err := w.admin.QueryRow(endCtx(t), `SELECT coalesce(string_agg(payload->>'classification', ','), '') FROM record_event WHERE tenant_id = $1 AND event_type = 'STATE_RECONCILED'`, endTenant).Scan(&c); err != nil {
		t.Fatal(err)
	}
	return c
}

func TestTrustItselfGrantsTheHandoffOfAMatterItCannotActOn(t *testing.T) {
	matters := whrMatters(t)
	if len(matters) != 3 {
		t.Fatalf("%d matters, want 3", len(matters))
	}
	for name, m := range matters {
		t.Run(name, func(t *testing.T) {
			whdEach(t, func(t *testing.T, w *whdWorld, d whdDestination) {
				w.qualify(t, whdConnector, true, time.Hour)
				w.whrSeal(t, name)
				w.realTrust(t, "usr_01")
				ref := w.handOff(t, whdInv, "whr0001")
				w.rounds(t, 5)
				if got := whdArrived(t, d, 1); !strings.Contains(got[0], ref) {
					t.Errorf("the destination holds %v, want %s", got, ref)
				}
				w.mustBe(t, whdInv, "ESCALATED", 1)
				if a, n := w.alert(t, ref), w.events(t, "GRANT_ISSUED"); a != "" || n != 1 {
					t.Errorf("alert %q and %d grants; want no alert and the delivery's one grant", a, n)
				}
				if c := w.whrReconciled(t); c != m.Classification {
					t.Errorf("Trust reconciled %q, want %s", c, m.Classification)
				}
			})
		})
	}
}

// The freeze of a contradiction lets the declared delivery pass and nothing else, whoever asks and whatever decision they name (INV-20, A1865).
func TestUnderAFreezeTrustItselfGrantsTheDeliveryAlone(t *testing.T) {
	whdEach(t, func(t *testing.T, w *whdWorld, d whdDestination) {
		w.qualify(t, whdConnector, true, time.Hour)
		w.whrSeal(t, "the sources contradict")
		w.realTrust(t, "usr_01")
		w.handOff(t, whdInv, "whr0002")
		for _, c := range w.packCapabilities(t) {
			if c == chsDelivery() {
				continue
			}
			res, err := w.asked.decider(oneStep(c)).DecideStep(endCtx(t), trustport.StepRequest{RouteRequest: trustport.RouteRequest{TenantID: endTenant, CorrelationID: endCorrelation, CapabilityID: c},
				DispositionDecisionID: "dec_whr0002"})
			if err == nil && (res.Outcome == string(decide.Allow) || len(res.GrantIDs) > 0) {
				t.Errorf("%s was granted under the freeze: %+v", c, res)
			}
		}
		if n := w.events(t, "GRANT_ISSUED"); n != 0 {
			t.Errorf("%d grants before the delivery was asked, want none", n)
		}
		w.rounds(t, 5)
		whdArrived(t, d, 1)
		w.mustBe(t, whdInv, "ESCALATED", 1)
	})
}

// What Trust refuses is not delivered: the matter stays ESCALATING, and someone is told.
func TestWhatTrustItselfRefusesIsNotDelivered(t *testing.T) {
	for name, tc := range map[string]struct {
		owner   string
		stopped bool
		status  string
	}{
		"the principal does not own the target": {"usr_other", false, "FAILED"},
		"the tenant's kill switch is on":        {"usr_01", true, "HELD_SENDING_STOPPED"},
	} {
		t.Run(name, func(t *testing.T) {
			whdEach(t, func(t *testing.T, w *whdWorld, d whdDestination) {
				w.qualify(t, whdConnector, true, time.Hour)
				w.whrSeal(t, "the source did not answer")
				w.realTrust(t, tc.owner)
				w.whrStop(t, tc.stopped)
				ref := w.handOff(t, whdInv, "whr0003")
				w.rounds(t, 3)
				w.whrStop(t, false) // clearing it sends nothing by itself
				w.rounds(t, 3)
				whdArrived(t, d, 0)
				w.mustBe(t, whdInv, "ESCALATING", 0)
				if a, n := w.alert(t, ref), w.events(t, "GRANT_ISSUED"); a != tc.status || n != 0 {
					t.Errorf("alert %q and %d grants; want %s and none", a, n, tc.status)
				}
			})
		})
	}
}

func (w *whdWorld) whrStop(t *testing.T, on bool) {
	t.Helper()
	if _, err := w.admin.Exec(endCtx(t), `UPDATE tenant SET kill_switch = $2 WHERE tenant_id = $1`, endTenant, on); err != nil {
		t.Fatal(err)
	}
}

func (w *whdWorld) packCapabilities(t *testing.T) (out []string) {
	t.Helper()
	var doc struct {
		Capabilities []struct {
			ID string `json:"capability_id"`
		}
	}
	if err := json.Unmarshal(w.pack.PackBytes(), &doc); err != nil || len(doc.Capabilities) < 2 {
		t.Fatalf("the pack's capabilities: %d, %v", len(doc.Capabilities), err)
	}
	for _, c := range doc.Capabilities {
		out = append(out, c.ID)
	}
	return out
}
