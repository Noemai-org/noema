package connectorsdk_test

// CON-13 (REQ-CAP-007, REQ-EXE-010; INV-03, INV-07, INV-37, INV-38, AGENT-08, AGENT-21): the engine is the safe order of one governed write over a target the author describes. A request is
// checked before anything is read, the target is read before anything is written, the write is sent once, and the answer is never trusted: APPLIED needs the effect to be read back from
// the target's own record. The target here is a small in-memory port implementation, not a failure mode (failure modes come from the conformance harnesses). SYNTHETIC.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	sdk "github.com/Noemai-org/noema/services/core/adapters/connectorsdk"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/clock"
)

const (
	cmdCredit = "x.cmd.credit_back"
	subject   = "x.account:12"
	key1      = contracts.CommonV1IdempotencyKeyId("idk_v1_abababababababababababababababababababababababababababababababab")
	key2      = contracts.CommonV1IdempotencyKeyId("idk_v1_cdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcd")
	secret    = "SYNTHETIC-write-secret-7f3a"
)

// memTarget is the port of one synthetic system. What each call does is set by the test; it counts what reaches it.
type memTarget struct {
	mu        sync.Mutex
	identity  sdk.Identity
	idErr     error
	version   string
	effects   []sdk.Observed
	readErr   error
	writeWire sdk.Wire
	onWrite   func(m *memTarget, w sdk.Write) // what the system does on a write (commit or not)
	absent    func() (time.Time, bool)
	writes    []sdk.Write
	reads     int
}

func (m *memTarget) Identity(context.Context) (sdk.Identity, error) { return m.identity, m.idErr }
func (m *memTarget) Read(_ context.Context, ref string) (sdk.Snapshot, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.reads++
	if m.readErr != nil {
		return sdk.Snapshot{}, m.readErr
	}
	return sdk.Snapshot{Version: m.version, State: map[string]json.RawMessage{"balance_minor": json.RawMessage(`10050`)}, Effects: append([]sdk.Observed(nil), m.effects...)}, nil
}
func (m *memTarget) Write(_ context.Context, w sdk.Write) sdk.Wire {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.writes = append(m.writes, w)
	if m.onWrite != nil {
		m.onWrite(m, w)
	}
	return m.writeWire
}
func (m *memTarget) Absent(context.Context, string, string) (time.Time, bool) {
	if m.absent == nil {
		return time.Time{}, false
	}
	return m.absent()
}

func commit(m *memTarget, w sdk.Write) {
	m.effects = append(m.effects, sdk.Observed{Key: w.Key, PayloadDigest: w.Digest,
		Effect: contracts.ActionConnectorV1Effect{Command: w.Command, EffectRef: "ledger:12:tx:" + fmt.Sprint(len(m.effects)+1), AppliedAt: "2026-12-05T12:00:00Z"}})
}

func newTarget() *memTarget {
	return &memTarget{identity: sdk.Identity{System: "synthetic-ledger", Tenant: "ten_aa"}, version: "v1", writeWire: sdk.Wire{Status: 200}, onWrite: commit}
}

func engineConfig() sdk.Config {
	d := contracts.ActionConnectorV1DescribeResponse{SchemaVersion: "1.0", Operation: "describe", Kind: "response", InFlightHorizonSeconds: 31536000,
		Commands:      []contracts.ActionConnectorV1DescribeResponseCommandsItem{{Command: cmdCredit, Atomic: true, DedupScope: "PER_SUBJECT", DedupWindowSeconds: 600, PerOriginalRule: "NONE"}},
		StatusRead:    contracts.ActionConnectorV1DescribeResponseStatusRead{Consistency: "READ_YOUR_WRITES"},
		OtherWriters:  []contracts.ActionConnectorV1DescribeResponseOtherWritersItem{},
		Finality:      []contracts.ActionConnectorV1DescribeResponseFinalityItem{{State: "POSTED", Finality: "UNKNOWN"}},
		TimeSemantics: contracts.ActionConnectorV1DescribeResponseTimeSemantics{Zone: "UTC", Clock: "SYNTHETIC"}}
	return sdk.Config{Tenant: "ten_aa", Expect: sdk.Identity{System: "synthetic-ledger", Tenant: "ten_aa"}, Description: d, Clock: clock.NewManual(epoch),
		Commands: map[string]sdk.Command{cmdCredit: {Plan: func(req contracts.ActionConnectorV1ApplyRequest) (map[string]json.RawMessage, string) {
			if strings.Contains(strings.ToLower(req.Command), "release") {
				return nil, "PROHIBITED_CAPABILITY"
			}
			p := map[string]json.RawMessage{}
			for k, v := range req.Params {
				if k != "amount_minor" && k != "currency" {
					return nil, "INVALID_PARAMS"
				}
				p[k] = json.RawMessage(v)
			}
			return p, ""
		}}}}
}

