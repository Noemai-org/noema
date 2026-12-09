package main

// STM-01 (A935; REQ-CTX-006, REQ-AMB-002, REQ-AMB-003, REQ-AMB-004; INV-11, INV-12, INV-14, INV-19; AGENT-16): the composition builds trust.Candidates and trust.Ownership over ONE
// principal-scoped read port. The tests run the real candidates read, ranker, labeller and recipient matcher over the real pack, so what one part writes the next must accept.

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/adapters"
	"github.com/Noemai-org/noema/services/core/evidence/standinsource"
	"github.com/Noemai-org/noema/services/core/trust/decide"
	"github.com/Noemai-org/noema/services/core/trust/intake"
	"github.com/Noemai-org/noema/services/core/understanding/intentstore"
)

// ccBank is an enterprise's candidate search over SYNTHETIC rows: it answers only the scope's own rows inside the window, and marks the page complete.
type ccBank struct {
	rows  map[adapters.Scope][]adapters.Candidate
	calls int
}

func (b *ccBank) FindCandidates(_ context.Context, scope adapters.Scope, q adapters.TransactionQuery) (adapters.CandidatePage, error) {
	b.calls++
	from, _ := time.Parse(time.RFC3339Nano, q.From)
	to, _ := time.Parse(time.RFC3339Nano, q.To)
	page := adapters.CandidatePage{Complete: true}
	for _, r := range b.rows[scope] {
		at, _ := time.Parse(time.RFC3339Nano, r.OccurredAt)
		if !at.Before(from) && !at.After(to) {
			page.Items = append(page.Items, r)
		}
	}
	return page, nil
}

func ccRow(ref, at string) adapters.Candidate {
	return adapters.Candidate{TransactionRef: ref, AccountRef: "acct_00004321", Direction: adapters.DirectionOutgoing, AmountMinor: 2_000_000, Currency: "NGN", Counterparty: "Synthetic Person", OccurredAt: at}
}

func ccWorld() *ccBank {
	return &ccBank{rows: map[adapters.Scope][]adapters.Candidate{
		{TenantID: "ten_aa", PrincipalID: "usr_alice"}: {ccRow("TX0001", "2026-11-18T09:30:00Z"), ccRow("TX0002", "2026-11-18T08:10:00Z")},
		{TenantID: "ten_aa", PrincipalID: "usr_bob"}:   {ccRow("TX0003", "2026-11-18T09:31:00Z")},
	}}
}

type ccIntents struct{ doc intentstore.Admitted }

func (i ccIntents) Get(context.Context, string, int) (intentstore.Admitted, error) { return i.doc, nil }

func ccCurrencies() string { return filepath.Join("..", "..", "..", "..", "contracts", "currencies.json") }

// ccIn is the wiring's input with a read source for ten_aa and every setting the two adapters need.
func ccIn(t *testing.T, bank adapters.Transactions, set map[string]string) trustWiringIn {
	t.Helper()
	in := twProduction(t)
	in.Read, in.ReadTenant = bank, "ten_aa"
	e := envMap{EnvTrustDBTimeout: "750", EnvPayloadMaxBytes: "1048576", EnvReadTimeoutMS: "2000", EnvCurrenciesFile: ccCurrencies()}
	for k, v := range set {
		e[k] = v
	}
	in.Env = Env{Getenv: e.get, ReadFile: os.ReadFile, ReadDir: os.ReadDir}
	return in
}

func ccWired(t *testing.T, in trustWiringIn) (trustWired, TrustAdapters) {
	t.Helper()
	w, err := wireTrustInputs(in)
	if err != nil {
		t.Fatal(err)
	}
	return w, w.fill(TrustAdapters{})
}

func TestCandidatesAndOwnershipAreBuiltOverTheOneReadPort(t *testing.T) {
	w, a := ccWired(t, ccIn(t, ccWorld(), nil))
	if a.Candidates == nil || a.Ownership == nil {
		t.Fatalf("Candidates %v, Ownership %v; reasons %v", a.Candidates, a.Ownership, w.Reasons)
	}
}

