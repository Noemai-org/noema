package main

// EXE-18, the composed delivery of a handoff (REQ-TRU-010, REQ-EXE-006, REQ-EXE-010, REQ-VER-001, REQ-VER-004; INV-03, INV-04, INV-07, INV-12, INV-14, AGENT-07, AGENT-08, AGENT-13; A1853, A1869, A1877,
// A1881, A1889, A1890, A1900). The same tests run, unchanged, over every kind of connector this build has and over a third kind that exists only here. SYNTHETIC: "tested against a simulator".

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/execution/handoffconn"
	"github.com/Noemai-org/noema/services/core/execution/handoffsource"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/connectorsdk"
)

// whdDestination is one destination under test.
type whdDestination interface {
	LoseReply(handoffRef string) error
	Vanish(handoffRef string) error
	Arrived() ([]string, error)
}

// whdKinds gives, for each kind, a fresh destination and the loader of the connectors that reach it.
func whdKinds(t *testing.T) map[string]func(*testing.T) (whdDestination, HandoffConnectors) {
	t.Helper()
	out := map[string]func(*testing.T) (whdDestination, HandoffConnectors){"a kind only this test has": func(*testing.T) (whdDestination, HandoffConnectors) {
		page := &whdPage{}
		return page, func(_ func(string) string, clk clock.Clock) (*handoffconn.Registry, []string, error) {
			r, err := handoffconn.New(whdTargets("page", json.RawMessage(`{}`)), map[string]handoffconn.Builder{"page": page.build}, clk)
			return r, nil, err
		}
	}}
	binary := simBinary(t, rcvRepoRoot())
	for i, kind := range simKinds() {
		out["build kind "+string(rune('A'+i))] = func(t *testing.T) (whdDestination, HandoffConnectors) {
			d := simStart(t, binary, kind, endTenant, clock.System{}.Now())
			file := filepath.Join(t.TempDir(), "targets.json")
			if err := os.WriteFile(file, whdTargets(kind, d.Config), 0o600); err != nil {
				t.Fatal(err)
			}
			return d, func(_ func(string) string, clk clock.Clock) (*handoffconn.Registry, []string, error) { // the production loader, over its one setting
				return handoffsource.FromEnv(envMap{handoffconn.EnvTargetsFile: file}.get, clk)
			}
		}
	}
	return out
}

func whdTargets(kind string, config json.RawMessage) []byte {
	return whdTargetsOf(endTenant, kind, config)
}

func whdTargetsOf(tenant, kind string, config json.RawMessage) []byte {
	raw, _ := json.Marshal(map[string]any{"schema_version": "1.0", "targets": []any{map[string]any{"tenant_id": tenant, "connector_id": whdConnector, "kind": kind, "config": config}}})
	return raw
}

// whdEach runs the test over a fresh world of every kind.
func whdEach(t *testing.T, test func(*testing.T, *whdWorld, whdDestination)) {
	for name, start := range whdKinds(t) {
		t.Run(name, func(t *testing.T) {
			t.Parallel() // each kind has a world of its own: its database, its keys and its destination
			d, connectors := start(t)
			test(t, newWhdWorld(t, connectors), d)
		})
	}
}

// whdRotated runs each named case once, over a world of its own, and gives the kinds to the cases in turn: for what does not depend on the kind, which every kind must still meet.
func whdRotated(t *testing.T, names []string, test func(*testing.T, string, *whdWorld, whdDestination)) {
	kinds := whdKinds(t)
	order := slices.Sorted(maps.Keys(kinds))
	slices.Sort(names)
	for i, name := range names {
		kind := order[i%len(order)]
		t.Run(name+" on "+kind, func(t *testing.T) {
			t.Parallel()
			d, connectors := kinds[kind](t)
			test(t, name, newWhdWorld(t, connectors), d)
		})
	}
}

func whdArrived(t *testing.T, d whdDestination, want int) []string {
	t.Helper()
	got, err := d.Arrived()
	if err != nil || len(got) != want {
		t.Fatalf("the destination holds %d messages (%v), %v; want %d", len(got), got, err, want)
	}
	return got
}