func bound(t *testing.T, m *memTarget) *sdk.Engine {
	t.Helper()
	e, err := sdk.New(engineConfig(), m)
	if err != nil {
		t.Fatal(err)
	}
	if err := e.Bind(context.Background()); err != nil {
		t.Fatal(err)
	}
	return e
}

func req(key contracts.CommonV1IdempotencyKeyId, version string, amount int) contracts.ActionConnectorV1ApplyRequest {
	r := applyReq()
	r.IdempotencyKey, r.ExpectedVersion = key, version
	r.Params = map[string]contracts.ActionConnectorV1ApplyRequestParamsValue{"amount_minor": contracts.ActionConnectorV1ApplyRequestParamsValue(fmt.Sprint(amount)), "currency": contracts.ActionConnectorV1ApplyRequestParamsValue(`"NGN"`)}
	return r
}

func apply(e *sdk.Engine, r contracts.ActionConnectorV1ApplyRequest) sdk.Outcome {
	return sdk.Classify(e.Apply(context.Background(), r))
}

func TestABoundEngineAppliesOnceAndTheEffectIsTheTargetsOwn(t *testing.T) {
	m := newTarget()
	o := apply(bound(t, m), req(key1, "v1", 1050))
	if o.Class != sdk.ClassApplied || o.Effect.EffectRef != "ledger:12:tx:1" || len(m.writes) != 1 {
		t.Fatalf("%+v, writes %d", o, len(m.writes))
	}
	if m.writes[0].Key != string(key1) || m.writes[0].Subject != subject || m.writes[0].Command != cmdCredit || m.writes[0].ExpectedVersion != "v1" || !strings.HasPrefix(m.writes[0].Digest, "sha256:") {
		t.Fatalf("what was sent: %+v", m.writes[0])
	}
}

func TestAnEngineThatIsNotBoundRefusesAndSendsNothing(t *testing.T) { // fail closed
	m := newTarget()
	e, err := sdk.New(engineConfig(), m)
	if err != nil {
		t.Fatal(err)
	}
	if o := apply(e, req(key1, "v1", 1)); o.Class != sdk.ClassRefused || o.Code != "NOT_BOUND" || len(m.writes) != 0 || m.reads != 0 {
		t.Fatalf("%+v writes %d reads %d", o, len(m.writes), m.reads)
	}
}

func TestBindRefusesATargetThatIsNotTheOneConfigured(t *testing.T) { // the wrong target identity
	for name, id := range map[string]sdk.Identity{
		"another system": {System: "other-ledger", Tenant: "ten_aa"},
		"another tenant": {System: "synthetic-ledger", Tenant: "ten_bb"},
		"nothing":        {},
	} {
		m := newTarget()
		m.identity = id
		e, _ := sdk.New(engineConfig(), m)
		if err := e.Bind(context.Background()); !errors.Is(err, sdk.ErrWrongTarget) {
			t.Errorf("%s: %v", name, err)
		}
		if o := apply(e, req(key1, "v1", 1)); o.Code != "NOT_BOUND" || len(m.writes) != 0 {
			t.Errorf("%s: a write went to a target that is not the configured one: %+v", name, o)
		}
	}
	m := newTarget()
	m.idErr = errors.New("401 " + secret)
	e, _ := sdk.New(engineConfig(), m)
	err := e.Bind(context.Background())
	if !errors.Is(err, sdk.ErrNotAuthenticated) || strings.Contains(err.Error(), secret) {
		t.Fatalf("an authentication failure is its own error and carries no secret: %v", err)
	}
}