// INV-12, INV-19: the pack's ownership rule answered by the real read. Another principal's transaction is not owned; a tenant the source does not serve is an error, never "not owned".
func TestOwnershipIsAnsweredByTheRealRead(t *testing.T) {
	node, kind := tiOwnedNode(t)
	_, a := ccWired(t, ccIn(t, ccWorld(), nil))
	if a.Ownership == nil {
		t.Fatal("Ownership is not built")
	}
	for name, c := range map[string]struct {
		target string
		want   bool
	}{"their own": {kind + ":TX0001", true}, "another principal's": {kind + ":TX0003", false}, "one that does not exist": {kind + ":TX9999", false}} {
		owned, err := a.Ownership.OwnsTarget(tiDeadline(t), "ten_aa", "usr_alice", tiIntent("ten_aa", "usr_alice", node, c.target))
		if err != nil || owned != c.want {
			t.Errorf("%s: owned %v, err %v; want %v", name, owned, err, c.want)
		}
	}
	if owned, err := a.Ownership.OwnsTarget(tiDeadline(t), "ten_bb", "usr_alice", tiIntent("ten_bb", "usr_alice", node, kind+":TX0001")); err == nil || owned {
		t.Errorf("a tenant the source does not serve: owned %v, err %v; want an error", owned, err)
	}
}

// REQ-AMB-003, REQ-AMB-004: the principal's candidates, scored by the pack's weights and labelled by the pack's templates, with no name and no full account number.
func TestCandidatesAreReadScoredAndLabelledFromThePack(t *testing.T) {
	node, _ := tiOwnedNode(t)
	bank := ccWorld()
	in := ccIn(t, bank, nil)
	doc := []byte(`{"principal":{"principal_id":"usr_alice"},"slots":{` +
		`"subject_resource":{"type":"Resource","surface_form":"the transfer"},` +
		`"when":{"type":"TimeRef","surface_form":"this morning","window":["2026-11-18T06:00:00Z","2026-11-18T11:00:00Z"]},` +
		`"amount":{"type":"Quantity","value":2000000,"unit":"NGN","surface_form":"20k"},` +
		`"counterparty":{"type":"Party","surface_form":"Synthetic Person"}}}`)
	in.CandidateIntents = ccIntents{intentstore.Admitted{TenantID: "ten_aa", IntentID: "int_synth01", Version: 1, IntentNode: node, CorrelationID: "corr_synth01", JSON: doc}}
	_, a := ccWired(t, in)
	if a.Candidates == nil {
		t.Fatal("Candidates is not built")
	}
	intent := tiIntent("ten_aa", "usr_alice", node, "")
	intent.View.RequiredSlots = map[string]decide.SlotStatus{"subject_resource": decide.SlotStatus("UNRESOLVED")}
	got, err := a.Candidates.ScopedCandidates(tiDeadline(t), "ten_aa", "usr_alice", intent)
	if err != nil {
		t.Fatalf("the read, rank and label of the principal's candidates failed: %v (%v)", err, errorsCause(err))
	}
	if len(got.Ranked) != 2 {
		t.Fatalf("%d candidates; want the principal's two", len(got.Ranked))
	}
	for _, r := range got.Ranked {
		// OPEN (CONFLICT on the pull request): the adapter does not put the customer's words in the read (REQ-CTX-007) and the read computes the recipient match only from them, so the
		// recipient's weight is never earned: amount and time give 5500 of the pack's 7000 floor, and Trust offers none of these. This pins today's behaviour so the fix changes it in sight.
		if r.Score != 5500 || got.Disambiguation.Floor != 7000 || !strings.Contains(r.Display, "20,000.00 NGN") || !strings.Contains(r.Display, "account ending 4321") ||
			strings.Contains(r.Display, "Synthetic Person") || strings.Contains(r.Display, "00004321") {
			t.Errorf("score %d (floor %d), display %q", r.Score, got.Disambiguation.Floor, r.Display)
		}
	}
	var none intake.TargetCandidates
	none, err = a.Candidates.ScopedCandidates(tiDeadline(t), "ten_bb", "usr_alice", tiIntent("ten_bb", "usr_alice", node, ""))
	if err == nil || len(none.Ranked) != 0 {
		t.Errorf("a tenant the source does not serve: %d candidates, err %v; want an error", len(none.Ranked), err)
	}
}