const whdInv = "inv_whd0001"

func TestAHandoffIsDeliveredOnceProvenAndOnlyThenEscalated(t *testing.T) {
	whdEach(t, func(t *testing.T, w *whdWorld, d whdDestination) {
		w.qualify(t, whdConnector, true, time.Hour)
		ref := w.handOff(t, whdInv, "whd0001")
		w.rounds(t, 1) // the round that asks, sends and proves may be one or several
		w.rounds(t, 5)
		w.mustBe(t, whdInv, "ESCALATED", 1)
		if msgs := whdArrived(t, d, 1); !strings.Contains(msgs[0], ref) {
			t.Errorf("the message does not name the handoff: %s", msgs[0])
		}
		if w.trust.n != 1 || w.events(t, "GRANT_SPENT") != 1 || w.events(t, "RECEIPT") != 1 || w.events(t, "OPS_ALERT_RAISED") != 0 || w.alert(t, ref) != "" {
			t.Errorf("%d grants asked, %d spent, %d receipts, %d alerts; want one of each and no alert", w.trust.n, w.events(t, "GRANT_SPENT"), w.events(t, "RECEIPT"), w.events(t, "OPS_ALERT_RAISED"))
		}
		w.boot(t) // a second start has nothing to send
		w.rounds(t, 3)
		whdArrived(t, d, 1)
	})
}

func TestALostReplyIsFoundAndNeverSentAgain(t *testing.T) {
	whdEach(t, func(t *testing.T, w *whdWorld, d whdDestination) {
		w.qualify(t, whdConnector, true, time.Hour)
		if err := d.LoseReply("hof_whd0001"); err != nil {
			t.Fatal(err)
		}
		w.handOff(t, whdInv, "whd0001")
		for range 6 {
			w.boot(t) // every round is a new process: nothing is remembered but the database and the destination
			w.rounds(t, 1)
		}
		w.mustBe(t, whdInv, "ESCALATED", 1)
		whdArrived(t, d, 1)
		if w.trust.n != 1 || w.events(t, "GRANT_SPENT") != 1 {
			t.Errorf("%d grants asked, %d spent; want one", w.trust.n, w.events(t, "GRANT_SPENT"))
		}
	})
}

func TestADeliveryThatCannotBeProvenIsNeverResentAndStaysEscalating(t *testing.T) {
	whdEach(t, func(t *testing.T, w *whdWorld, d whdDestination) {
		w.qualify(t, whdConnector, true, time.Hour)
		if err := d.Vanish("hof_whd0001"); err != nil {
			t.Fatal(err)
		}
		ref := w.handOff(t, whdInv, "whd0001")
		for range 6 {
			w.boot(t)
			w.rounds(t, 1)
		}
		w.mustBe(t, whdInv, "ESCALATING", 0)
		whdArrived(t, d, 0)
		if w.alert(t, ref) != "UNKNOWN" || w.events(t, "OPS_ALERT_RAISED") != 1 || w.trust.n != 1 || w.events(t, "GRANT_SPENT") != 1 {
			t.Errorf("status %q, %d alerts, %d grants asked, %d spent; want UNKNOWN and one of each", w.alert(t, ref), w.events(t, "OPS_ALERT_RAISED"), w.trust.n, w.events(t, "GRANT_SPENT"))
		}
	})
}