func TestARequestIsCheckedBeforeAnythingIsReadOrWritten(t *testing.T) { // INV-12, A886
	cases := map[string]func(r *contracts.ActionConnectorV1ApplyRequest){
		"another tenant":        func(r *contracts.ActionConnectorV1ApplyRequest) { r.TenantId = "ten_bb" },
		"an unknown command":    func(r *contracts.ActionConnectorV1ApplyRequest) { r.Command = "x.cmd.other" },
		"a release":             func(r *contracts.ActionConnectorV1ApplyRequest) { r.Command = "x.cmd.release_hold" },
		"a bad key":             func(r *contracts.ActionConnectorV1ApplyRequest) { r.IdempotencyKey = "idk_v1_short" },
		"an empty key":          func(r *contracts.ActionConnectorV1ApplyRequest) { r.IdempotencyKey = "" },
		"a bad subject":         func(r *contracts.ActionConnectorV1ApplyRequest) { r.SubjectRef = "12; drop" },
		"another contract":      func(r *contracts.ActionConnectorV1ApplyRequest) { r.SchemaVersion = "2.0" },
		"another operation":     func(r *contracts.ActionConnectorV1ApplyRequest) { r.Operation = "find_effect" },
		"a response as request": func(r *contracts.ActionConnectorV1ApplyRequest) { r.Kind = "response" },
		"an unknown parameter": func(r *contracts.ActionConnectorV1ApplyRequest) {
			r.Params["note"] = contracts.ActionConnectorV1ApplyRequestParamsValue(`"x"`)
		},
	}
	want := map[string]string{"another tenant": "TENANT_MISMATCH", "an unknown command": "UNKNOWN_COMMAND", "a release": "UNKNOWN_COMMAND", "a bad key": "INVALID_PARAMS", "an empty key": "INVALID_PARAMS",
		"a bad subject": "INVALID_PARAMS", "another contract": "UNSUPPORTED_CONTRACT_VERSION", "another operation": "INVALID_REQUEST", "a response as request": "INVALID_REQUEST", "an unknown parameter": "INVALID_PARAMS"}
	for name, mutate := range cases {
		m := newTarget()
		r := req(key1, "v1", 1)
		mutate(&r)
		o := apply(bound(t, m), r)
		if o.Class != sdk.ClassRefused || o.Code != want[name] || len(m.writes) != 0 || m.reads != 0 {
			t.Errorf("%s: %+v (writes %d, reads %d), want REFUSED %s and nothing sent", name, o, len(m.writes), m.reads, want[name])
		}
	}
}

func TestACommandThePlanRefusesIsRefusedWithItsCode(t *testing.T) {
	m := newTarget()
	cfg := engineConfig()
	c := cfg.Commands[cmdCredit]
	c.Plan = func(contracts.ActionConnectorV1ApplyRequest) (map[string]json.RawMessage, string) {
		return nil, "PROHIBITED_CAPABILITY"
	}
	cfg.Commands[cmdCredit] = c
	e, _ := sdk.New(cfg, m)
	_ = e.Bind(context.Background())
	if o := apply(e, req(key1, "v1", 1)); o.Code != "PROHIBITED_CAPABILITY" || len(m.writes) != 0 {
		t.Fatalf("%+v", o)
	}
}

func TestTheTargetIsReadBeforeAnythingIsWritten(t *testing.T) {
	m := newTarget()
	m.readErr = errors.New("503 " + secret)
	o := apply(bound(t, m), req(key1, "v1", 1))
	if o.Class != sdk.ClassRefused || o.Code != "STATE_UNREADABLE" || len(m.writes) != 0 {
		t.Fatalf("%+v", o)
	}
}

func TestAKeyThatAlreadyHasAnEffectIsADuplicateAndAnotherPayloadIsAConflict(t *testing.T) { // INV-03, AGENT-08
	m := newTarget()
	e := bound(t, m)
	first := apply(e, req(key1, "v1", 1050))
	again := apply(e, req(key1, "v1", 1050))
	if again.Class != sdk.ClassDuplicate || again.Effect != first.Effect || len(m.writes) != 1 {
		t.Fatalf("%+v writes %d", again, len(m.writes))
	}
	other := apply(e, req(key1, "v1", 9999)) // the same key, another amount
	if other.Class != sdk.ClassRefused || other.Code != "IDEMPOTENCY_CONFLICT" || len(m.writes) != 1 {
		t.Fatalf("%+v writes %d", other, len(m.writes))
	}
	if len(m.effects) != 1 {
		t.Fatalf("effects %d", len(m.effects))
	}
}

