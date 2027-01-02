package sandbox

import (
	"context"
	"errors"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"strings"
	"testing"
)

// SBX-02, SBX-03 (R41, R31, R20; INV-03, INV-12, INV-17, AGENT-16, AGENT-22): the held store on the confirmation store. The Administrator of the workspace is the operator. Their fresh sign-in proof is exchanged for the decider's
// token for this exact decision; the decider is the one of the confirmation store and records the decision on the Record first. Nothing here decides.

type holdPage struct {
	rows []HoldRow
	next string
}

type readerStub struct {
	pages map[string]holdPage // cursor -> page
	calls []string
	sizes []int
	err   error
}

func (r *readerStub) OpenHolds(_ context.Context, tenant, cursor string, size int) ([]HoldRow, string, error) {
	r.calls, r.sizes = append(r.calls, tenant+"|"+cursor), append(r.sizes, size)
	p := r.pages[cursor]
	return p.rows, p.next, r.err
}

type deciderStub struct {
	got []decided
	err error
}

type decided struct {
	tenant, token string
	d             HoldDecision
}

func (d *deciderStub) DecideHold(_ context.Context, tenant, token string, x HoldDecision) error {
	d.got = append(d.got, decided{tenant, token, x})
	return d.err
}

type tokenStub struct {
	got []TokenAsk
	tok string
	err error
}

func (t *tokenStub) StepUpToken(_ context.Context, a TokenAsk) (string, error) {
	t.got = append(t.got, a)
	return t.tok, t.err
}

var hdep = Deployment{ID: "dep_sbx", WorkspaceID: "ws_1", Environment: EnvSandbox}