// Every way a send is stopped before it leaves. The destination never hears of it, and the handoff keeps its place in the console.
func TestWhatStopsADeliverySendsNothing(t *testing.T) {
	independent := contracts.ConnectorQualificationRecordV1MissingGuaranteesItem("NO_INDEPENDENT_VERIFICATION")
	for name, tc := range map[string]struct {
		prepare func(*testing.T, *whdWorld)
		status  string
	}{
		"no qualification":                      {func(*testing.T, *whdWorld) {}, "FAILED"},
		"a qualification that expired":          {func(t *testing.T, w *whdWorld) { w.qualify(t, whdConnector, true, -time.Minute) }, "FAILED"},
		"a failed safety check":                 {func(t *testing.T, w *whdWorld) { w.qualify(t, whdConnector, false, time.Hour) }, "FAILED"},
		"no independent read-back":              {func(t *testing.T, w *whdWorld) { w.qualify(t, whdConnector, true, time.Hour, independent) }, "FAILED"},
		"another connector's qualification":     {func(t *testing.T, w *whdWorld) { w.qualify(t, "synthetic_other", true, time.Hour) }, "FAILED"},
		"Trust stops for the kill switch":       {func(t *testing.T, w *whdWorld) { w.qualify(t, whdConnector, true, time.Hour); w.trust.stopped = true }, "HELD_SENDING_STOPPED"},
		"the delivery's own mode set to SHADOW": {func(t *testing.T, w *whdWorld) { w.qualify(t, whdConnector, true, time.Hour); w.mode(t, 1, "SHADOW") }, "FAILED"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			page := &whdPage{}
			w := newWhdWorld(t, page.loader())
			tc.prepare(t, w)
			ref := w.handOff(t, whdInv, "whd0001")
			w.rounds(t, 5)
			whdArrived(t, page, 0)
			w.mustBe(t, whdInv, "ESCALATING", 0)
			if got := w.alert(t, ref); got != tc.status {
				t.Errorf("status %q; want %q", got, tc.status)
			}
			if tc.status == "HELD_SENDING_STOPPED" { // clearing the switch sends nothing by itself
				w.trust.stopped = false
				w.rounds(t, 3)
				whdArrived(t, page, 0)
			}
		})
	}
}

// The kill switch set after the grant was issued stops the send at Execution's own gate (E6). The console item stays, and clearing the switch sends nothing: the grant is void and a held send needs a
// fresh decision (A1852).
func TestTheKillSwitchStopsAGrantedSendAndClearingItSendsNothing(t *testing.T) {
	page := &whdPage{}
	w := newWhdWorld(t, page.loader())
	w.qualify(t, whdConnector, true, time.Hour)
	ref := w.handOff(t, whdInv, "whd0001")
	kill := func(on bool) {
		if _, err := w.admin.Exec(endCtx(t), `UPDATE tenant SET kill_switch = $2 WHERE tenant_id = $1`, endTenant, on); err != nil {
			t.Fatal(err)
		}
	}
	by, once := *w.arrivals.Couriers.by.Load(), sync.Once{}
	by[endTenant].Execution = whdBefore{Execution: by[endTenant].Execution, do: func() { once.Do(func() { kill(true) }) }}
	w.rounds(t, 3)
	if w.alert(t, ref) != "HELD_SENDING_STOPPED" || w.events(t, "GRANT_VOIDED") != 1 {
		t.Errorf("status %q, %d voided; want HELD_SENDING_STOPPED and one", w.alert(t, ref), w.events(t, "GRANT_VOIDED"))
	}
	kill(false)
	w.rounds(t, 3)
	w.boot(t)
	w.rounds(t, 3)
	whdArrived(t, page, 0)
	w.mustBe(t, whdInv, "ESCALATING", 0)
	if w.trust.n != 1 || w.events(t, "GRANT_SPENT") != 0 || w.events(t, "OPS_ALERT_RAISED") != 1 {
		t.Errorf("%d grants asked, %d spent, %d alerts; want one, none and one", w.trust.n, w.events(t, "GRANT_SPENT"), w.events(t, "OPS_ALERT_RAISED"))
	}
}