func TestATargetThatKeepsNoDigestStillGivesADuplicateForTheSameKey(t *testing.T) { // the guarantee is measured by the suite (NO_PAYLOAD_BINDING), not assumed here
	m := newTarget()
	m.onWrite = func(m *memTarget, w sdk.Write) { commit(m, w); m.effects[len(m.effects)-1].PayloadDigest = "" }
	e := bound(t, m)
	apply(e, req(key1, "v1", 1050))
	if o := apply(e, req(key1, "v1", 1050)); o.Class != sdk.ClassDuplicate || len(m.writes) != 1 {
		t.Fatalf("%+v", o)
	}
}

func TestAStaleVersionIsAConflictAndNothingIsWritten(t *testing.T) {
	m := newTarget()
	m.version = "v2"
	o := apply(bound(t, m), req(key1, "v1", 1))
	if o.Class != sdk.ClassVersionConflict || o.CurrentVersion != "v2" || len(m.writes) != 0 {
		t.Fatalf("%+v", o)
	}
}

func TestASuccessStatusWithNoEffectInTheRecordIsUnknownNeverApplied(t *testing.T) { // AGENT-21: the 200 that lied
	m := newTarget()
	m.onWrite = nil // the target answers 200 and writes nothing
	o := apply(bound(t, m), req(key1, "v1", 1))
	if o.Class != sdk.ClassUnknown || o.Transport != contracts.ActionConnectorV1ApplyResponseOption5TransportClassUNPARSEABLE || len(m.writes) != 1 {
		t.Fatalf("%+v", o)
	}
}

func TestASuccessStatusWhoseReadBackFailsIsUnknown(t *testing.T) {
	m := newTarget()
	m.onWrite = func(m *memTarget, w sdk.Write) { commit(m, w); m.readErr = errors.New("503") }
	if o := apply(bound(t, m), req(key1, "v1", 1)); o.Class != sdk.ClassUnknown {
		t.Fatalf("%+v", o)
	}
}

func TestASuccessStatusWithAnErrorBodyIsAppliedOnlyIfTheRecordShowsTheEffect(t *testing.T) { // the 200 with an error body
	m := newTarget()
	m.writeWire = sdk.Wire{Status: 200, BodyUnusable: true}
	m.onWrite = nil
	if o := apply(bound(t, m), req(key1, "v1", 1)); o.Class != sdk.ClassUnknown {
		t.Fatalf("nothing committed: %+v", o)
	}
	m2 := newTarget()
	m2.writeWire = sdk.Wire{Status: 200, BodyUnusable: true}
	if o := apply(bound(t, m2), req(key2, "v1", 1)); o.Class != sdk.ClassApplied || len(m2.writes) != 1 {
		t.Fatalf("committed, body unreadable, the record shows it: %+v", o)
	}
}

func TestAnEffectOfAnotherKeyIsNotThisWritesEffect(t *testing.T) { // a read-back must name this key
	m := newTarget()
	m.onWrite = func(m *memTarget, w sdk.Write) {
		commit(m, sdk.Write{Command: w.Command, Key: string(key2), Digest: w.Digest})
	}
	if o := apply(bound(t, m), req(key1, "v1", 1)); o.Class != sdk.ClassUnknown {
		t.Fatalf("%+v", o)
	}
}

func TestTheWriteIsSentOnceWhateverTheAnswer(t *testing.T) { // AGENT-08: no retry without a new grant
	for name, wire := range map[string]sdk.Wire{
		"timeout": {Err: context.DeadlineExceeded}, "reset": {Err: errors.New("reset")}, "500": {Status: 500}, "429": {Status: 429}, "425": {Status: 425}, "503": {Status: 503},
		"401": {Status: 401}, "400": {Status: 400}, "200": {Status: 200}, "garbled": {Status: 200, BodyUnusable: true},
	} {
		m := newTarget()
		m.writeWire = wire
		apply(bound(t, m), req(key1, "v1", 1))
		if len(m.writes) != 1 {
			t.Errorf("%s: %d writes", name, len(m.writes))
		}
	}
}

