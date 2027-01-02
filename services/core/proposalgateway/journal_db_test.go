package proposalgateway

// BEN-39 P6 on a real PostgreSQL with every migration (A1490 D7; EC-E16; REQ-SEC-004; INV-30; SYNTHETIC): PROPOSAL_RECEIVED is in the Record before
// anything else, layer 1 deduplicates from the Record alone (there is no proposal table), a repeat appends PROPOSAL_DEDUPLICATED, another body is a
// conflict, a key in flight is TRY_LATER, and each tenant and agent reads only its own.

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/internal/recordsig"
	"github.com/Noemai-org/noema/services/core/internal/testpg"
	"github.com/Noemai-org/noema/services/core/migrations"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/db"
	platformids "github.com/Noemai-org/noema/services/core/platform/ids"
	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/understanding"
)

func TestMain(m *testing.M) { testpg.Main(m) }

type dbWorld struct {
	t     *testing.T
	admin *pgxpool.Pool
	dsn   string
	clk   *clock.Manual
	j     *RecordJournal
	// logins holds one emitter login per tenant and emitter: testpg creates a database role per login, and a second login with the same name is refused.
	logins map[string]*pgxpool.Pool
}

// dbT0 is the Record's SYNTHETIC clock at the start of each test, and the time of each receipt (At) unless a test moves both.
var dbT0 = time.Date(2026, 11, 12, 9, 0, 0, 0, time.UTC)

// roomyLimits are SYNTHETIC limits no test of P6 reaches (AGENT-25): the journal refuses every receipt without limits (BEN-39 P7).
var roomyLimits = Limits{AgentRequests: 1000, AgentWindow: time.Hour, TargetDenials: 1000, DenialWindow: time.Hour, SecurityEvents: 1000, SecurityWindow: time.Hour}

func newDBWorld(t *testing.T) dbWorld {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	admin, dsn := testpg.NewDatabase(t)
	if _, err := db.Migrate(ctx, admin, migrations.FS); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	clk := clock.NewManual(dbT0)
	j := &RecordJournal{Append: map[string]*pgxpool.Pool{}, Read: map[string]*pgxpool.Pool{}, Timeout: 5 * time.Second, Limits: roomyLimits,
		Appender: &chain.Appender{Clock: clk, IDs: platformids.New(clk, nil), Signers: recordsig.All(t, admin, "proposalgateway", nil)}}
	for _, id := range []string{"ten_aa", "ten_bb"} {
		if _, err := admin.Exec(ctx, `INSERT INTO tenant (tenant_id, name) VALUES ($1, 'Synthetic')`, id); err != nil {
			t.Fatal(err)
		}
		j.Append[id] = testpg.EmitterLogin(t, admin, dsn, id, "core-edge")
		j.Read[id] = testpg.TenantLogin(t, admin, dsn, "record_read", id)
	}
	return dbWorld{t: t, admin: admin, dsn: dsn, clk: clk, j: j, logins: map[string]*pgxpool.Pool{}}
}

func received(tenant, principal, agent, requestID, prp, body, sig string) Received {
	return Received{TenantID: tenant, CorrelationID: "corr_" + prp[4:], Actor: "end_user:" + principal, PrincipalID: principal, At: dbT0,
		Payload: contracts.RecordEventV6ProposalReceivedPayload{ProposalId: contracts.CommonV3ProposalId(prp), RequestId: contracts.CommonV3ClientRequestId(requestID),
			AgentId: contracts.CommonV3AgentId(agent), Kid: "agk_SYNTH01", DelegationRef: "dlg_SYNTH01", CapabilityId: "work.cap.move_item", TargetRef: "work.item:IT-7",
			BodySha256: contracts.CommonV3Hash(body), ParamsSha256: contracts.CommonV3Hash(body), SignatureSha256: contracts.CommonV3Hash(sig),
			KeyListDigest: contracts.CommonV3Hash(body), KeyListGeneration: 1, Assurance: string(contracts.EnumsV4AssuranceSESSION),
			AgentVerification: contracts.RecordEventV6ProposalReceivedPayloadAgentVerification{Facts: understanding.AllAgentFacts()}}}
}

// The hashes hold letters, as real ones do: the Record refuses a long run of digits in any string that is not a typed value (payloadguard).
const (
	hex64a = "1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a"
	hex64b = "2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b"
	h1     = "sha256:" + hex64a
	h2     = "sha256:" + hex64b
	s1     = "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	s2     = "sha256:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	s3     = "sha256:cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc"
	rq1    = "0b1c2d3e-4f50-4617-8899-aabbccddeeff"
	rq2    = "1b1c2d3e-4f50-4617-8899-aabbccddeeff"
)

func (w dbWorld) events(tenant, eventType string) int {
	w.t.Helper()
	var n int
	if err := w.admin.QueryRow(context.Background(), `SELECT count(*) FROM record_event WHERE tenant_id = $1 AND event_type = $2`, tenant, eventType).Scan(&n); err != nil {
		w.t.Fatal(err)
	}
	return n
}