func errorsCause(err error) error {
	if u, ok := err.(interface{ Unwrap() error }); ok {
		return u.Unwrap()
	}
	return nil
}

// AGENT-16: an absent part is named by the setting that would supply it, and no default fills it.
func TestEachAbsentPartOfTheReadIsNamed(t *testing.T) {
	for name, c := range map[string]struct {
		edit             func(*trustWiringIn)
		set              map[string]string
		missing, adapter string
		ownershipBuilt   bool
	}{
		"no source":           {edit: func(in *trustWiringIn) { in.Read = nil }, missing: standinsource.EnvURL, adapter: "Ownership"},
		"no read bound":       {set: map[string]string{EnvReadTimeoutMS: ""}, missing: EnvReadTimeoutMS, adapter: "Ownership"},
		"no currency table":   {set: map[string]string{EnvCurrenciesFile: ""}, missing: EnvCurrenciesFile, adapter: "Candidates", ownershipBuilt: true},
		"a tenant not served": {edit: func(in *trustWiringIn) { in.ReadTenant = "ten_zz" }, missing: standinsource.EnvTenantID, adapter: "Candidates"},
	} {
		in := ccIn(t, ccWorld(), c.set)
		if c.edit != nil {
			c.edit(&in)
		}
		w, a := ccWired(t, in)
		if a.Candidates != nil || (a.Ownership != nil) != c.ownershipBuilt || !slices.Contains(w.Reasons[c.adapter], c.missing) {
			t.Errorf("%s: Candidates %v, Ownership built %v, reasons %v; want %s named on %s", name, a.Candidates, a.Ownership != nil, w.Reasons, c.missing, c.adapter)
		}
	}
}

// A given setting that cannot be applied stops the process and repeats no value.
func TestAnUnusableCurrencyTableStopsTheStart(t *testing.T) {
	bad := filepath.Join(t.TempDir(), "synthetic-bad-table.json")
	if err := os.WriteFile(bad, []byte(`{"currencies":{}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := wireTrustInputs(ccIn(t, ccWorld(), map[string]string{EnvCurrenciesFile: bad}))
	if err == nil || !strings.Contains(err.Error(), EnvCurrenciesFile) || strings.Contains(err.Error(), "synthetic-bad-table") {
		t.Fatalf("err %v; want a stop that names the setting and no value", err)
	}
}

// The composition hands the stand-in it is configured with to the wiring (A935: G1 runs on it).
func TestTheCompositionHandsTheStandInReadToTheWiring(t *testing.T) {
	e := twProductionEnv(t)
	dir := t.TempDir()
	tok, key := filepath.Join(dir, "token"), filepath.Join(dir, "key")
	for _, f := range []string{tok, key} {
		if err := os.WriteFile(f, []byte("synthetic-"+filepath.Base(f)+"-value\n"), 0o400); err != nil {
			t.Fatal(err)
		}
	}
	e[standinsource.EnvURL], e[standinsource.EnvTenantID], e[standinsource.EnvRuntimeTokenFile], e[standinsource.EnvPrincipalKeyFile] = "http://127.0.0.1:1", "ten_aa", tok, key
	var calls twCalls
	_, _, closer, err := twBuild(t, e, twDeps(&loaded{}), &calls)
	if err != nil {
		t.Fatal(err)
	}
	defer closer()
	if len(calls.wired) != 1 || calls.wired[0].Read == nil || calls.wired[0].ReadTenant != "ten_aa" {
		t.Fatalf("the wiring did not get the stand-in read: %d calls", len(calls.wired))
	}
}