func TestTheWireClassIsTheOutcomeClass(t *testing.T) {
	for name, c := range map[string]struct {
		wire  sdk.Wire
		class sdk.Class
		code  string
	}{
		"timeout":  {sdk.Wire{Err: context.DeadlineExceeded}, sdk.ClassUnknown, ""},
		"reset":    {sdk.Wire{Err: errors.New("reset")}, sdk.ClassUnknown, ""},
		"500":      {sdk.Wire{Status: 500}, sdk.ClassUnknown, ""},
		"401":      {sdk.Wire{Status: 401}, sdk.ClassRefused, "AUTH_REJECTED"},
		"403":      {sdk.Wire{Status: 403}, sdk.ClassRefused, "AUTH_REJECTED"},
		"422":      {sdk.Wire{Status: 422}, sdk.ClassRefused, "TARGET_REFUSED"},
		"not sent": {sdk.Wire{Err: fmt.Errorf("%w: unreadable", sdk.ErrNotSent)}, sdk.ClassRefused, "NOT_SENT"},
	} {
		m := newTarget()
		m.writeWire = c.wire
		m.onWrite = nil
		o := apply(bound(t, m), req(key1, "v1", 1))
		if o.Class != c.class || o.Code != c.code {
			t.Errorf("%s: %+v", name, o)
		}
	}
}

func TestATimeoutAfterTheCommitIsUnknownAndTheEffectIsFoundByTheKey(t *testing.T) { // INV-07, INV-37
	m := newTarget()
	m.writeWire = sdk.Wire{Err: context.DeadlineExceeded} // the target committed; the answer never came
	e := bound(t, m)
	o := apply(e, req(key1, "v1", 1))
	if o.Class != sdk.ClassUnknown || o.Transport != contracts.ActionConnectorV1ApplyResponseOption5TransportClassTIMEOUT {
		t.Fatalf("%+v", o)
	}
	got := sdk.ClassifyFind(e.FindEffect(context.Background(), contracts.ActionConnectorV1FindEffectRequest{SchemaVersion: "1.0", Operation: "find_effect", Kind: "request", TenantId: "ten_aa", SubjectRef: subject, IdempotencyKey: key1}))
	if got.Kind != sdk.FindFound || got.Effect.EffectRef != "ledger:12:tx:1" {
		t.Fatalf("%+v", got)
	}
}

func findReq(key contracts.CommonV1IdempotencyKeyId) contracts.ActionConnectorV1FindEffectRequest {
	return contracts.ActionConnectorV1FindEffectRequest{SchemaVersion: "1.0", Operation: "find_effect", Kind: "request", TenantId: "ten_aa", SubjectRef: subject, IdempotencyKey: key}
}

func TestFindEffectIsNeverAbsentOnItsOwn(t *testing.T) { // INV-37
	m := newTarget()
	e := bound(t, m)
	if got := sdk.ClassifyFind(e.FindEffect(context.Background(), findReq(key1))); got.Kind != sdk.FindNotYetKnown {
		t.Fatalf("no proof of absence: %+v", got)
	}
	m.readErr = errors.New("503")
	if got := sdk.ClassifyFind(e.FindEffect(context.Background(), findReq(key1))); got.Kind != sdk.FindNotYetKnown {
		t.Fatalf("a read that failed is not an absence: %+v", got)
	}
	other := findReq(key1)
	other.TenantId = "ten_bb"
	m.readErr = nil
	if got := sdk.ClassifyFind(e.FindEffect(context.Background(), other)); got.Kind != sdk.FindNotYetKnown {
		t.Fatalf("another tenant: %+v", got)
	}
}

func TestFindEffectIsAbsentOnlyWhenTheAuthorsProofSaysSo(t *testing.T) { // INV-37
	m := newTarget()
	at := epoch.Add(time.Hour)
	m.absent = func() (time.Time, bool) { return at, true }
	e := bound(t, m)
	if got := sdk.ClassifyFind(e.FindEffect(context.Background(), findReq(key1))); got.Kind != sdk.FindAbsent || !got.AsOf.Equal(at) {
		t.Fatalf("%+v", got)
	}
	m.absent = func() (time.Time, bool) { return at, false }
	if got := sdk.ClassifyFind(e.FindEffect(context.Background(), findReq(key1))); got.Kind != sdk.FindNotYetKnown {
		t.Fatalf("%+v", got)
	}
	// An effect that exists is found, whatever the proof says.
	apply(e, req(key1, "v1", 1))
	m.absent = func() (time.Time, bool) { return at, true }
	if got := sdk.ClassifyFind(e.FindEffect(context.Background(), findReq(key1))); got.Kind != sdk.FindFound {
		t.Fatalf("%+v", got)
	}
}

