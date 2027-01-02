package main

// BEN-39 P6b item 11 (PERD §47; REQ-AUD-003; A1518: the status read is measured and reported, not asserted; SYNTHETIC): one status poll's work after the Record read:
// the verification of the tenant's whole chain from genesis (chain.VerifyRows), the keep of the proposal's correlation and the view. The chain is SYNTHETIC SECURITY_EVENT rows
// built by the chain's own Body and Hash, one in every ten on the proposal's correlation. The database read (chain.ReadChain over one REPEATABLE READ transaction) is not in this
// number: it needs Postgres, which this benchmark does not start.

import (
	"fmt"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/crypto"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

const benchTenant = "ten_synth01"

func benchChain(tb testing.TB, n int) []chain.Row {
	tb.Helper()
	version, ok := contracts.EventMinor("SECURITY_EVENT")
	if !ok {
		tb.Fatal("SECURITY_EVENT has no version")
	}
	at := time.Date(2026, 12, 21, 9, 0, 0, 0, time.UTC)
	prev := chain.GenesisHash(benchTenant)
	rows := make([]chain.Row, 0, n)
	for i := 1; i <= n; i++ {
		corr := fmt.Sprintf("corr_synth%06d", i)
		if i%10 == 0 {
			corr = "corr_synthpoll"
		}
		ev := chain.Event{TenantID: benchTenant, CorrelationID: corr, WrittenBy: "core-edge", Actor: chain.StoredKind("end_user") + ":usr_SYNTH01", EventType: "SECURITY_EVENT",
			Kind: chain.SecurityKinds()[0], ObjectRef: "agt_SYNTH01", SchemaVersion: version, Payload: map[string]any{"agent_id": "agt_SYNTH01", "reason_code": "SESSION_INVALID"}}
		ph, canon, err := chain.PayloadHash(ev.Payload)
		if err != nil {
			tb.Fatal(err)
		}
		id := fmt.Sprintf("recev_synth%08d", i)
		body := chain.Body(ev, id, int64(i), prev, ph, at.Add(time.Duration(i)*time.Millisecond))
		hash, err := chain.Hash(prev, body)
		if err != nil {
			tb.Fatal(err)
		}
		bodyJSON, err := crypto.CanonicalJSON(body)
		if err != nil {
			tb.Fatal(err)
		}
		sv, _ := body["schema_version"].(string)
		row := chain.Row{Seq: int64(i), EventID: id, PrevHash: prev, Hash: hash, WrittenBy: ev.WrittenBy, Actor: ev.Actor, EventType: ev.EventType, ObjectRef: ev.ObjectRef,
			PayloadHash: ph, CorrelationID: corr, SchemaVersion: sv, Body: string(bodyJSON)}
		if c, ok := canon.(string); ok {
			row.Payload = &c
		}
		rows = append(rows, row)
		prev = hash
	}
	return rows
}

// The synthetic chain verifies, so the measurement is of a poll that succeeds.
func TestTheSyntheticPollChainVerifies(t *testing.T) {
	rows, err := verifiedCorrelation(benchTenant, "corr_synthpoll", benchChain(t, 100))
	if err != nil || len(rows) != 10 {
		t.Fatalf("%d rows, %v", len(rows), err)
	}
	if v, err := proposalView(rows, viewNow); err != nil || v.Progress != contracts.ProposalReplyV1ProposalProgressRECEIVED {
		t.Fatalf("%+v %v", v, err)
	}
}

// The cost of one poll at 1,000 and 10,000 rows is measured and logged, never asserted (PERD §47 states no budget for it; [OPEN]). A plain test, not a Go benchmark
// function: the core's lint refuses a benchmark-aware identifier in the core (REQ-TST-006), so the number is taken with the test's own timer over a fixed count.
func TestTheCostOfOneStatusPollIsMeasuredAtTwoChainSizes(t *testing.T) {
	const polls = 3
	for _, n := range []int{1000, 10000} {
		all := benchChain(t, n)
		poll := func() {
			rows, err := verifiedCorrelation(benchTenant, "corr_synthpoll", all)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := proposalView(rows, viewNow); err != nil {
				t.Fatal(err)
			}
		}
		var wall clock.Clock = clock.System{} // the measurement's own wall clock, through the clock interface
		start := wall.Now()
		for range polls {
			poll()
		}
		perPoll := wall.Now().Sub(start) / polls
		allocs := testing.AllocsPerRun(1, poll)
		t.Logf("chain of %d rows: %v and %.0f allocations per poll (the database read is not included)", n, perPoll, allocs)
	}
}