func TestTheRecordIsTheOnlyDeduplicationStore(t *testing.T) {
	w := newDBWorld(t)
	ctx := context.Background()
	first, err := w.j.Receive(ctx, received("ten_aa", "usr_SYNTH01", "agt_SYNTH01", rq1, "prp_FIRST1", h1, s1))
	if err != nil || first.Deduplicated || first.EventID == "" {
		t.Fatalf("%+v %v", first, err)
	}
	again, err := w.j.Receive(ctx, received("ten_aa", "usr_SYNTH01", "agt_SYNTH01", rq1, "prp_AGAIN1", h1, s2))
	if err != nil || !again.Deduplicated || again.ProposalID != "prp_FIRST1" || again.EventID != first.EventID || again.CorrelationID != first.CorrelationID {
		t.Fatalf("the repeat %+v %v; want the original", again, err)
	}
	if w.events("ten_aa", "PROPOSAL_RECEIVED") != 1 || w.events("ten_aa", "PROPOSAL_DEDUPLICATED") != 1 {
		t.Fatal("a repeat was received again, or not recorded as a repeat")
	}
	if _, err := w.j.Receive(ctx, received("ten_aa", "usr_SYNTH01", "agt_SYNTH01", rq1, "prp_OTHER1", h2, s3)); !errors.Is(err, ErrConflict) {
		t.Fatalf("another body under the same request id: %v; want ErrConflict", err)
	}
	// The same request id from another agent, another principal or another tenant is a different key.
	for _, r := range []Received{received("ten_aa", "usr_SYNTH01", "agt_SYNTH02", rq1, "prp_AGENT2", h1, s3), received("ten_aa", "usr_SYNTH02", "agt_SYNTH01", rq1, "prp_PRIN02", h1, "sha256:dddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddd"),
		received("ten_bb", "usr_SYNTH01", "agt_SYNTH01", rq1, "prp_TENB01", h1, "sha256:eeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeee")} {
		if got, err := w.j.Receive(ctx, r); err != nil || got.Deduplicated {
			t.Fatalf("%s: %+v %v", r.Payload.ProposalId, got, err)
		}
	}
	// A signature already recorded on another request is a replay.
	if _, err := w.j.Receive(ctx, received("ten_aa", "usr_SYNTH01", "agt_SYNTH01", rq2, "prp_REPLAY", h2, s1)); !errors.Is(err, ErrReplayed) {
		t.Fatalf("a recorded signature on a new request: %v; want ErrReplayed", err)
	}
}

func TestAKeyInFlightIsTryLater(t *testing.T) {
	w := newDBWorld(t)
	ctx := context.Background()
	r := received("ten_aa", "usr_SYNTH01", "agt_SYNTH01", rq1, "prp_FIRST1", h1, s1)
	tx, err := w.j.Append["ten_aa"].Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	key := r.TenantID + "|" + r.PrincipalID + "|" + string(r.Payload.AgentId) + "|" + string(r.Payload.RequestId)
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, key); err != nil {
		t.Fatal(err)
	}
	if _, err := w.j.Receive(ctx, r); !errors.Is(err, ErrInFlight) {
		t.Fatalf("%v; want ErrInFlight", err)
	}
	if w.events("ten_aa", "PROPOSAL_RECEIVED") != 0 {
		t.Fatal("a proposal in flight was received twice")
	}
}

func TestAStatusIsReadOnlyByItsOwnAgentPrincipalAndTenant(t *testing.T) {
	w := newDBWorld(t)
	ctx := context.Background()
	first, err := w.j.Receive(ctx, received("ten_aa", "usr_SYNTH01", "agt_SYNTH01", rq1, "prp_FIRST1", h1, s1))
	if err != nil {
		t.Fatal(err)
	}
	if got, err := w.j.Find(ctx, "ten_aa", "usr_SYNTH01", "agt_SYNTH01", "prp_FIRST1"); err != nil || got.EventID != first.EventID {
		t.Fatalf("%+v %v", got, err)
	}
	for _, q := range [][4]string{{"ten_aa", "usr_SYNTH02", "agt_SYNTH01", "prp_FIRST1"}, {"ten_aa", "usr_SYNTH01", "agt_SYNTH02", "prp_FIRST1"},
		{"ten_bb", "usr_SYNTH01", "agt_SYNTH01", "prp_FIRST1"}, {"ten_aa", "usr_SYNTH01", "agt_SYNTH01", "prp_NOSUCH"}} {
		if _, err := w.j.Find(ctx, q[0], q[1], q[2], q[3]); !errors.Is(err, ErrNotFound) {
			t.Fatalf("%v: %v; want ErrNotFound", q, err)
		}
	}
}

// EC-E16: an append the Record refuses leaves nothing, and Receive reports the error.
func TestNoLoginNoReceipt(t *testing.T) {
	w := newDBWorld(t)
	if _, err := w.j.Receive(context.Background(), received("ten_zz", "usr_SYNTH01", "agt_SYNTH01", rq1, "prp_FIRST1", h1, s1)); err == nil {
		t.Fatal("a tenant with no Record login received a proposal")
	}
	if _, err := (&RecordJournal{}).Receive(context.Background(), received("ten_aa", "usr_SYNTH01", "agt_SYNTH01", rq1, "prp_FIRST1", h1, s1)); err == nil {
		t.Fatal("an unwired journal received a proposal")
	}
}