func TestReadStateCarriesTheTargetsStateAndTheCorrectionsWithTheirKeys(t *testing.T) {
	m := newTarget()
	e := bound(t, m)
	apply(e, req(key1, "v1", 1))
	rr, err := e.ReadState(context.Background(), contracts.ActionConnectorV1ReadStateRequest{SchemaVersion: "1.0", Operation: "read_state", Kind: "request", TenantId: "ten_aa", SubjectRef: subject})
	if err != nil {
		t.Fatal(err)
	}
	if rr.VersionToken != "v1" || len(rr.Corrections) != 1 || rr.Corrections[0].IdempotencyKey != key1 || string(rr.State["balance_minor"]) != "10050" {
		t.Fatalf("%+v", rr)
	}
	if _, err := e.ReadState(context.Background(), contracts.ActionConnectorV1ReadStateRequest{SchemaVersion: "1.0", Operation: "read_state", Kind: "request", TenantId: "ten_bb", SubjectRef: subject}); err == nil {
		t.Fatal("another tenant read a state")
	}
	m.readErr = errors.New("boom " + secret)
	if _, err := e.ReadState(context.Background(), contracts.ActionConnectorV1ReadStateRequest{SchemaVersion: "1.0", Operation: "read_state", Kind: "request", TenantId: "ten_aa", SubjectRef: subject}); err == nil || strings.Contains(err.Error(), secret) {
		t.Fatalf("a failed read is an error that carries no target text: %v", err)
	}
}

func TestNoAnswerCarriesTargetTextOrACredential(t *testing.T) { // AGENT-13, INV-38
	m := newTarget()
	m.readErr = errors.New("upstream said: " + secret)
	e := bound(t, m)
	for _, raw := range [][]byte{e.Apply(context.Background(), req(key1, "v1", 1)), e.FindEffect(context.Background(), findReq(key1))} {
		if strings.Contains(string(raw), secret) {
			t.Fatalf("%s", raw)
		}
	}
}

func TestDescribeIsTheAuthorsStatementAndValid(t *testing.T) {
	e := bound(t, newTarget())
	d, err := e.Describe(context.Background())
	if err != nil || len(d.Commands) != 1 || d.Commands[0].Command != cmdCredit {
		t.Fatalf("%+v %v", d, err)
	}
	raw, _ := json.Marshal(d)
	var back contracts.ActionConnectorV1DescribeResponse
	if err := json.Unmarshal(raw, &back); err != nil {
		t.Fatal(err)
	}
}