// A connector of the same name that belongs to another tenant is not this tenant's (INV-12): nothing is sent through it.
func TestAHandoffNeverGoesThroughAnotherTenantsConnector(t *testing.T) {
	page := &whdPage{}
	w := newWhdWorld(t, func(_ func(string) string, clk clock.Clock) (*handoffconn.Registry, []string, error) {
		r, err := handoffconn.New(whdTargetsOf("ten_bb", "page", json.RawMessage(`{}`)), map[string]handoffconn.Builder{"page": page.build}, clk)
		return r, nil, err
	})
	w.qualify(t, whdConnector, true, time.Hour)
	ref := w.handOff(t, whdInv, "whd0001")
	w.rounds(t, 4)
	whdArrived(t, page, 0)
	w.mustBe(t, whdInv, "ESCALATING", 0)
	if w.alert(t, ref) != "FAILED" || w.events(t, "GRANT_SPENT") != 0 {
		t.Errorf("status %q, %d spent; want FAILED and none", w.alert(t, ref), w.events(t, "GRANT_SPENT"))
	}
}

// The tenant's choice is read again between the grant and the send: a change made in that moment stops the send (A1867). Execution refuses the plan on every round, which the sweep reports, until the
// grant expires; then the delivery ends FAILED and says so once.
func TestAChoiceChangedBetweenTheGrantAndTheSendSendsNothing(t *testing.T) {
	page := &whdPage{}
	w := newWhdWorld(t, page.loader())
	w.trust.life = 2 * time.Second
	w.qualify(t, whdConnector, true, time.Hour)
	ref := w.handOff(t, whdInv, "whd0001")
	by, once := *w.arrivals.Couriers.by.Load(), sync.Once{}
	by[endTenant].Execution = whdBefore{Execution: by[endTenant].Execution, do: func() {
		once.Do(func() { w.version = setHandoff(t, w.adm, w.rec, endTenant, endCorrelation, w.version, toConsole) })
	}}
	if err := w.arrivals.SweepDue(endCtx(t), endTenant, 10); !errors.Is(err, errPlanRefused) {
		t.Fatalf("the first round = %v; want the plan refused", err)
	}
	for end := (clock.System{}).Now().Add(20 * time.Second); w.alert(t, ref) == "" && (clock.System{}).Now().Before(end); time.Sleep(200 * time.Millisecond) {
		_ = w.arrivals.SweepDue(endCtx(t), endTenant, 10) // refused until the grant expires, asserted above
	}
	whdArrived(t, page, 0)
	w.mustBe(t, whdInv, "ESCALATING", 0)
	if w.alert(t, ref) != "FAILED" || w.trust.n != 1 || w.events(t, "GRANT_VOIDED") != 1 || w.events(t, "GRANT_SPENT") != 0 {
		t.Errorf("status %q, %d asked, %d voided, %d spent; want FAILED, one, one and none", w.alert(t, ref), w.trust.n, w.events(t, "GRANT_VOIDED"), w.events(t, "GRANT_SPENT"))
	}
}

func TestAMessageHoldsReferencesAndCodesAndNothingElse(t *testing.T) {
	whdEach(t, func(t *testing.T, w *whdWorld, d whdDestination) {
		w.qualify(t, whdConnector, true, time.Hour)
		w.handOff(t, whdInv, "whd0001")
		w.rounds(t, 5)
		msg := whdArrived(t, d, 1)[0]
		for _, no := range []string{"txnsynth1", "usr_01", "SYNTHETIC desk", "<!", "@channel", "@here", "@everyone", endTenant} {
			if strings.Contains(msg, no) {
				t.Errorf("the message holds %q: %s", no, msg)
			}
		}
	})
}

// whdBefore does something just before the first grant is executed.
type whdBefore struct {
	Execution interface {
		Execute(context.Context, string, string) error
		RecoverGrant(context.Context, string, string) error
	}
	do func()
}

func (b whdBefore) Execute(ctx context.Context, tenant, grant string) error {
	b.do()
	return b.Execution.Execute(ctx, tenant, grant)
}
func (b whdBefore) RecoverGrant(ctx context.Context, tenant, grant string) error {
	return b.Execution.RecoverGrant(ctx, tenant, grant)
}

