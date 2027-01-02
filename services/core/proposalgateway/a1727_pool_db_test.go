package proposalgateway

// BEN-39 P6, the Architect's ruling A1727 on noema#1588 (A1679; EC-E16; INV-30), on a real PostgreSQL with every migration: a request's hold must not keep one
// pooled connection of the tenant's core-edge login while its Record write waits for a second one from the same pool. With the pool at N connections, N+1
// proposals of one tenant sent at once all settle: each gets a definite answer, none waits out its timeout. SYNTHETIC data only (AGENT-25).

import (
	"context"
	"fmt"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/edge/agentkeys"
	"github.com/Noemai-org/noema/services/core/edge/proposalsig"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/internal/testpg"
	"github.com/Noemai-org/noema/services/core/understanding"
	"github.com/Noemai-org/noema/services/core/understanding/proposal"
)

// poolAdmitter and poolRunner are the admission and the run of the pool test: safe to share between the parallel requests, and immediate, so the only
// contention is the core-edge pool's.
type poolAdmitter struct{}

func (poolAdmitter) Admit(context.Context, contracts.ActionProposalV1, understanding.AgentSession, proposal.Ref) (string, error) {
	return "int_SYNTH01@1", nil
}

func (poolAdmitter) Reject(context.Context, understanding.AgentSession, string, []understanding.Reason) error {
	return nil
}

type poolRunner struct{}

func (poolRunner) Run(context.Context, understanding.AgentSession, RunRequest) (View, error) {
	return View{Progress: contracts.ProposalReplyV1ProposalProgressRECEIVED}, nil
}

func (poolRunner) State(context.Context, understanding.AgentSession, string, string) (View, error) {
	return View{Progress: contracts.ProposalReplyV1ProposalProgressRECEIVED}, nil
}

type poolIDs struct {
	mu sync.Mutex
	n  int
}

func (i *poolIDs) ID(prefix string) (string, error) {
	i.mu.Lock()
	defer i.mu.Unlock()
	i.n++
	return fmt.Sprintf("%s_POOL%02d", prefix, i.n), nil
}

// limitedPool is the tenant's core-edge login with at most n connections.
func limitedPool(t *testing.T, login *pgxpool.Pool, n int32) *pgxpool.Pool {
	t.Helper()
	cfg := login.Config()
	cfg.MaxConns, cfg.MinConns = n, 0
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	p, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(p.Close)
	return p
}

// A1727: pool of N, N+1 parallel proposals from one tenant, all settle. Each request holds its key's hold while it is received; if the hold keeps a pooled
// connection and the receipt asks the same pool for another, N holders take every connection and wait on each other until their timeouts.
func TestNPlusOneParallelProposalsOfOneTenantAllSettleOnAPoolOfN(t *testing.T) {
	const n = 4
	dw := newDBWorld(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	if _, err := dw.admin.Exec(ctx, `INSERT INTO tenant (tenant_id, name) VALUES ($1, 'Synthetic')`, tTenant); err != nil {
		t.Fatal(err)
	}
	dw.j.Append[tTenant] = limitedPool(t, testpg.EmitterLogin(t, dw.admin, dw.dsn, tTenant, "core-edge"), n)
	dw.j.Read[tTenant] = testpg.TenantLogin(t, dw.admin, dw.dsn, "record_read", tTenant)
	dw.j.Timeout = 3 * time.Second // a request that waits for a connection its own hold keeps waits this long, then is UNDETERMINED

	w := newWorld(t, true)
	rl, err := agentkeys.NewReloader(w.dir, []string{tTenant}, bounds, noChanges{})
	if err != nil {
		t.Fatal(err)
	}
	ch, err := proposalsig.NewChecker(proposalsig.Config{FreshnessWindow: window, Skew: skew, Clock: w.clk})
	if err != nil {
		t.Fatal(err)
	}
	g, err := New(Config{Enabled: true, Audience: tAudience, Keys: rl, Signatures: ch, Requests: tenantVerifiers(t, w.clk, &nonceDouble{seen: map[string]bool{}}), Journal: dw.j, Admit: poolAdmitter{}, Run: poolRunner{}, IDs: &poolIDs{}, Now: w.clk.Now, Reads: roomyReads(t, w.clk.Now)})
	if err != nil {
		t.Fatal(err)
	}
	ins := make([]Inbound, n+1)
	for i := range ins { // each its own request_id and its own signature
		body := fmt.Sprintf(`{"request_id":"%08x-4f50-4617-8899-aabbccddeeff","capability_id":"work.cap.move_item","target_ref":"work.item:IT-7","params":{"queue":"REVIEW"}}`, 0xa0+i)
		ins[i] = w.signed(w.key, "agk_SYNTH01", http.MethodPost, tPath, []byte(body))
	}
	type answer struct {
		out contracts.ProposalReplyV1
		r   *Refusal
	}
	answers := make([]answer, len(ins))
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := range ins {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			rctx, stop := context.WithTimeout(ctx, 20*time.Second)
			defer stop()
			out, r := g.Propose(rctx, ins[i], fmt.Sprintf("corr_POOL%02d", i))
			answers[i] = answer{out, r}
		}(i)
	}
	close(start)
	wg.Wait()
	for i, a := range answers {
		if a.r != nil {
			t.Errorf("proposal %d of %d on a pool of %d: refused %s (%s); want it settled", i+1, n+1, n, a.r.Code, a.r.Class)
			continue
		}
		if a.out.Progress != contracts.ProposalReplyV1ProposalProgressRECEIVED || a.out.ProposalId == "" {
			t.Errorf("proposal %d: reply %+v; want RECEIVED with its proposal", i+1, a.out)
		}
	}
	if got := dw.events(tTenant, eventReceived); got != n+1 {
		t.Fatalf("%d PROPOSAL_RECEIVED events; want %d, one per proposal", got, n+1)
	}
}