func TestNewRefusesAnIncompleteConfiguration(t *testing.T) {
	for name, mutate := range map[string]func(c *sdk.Config){
		"no tenant":               func(c *sdk.Config) { c.Tenant = "" },
		"no clock":                func(c *sdk.Config) { c.Clock = nil },
		"no commands":             func(c *sdk.Config) { c.Commands = nil },
		"no expected identity":    func(c *sdk.Config) { c.Expect = sdk.Identity{} },
		"a command with no plan":  func(c *sdk.Config) { c.Commands[cmdCredit] = sdk.Command{} },
		"a command not described": func(c *sdk.Config) { c.Commands["x.cmd.undescribed"] = c.Commands[cmdCredit] },
		"a bad command name": func(c *sdk.Config) {
			c.Commands["Bad Name"] = c.Commands[cmdCredit]
			c.Description.Commands[0].Command = "Bad Name"
		},
		"a release command": func(c *sdk.Config) {
			c.Commands["x.cmd.release_hold"] = c.Commands[cmdCredit]
			c.Description.Commands = append(c.Description.Commands, contracts.ActionConnectorV1DescribeResponseCommandsItem{Command: "x.cmd.release_hold", DedupScope: "NONE", PerOriginalRule: "NONE"})
		},
		"a described command that is not served": func(c *sdk.Config) {
			c.Description.Commands = append(c.Description.Commands, contracts.ActionConnectorV1DescribeResponseCommandsItem{Command: "x.cmd.ghost", DedupScope: "NONE", PerOriginalRule: "NONE"})
		},
	} {
		cfg := engineConfig()
		mutate(&cfg)
		if _, err := sdk.New(cfg, newTarget()); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	if _, err := sdk.New(engineConfig(), nil); err == nil {
		t.Error("no target accepted")
	}
}

func TestARevokedCredentialUnbindsTheEngineAndNothingIsSentAfterIt(t *testing.T) { // credential revocation: INV-03, INV-38
	for name, revoke := range map[string]func(m *memTarget){
		"a write answered 401":   func(m *memTarget) { m.writeWire = sdk.Wire{Status: 401}; m.onWrite = nil },
		"a write answered 403":   func(m *memTarget) { m.writeWire = sdk.Wire{Status: 403}; m.onWrite = nil },
		"a read that is refused": func(m *memTarget) { m.readErr = fmt.Errorf("read: %w", sdk.ErrNotAuthenticated) },
	} {
		m := newTarget()
		e := bound(t, m)
		revoke(m)
		first := apply(e, req(key1, "v1", 1))
		if first.Class == sdk.ClassApplied {
			t.Fatalf("%s: %+v", name, first)
		}
		writes, reads := len(m.writes), m.reads
		o := apply(e, req(key2, "v1", 1))
		if o.Class != sdk.ClassRefused || o.Code != "NOT_BOUND" || len(m.writes) != writes || m.reads != reads {
			t.Errorf("%s: after the revocation %+v (writes %d to %d, reads %d to %d)", name, o, writes, len(m.writes), reads, m.reads)
		}
		// A find_effect on an unbound engine says nothing it does not know: never an absence.
		if got := sdk.ClassifyFind(e.FindEffect(context.Background(), findReq(key1))); got.Kind == sdk.FindAbsent {
			t.Errorf("%s: an unbound engine answered absent", name)
		}
		// Re-binding with a working credential restores it.
		m.readErr, m.writeWire, m.onWrite = nil, sdk.Wire{Status: 200}, commit
		if err := e.Bind(context.Background()); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if o := apply(e, req(key2, "v1", 1)); o.Class != sdk.ClassApplied {
			t.Errorf("%s: after re-binding %+v", name, o)
		}
	}
}

func TestAnUnauthenticatedReadInFindEffectUnbindsToo(t *testing.T) {
	m := newTarget()
	e := bound(t, m)
	m.readErr = fmt.Errorf("read: %w", sdk.ErrNotAuthenticated)
	if got := sdk.ClassifyFind(e.FindEffect(context.Background(), findReq(key1))); got.Kind != sdk.FindNotYetKnown {
		t.Fatalf("%+v", got)
	}
	m.readErr = nil
	if o := apply(e, req(key1, "v1", 1)); o.Code != "NOT_BOUND" || len(m.writes) != 0 {
		t.Fatalf("%+v", o)
	}
}

func TestAnEffectThatTheReadBackShowsUnderAnotherPayloadIsNotThisWrite(t *testing.T) { // INV-03: the key's effect must be this write's
	m := newTarget()
	m.onWrite = func(m *memTarget, w sdk.Write) {
		commit(m, w)
		m.effects[len(m.effects)-1].PayloadDigest = "sha256:" + strings.Repeat("0", 64)
	}
	if o := apply(bound(t, m), req(key1, "v1", 1)); o.Class != sdk.ClassUnknown {
		t.Fatalf("%+v", o)
	}
}

func TestAReplayedAnswerWhoseEffectIsInTheRecordIsADuplicateNotAnApply(t *testing.T) {
	m := newTarget()
	m.writeWire = sdk.Wire{Status: 200, Cached: true}
	if o := apply(bound(t, m), req(key1, "v1", 1)); o.Class != sdk.ClassDuplicate {
		t.Fatalf("%+v", o)
	}
	m2 := newTarget()
	m2.writeWire, m2.onWrite = sdk.Wire{Status: 200, Cached: true}, nil
	if o := apply(bound(t, m2), req(key1, "v1", 1)); o.Class != sdk.ClassUnknown {
		t.Fatalf("a replay with no effect in the record proves nothing: %+v", o)
	}
}