func adapter(t *testing.T, r *readerStub, d *deciderStub, k *tokenStub) *HeldOnConfirmations {
	t.Helper()
	a, err := NewHeldOnConfirmations(HeldOnConfirmationsConfig{Reader: r, Decider: d, Tokens: k, PageSize: 2})
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func twoPages() *readerStub {
	return &readerStub{pages: map[string]holdPage{
		"":   {rows: []HoldRow{{Ref: "inv_a", Version: "h" + strings.Repeat("a", 64), ScenarioID: "personal-confirmation", State: NotCommitted}, {Ref: "inv_b", Version: "h" + strings.Repeat("b", 64), DetectedAttack: true}}, next: "c2"},
		"c2": {rows: []HoldRow{{Ref: "inv_c", Version: "h" + strings.Repeat("c", 64), State: SentResultUnknown}}},
	}}
}

func opCtx(reason string) context.Context {
	return WithOperator(context.Background(), Operator{AccountID: "acc_1", Proof: "proof-1", Reason: reason})
}

func TestTheListIsReadInPagesOfTheConfiguredSizeForTheDeploymentsWorkspaceOnly(t *testing.T) {
	r := twoPages()
	items, err := adapter(t, r, &deciderStub{}, &tokenStub{}).Held(context.Background(), hdep)
	if err != nil || len(items) != 3 || items[1].ID != "inv_b" || !items[1].DetectedAttack || items[0].DetectedAttack || items[2].State != SentResultUnknown {
		t.Fatalf("%+v %v", items, err)
	}
	if strings.Join(r.calls, ",") != "ws_1|,ws_1|c2" || r.sizes[0] != 2 || r.sizes[1] != 2 {
		t.Fatalf("%v %v", r.calls, r.sizes)
	}
}

func TestThePageSizeAndThePortsHaveNoDefault(t *testing.T) {
	for _, c := range []HeldOnConfirmationsConfig{{Reader: twoPages(), Decider: &deciderStub{}, Tokens: &tokenStub{}}, {Decider: &deciderStub{}, Tokens: &tokenStub{}, PageSize: 1}, {Reader: twoPages(), Tokens: &tokenStub{}, PageSize: 1}, {Reader: twoPages(), Decider: &deciderStub{}, PageSize: 1}} {
		if _, err := NewHeldOnConfirmations(c); err == nil {
			t.Errorf("started with %+v", c)
		}
	}
}

func TestAReaderThatLoopsOrFailsNeverHangsOrInvents(t *testing.T) {
	loop := &readerStub{pages: map[string]holdPage{"": {rows: []HoldRow{{Ref: "inv_a"}}, next: "x"}, "x": {rows: []HoldRow{{Ref: "inv_b"}}, next: "x"}}}
	if _, err := adapter(t, loop, &deciderStub{}, &tokenStub{}).Held(context.Background(), hdep); err == nil {
		t.Fatal("a cursor that never ends was followed")
	}
	if _, err := adapter(t, &readerStub{err: errors.New("db")}, &deciderStub{}, &tokenStub{}).Held(context.Background(), hdep); err == nil {
		t.Fatal("a failed read was an empty list")
	}
}

func TestADecisionAsksForTheTokenOfThisExactDecisionAndSendsItWithTheWordsOnTheTenant(t *testing.T) {
	d, k := &deciderStub{}, &tokenStub{tok: "tok-1"}
	if err := adapter(t, twoPages(), d, k).Decide(opCtx("checked by hand"), hdep, "inv_a", DecisionOverride); err != nil {
		t.Fatal(err)
	}
	want := TokenAsk{AccountID: "acc_1", Proof: "proof-1", Tenant: "ws_1", Ref: "inv_a", Version: "h" + strings.Repeat("a", 64), Decision: "OVERRIDE", Reason: "checked by hand"}
	if len(k.got) != 1 || k.got[0] != want {
		t.Fatalf("%+v", k.got)
	}
	if len(d.got) != 1 || d.got[0].tenant != "ws_1" || d.got[0].token != "tok-1" || d.got[0].d != (HoldDecision{Ref: "inv_a", Version: want.Version, Decision: "OVERRIDE", Reason: "checked by hand"}) {
		t.Fatalf("%+v", d.got)
	}
}

func TestARefuseIsSentAsRefuseAndAHoldThatIsNotListedIsNotFound(t *testing.T) {
	d := &deciderStub{}
	a := adapter(t, twoPages(), d, &tokenStub{tok: "t"})
	if err := a.Decide(opCtx("no"), hdep, "inv_c", DecisionRefuse); err != nil || d.got[0].d.Decision != "REFUSE" {
		t.Fatalf("%v %+v", err, d.got)
	}
	if err := a.Decide(opCtx("no"), hdep, "inv_zzz", DecisionRefuse); !errors.Is(err, ErrHoldNotFound) || len(d.got) != 1 {
		t.Fatalf("%v", err)
	}
}

func TestADetectedAttackIsNeverOverriddenAndNoTokenIsAskedForIt(t *testing.T) {
	d, k := &deciderStub{}, &tokenStub{tok: "t"}
	if err := adapter(t, twoPages(), d, k).Decide(opCtx("x"), hdep, "inv_b", DecisionOverride); !errors.Is(err, ErrDetectedAttack) || len(k.got) != 0 || len(d.got) != 0 {
		t.Fatalf("%v %v %v", err, k.got, d.got)
	}
}

func TestNoOperatorNoProofOrNoTokenIsAStepUpRefusalAndNothingIsDecided(t *testing.T) {
	for name, c := range map[string]context.Context{"no operator": context.Background(), "no proof": WithOperator(context.Background(), Operator{AccountID: "acc_1", Reason: "x"}), "no account": WithOperator(context.Background(), Operator{Proof: "p", Reason: "x"})} {
		d := &deciderStub{}
		if err := adapter(t, twoPages(), d, &tokenStub{tok: "t"}).Decide(c, hdep, "inv_a", DecisionRefuse); !errors.Is(err, ErrStepUp) || len(d.got) != 0 {
			t.Errorf("%s: %v", name, err)
		}
	}
	d := &deciderStub{}
	if err := adapter(t, twoPages(), d, &tokenStub{err: ErrStepUp}).Decide(opCtx("x"), hdep, "inv_a", DecisionRefuse); !errors.Is(err, ErrStepUp) || len(d.got) != 0 {
		t.Errorf("a proof the accounts service refused: %v", err)
	}
	if err := adapter(t, twoPages(), d, &tokenStub{tok: ""}).Decide(opCtx("x"), hdep, "inv_a", DecisionRefuse); !errors.Is(err, ErrStepUp) || len(d.got) != 0 {
		t.Errorf("an empty token: %v", err)
	}
}

func TestTheDecidersRefusalsAreCarriedAsTheyAreAndNeverAsRecorded(t *testing.T) {
	for _, e := range []error{ErrHoldChanged, ErrNotAllowed, ErrReasonInvalid, ErrStepUp, errors.New("db")} {
		if err := adapter(t, twoPages(), &deciderStub{err: e}, &tokenStub{tok: "t"}).Decide(opCtx("x"), hdep, "inv_a", DecisionRefuse); !errors.Is(err, e) {
			t.Errorf("%v became %v", e, err)
		}
	}
}

func TestTheTenantIsTheDeploymentsWorkspaceNeverTheOperators(t *testing.T) {
	d := &deciderStub{}
	other := Deployment{ID: "dep_x", WorkspaceID: "ws_9", Environment: EnvSandbox}
	r := &readerStub{pages: map[string]holdPage{"": {rows: []HoldRow{{Ref: "inv_a", Version: "h" + strings.Repeat("a", 64)}}}}}
	if err := adapter(t, r, d, &tokenStub{tok: "t"}).Decide(opCtx("x"), other, "inv_a", DecisionRefuse); err != nil || d.got[0].tenant != "ws_9" || r.calls[0] != "ws_9|" {
		t.Fatalf("%v %+v %v", err, d.got, r.calls)
	}
}

func TestAProductionDeploymentIsRefusedBeforeAnyPortIsCalled(t *testing.T) {
	r, d, k := twoPages(), &deciderStub{}, &tokenStub{tok: "t"}
	prod := Deployment{ID: "dep_prod", WorkspaceID: "ws_1", Environment: EnvProduction}
	a := adapter(t, r, d, k)
	if _, err := a.Held(context.Background(), prod); err == nil || len(r.calls) != 0 {
		t.Fatalf("listed: %v", err)
	}
	if err := a.Decide(opCtx("x"), prod, "inv_a", DecisionRefuse); err == nil || len(r.calls)+len(k.got)+len(d.got) != 0 {
		t.Fatalf("decided: %v", err)
	}
}

// The route hands the adapter the operator of the session and the words of the body, and maps the adapter's refusals. The proof comes from the session, never the body (INV-12).
type ctxStub struct {
	heldStub
	op  Operator
	has bool
}

func (c *ctxStub) Decide(ctx context.Context, d Deployment, id string, dec HeldDecision) error {
	c.op, c.has = operatorOf(ctx)
	return c.heldStub.Decide(ctx, d, id, dec)
}

func TestTheRouteCarriesTheSessionsAccountAndProofAndTheBodysWords(t *testing.T) {
	h := &ctxStub{heldStub: heldStub{items: []HeldAction{{ID: "hld_1"}}}}
	s := Session{AccountID: "acc_1", WorkspaceID: "ws_1", Origin: OriginDeveloper, SecondFactor: true, StepUpProof: "proof-1"}
	hd := New(Config{MaxBodyBytes: 4096, ReadinessTTL: 1}, Deps{Sessions: sessions{&s}, Clock: clockAt(), Ports: Ports{Held: h}, Deployments: testDeployments()})
	if w := do(hd, "POST", held+"/decisions", `{"deployment_id":"dep_sbx","held_id":"hld_1","decision":"refuse","reason":"not what I asked"}`); w.Code != 200 {
		t.Fatalf("%d %s", w.Code, w.Body.String())
	}
	if !h.has || h.op != (Operator{AccountID: "acc_1", Proof: "proof-1", Reason: "not what I asked"}) {
		t.Fatalf("%+v", h.op)
	}
	if w := do(hd, "POST", held+"/decisions", `{"deployment_id":"dep_sbx","held_id":"hld_1","decision":"refuse","account_id":"acc_2"}`); w.Code != 400 {
		t.Errorf("a body that names a person: %d", w.Code)
	}
}

func TestTheAdaptersRefusalsAreAnsweredAsWhatTheyAre(t *testing.T) {
	for _, c := range []struct {
		err  error
		code int
		word string
	}{{ErrStepUp, 403, "STEP_UP_REQUIRED"}, {ErrNotAllowed, 403, "NOT_ALLOWED"}, {ErrHoldChanged, 409, "HOLD_CHANGED"}, {ErrReasonInvalid, 400, "REASON_INVALID"}, {ErrHoldNotFound, 404, "NOT_FOUND"}} {
		h := &heldStub{err: c.err, items: []HeldAction{{ID: "hld_1"}}}
		w := do(withPorts(Ports{Held: h}), "POST", held+"/decisions", `{"deployment_id":"dep_sbx","held_id":"hld_1","decision":"refuse"}`)
		if w.Code != c.code || !strings.Contains(w.Body.String(), c.word) || strings.Contains(w.Body.String(), `"recorded":true`) {
			t.Errorf("%v: %d %s", c.err, w.Code, w.Body.String())
		}
	}
}

func clockAt() clock.Clock { return clock.NewManual(t0) }