// whdPage is a third kind of destination, registered here and nowhere else (A1900): a page in memory, which outlives the connectors that write on it. SYNTHETIC.
type whdPage struct {
	mu           sync.Mutex
	lines        []whdLine
	lose, vanish string
}

type whdLine struct{ subject, key, digest, text string }

func (p *whdPage) LoseReply(h string) error { p.lose = h; return nil }
func (p *whdPage) Vanish(h string) error    { p.vanish = h; return nil }
func (p *whdPage) Arrived() (out []string, err error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, l := range p.lines {
		out = append(out, l.subject+" "+l.text)
	}
	return out, nil
}

func (p *whdPage) loader() HandoffConnectors {
	return func(_ func(string) string, clk clock.Clock) (*handoffconn.Registry, []string, error) {
		r, err := handoffconn.New(whdTargets("page", json.RawMessage(`{}`)), map[string]handoffconn.Builder{"page": p.build}, clk)
		return r, nil, err
	}
}

func (p *whdPage) build(_ json.RawMessage, tenant contracts.CommonV1TenantId, clk clock.Clock) (connectorsdk.Connector, error) {
	plan := func(contracts.ActionConnectorV1ApplyRequest) (map[string]json.RawMessage, string) { return nil, "" }
	return connectorsdk.New(connectorsdk.Config{Tenant: tenant, Expect: connectorsdk.Identity{System: "page", Tenant: "one"}, Clock: clk,
		Commands: map[string]connectorsdk.Command{"deliver_handoff": {Plan: plan}}, Description: contracts.ActionConnectorV1DescribeResponse{SchemaVersion: "1.0", Operation: "describe", Kind: "response",
			Commands:               []contracts.ActionConnectorV1DescribeResponseCommandsItem{{Command: "deliver_handoff", DedupScope: "NONE", PerOriginalRule: "NONE"}},
			InFlightHorizonSeconds: 1, StatusRead: contracts.ActionConnectorV1DescribeResponseStatusRead{Consistency: "READ_YOUR_WRITES"},
			OtherWriters: []contracts.ActionConnectorV1DescribeResponseOtherWritersItem{}, Finality: []contracts.ActionConnectorV1DescribeResponseFinalityItem{{State: "WRITTEN", Finality: "REVOCABLE"}},
			TimeSemantics: contracts.ActionConnectorV1DescribeResponseTimeSemantics{Zone: "Etc/UTC", Clock: "SYNTHETIC"}}}, whdPen{p})
}

type whdPen struct{ p *whdPage }

func (w whdPen) Identity(context.Context) (connectorsdk.Identity, error) {
	return connectorsdk.Identity{System: "page", Tenant: "one"}, nil
}

func (w whdPen) Read(_ context.Context, subject string) (connectorsdk.Snapshot, error) {
	w.p.mu.Lock()
	defer w.p.mu.Unlock()
	s := connectorsdk.Snapshot{Version: "empty"}
	for _, l := range w.p.lines {
		if l.subject == subject {
			s.Version = "written"
			s.Effects = append(s.Effects, connectorsdk.Observed{Key: l.key, PayloadDigest: l.digest, Effect: contracts.ActionConnectorV1Effect{EffectRef: "line-1", Command: "deliver_handoff", AppliedAt: "2026-12-24T09:00:00Z"}})
		}
	}
	return s, nil
}

// Write appends whatever it is given: this destination removes no duplicate, so a second send would show.
func (w whdPen) Write(_ context.Context, r connectorsdk.Write) connectorsdk.Wire {
	w.p.mu.Lock()
	defer w.p.mu.Unlock()
	if w.p.vanish != "" && strings.HasSuffix(r.Subject, w.p.vanish) {
		return connectorsdk.Wire{Status: 200}
	}
	w.p.lines = append(w.p.lines, whdLine{r.Subject, r.Key, r.Digest, r.Command})
	if w.p.lose != "" && strings.HasSuffix(r.Subject, w.p.lose) {
		return connectorsdk.Wire{Err: errors.New("the reply was lost")}
	}
	return connectorsdk.Wire{Status: 200}
}
