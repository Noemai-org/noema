package webhook_test

// CON-15 (REQ-EXE-010, REQ-OPS-006; INV-07, INV-37, INV-38; AGENT-07, AGENT-08, AGENT-13, AGENT-21; US-06; A1871 to A1873): the signed webhook against the simulator. SYNTHETIC.

import (
	"context"
	"encoding/json"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/adapters/webhook"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/connectorsdk"
)

const (
	key  = "idk_v1_ab12ab12ab12ab12ab12ab12ab12ab12ab12ab12ab12ab12ab12ab12ab12ab12"
	none = "none-seen"
)

var other = strings.Replace(key, "ab", "cd", 1)

func config(s *sim, base string, timeout time.Duration) webhook.Config {
	u, _ := url.Parse(base)
	return webhook.Config{Tenant: tenant, BaseURL: base + "/hook/v1", Host: u.Host, Synthetic: true, System: "synthetic-desk", Account: "desk-one", SigningSecretFile: s.file("HOOK_SECRET"),
		ReceiptSecretFile: s.file("RECEIPT_SECRET"), StatusTokenFile: s.file("STATUS_TOKEN"), Timeout: timeout, MaxAnswerBytes: 1 << 20, Clock: s.clk}
}

// declared is what the simulator's operator can declare: its replay window is 300 seconds and its status shows a delivery at once.
func declared(cfg webhook.Config) webhook.Config {
	cfg.Absence = &webhook.Absence{ReplayWindow: 300 * time.Second, SoleSender: true}
	return cfg
}

func bound(t *testing.T, cfg webhook.Config) *connectorsdk.Engine {
	t.Helper()
	e, err := webhook.New(cfg)
	if err == nil {
		err = e.Bind(context.Background())
	}
	if err != nil {
		t.Fatal(err)
	}
	return e
}

func fresh(t *testing.T) (*sim, *connectorsdk.Engine) {
	t.Helper()
	s := startSim(t)
	return s, bound(t, config(s, s.url, 5*time.Second))
}

func send(e *connectorsdk.Engine, req contracts.ActionConnectorV1ApplyRequest) connectorsdk.Outcome {
	return connectorsdk.Classify(e.Apply(context.Background(), req))
}

func find(e *connectorsdk.Engine, handoff, k string) connectorsdk.Find {
	return connectorsdk.ClassifyFind(e.FindEffect(context.Background(), contracts.ActionConnectorV1FindEffectRequest{SchemaVersion: "1.0", Operation: "find_effect", Kind: "request", TenantId: tenant,
		SubjectRef: contracts.CommonV1ResourceRef("noema.handoff:" + handoff), IdempotencyKey: contracts.CommonV1IdempotencyKeyId(k)}))
}

func version(t *testing.T, e *connectorsdk.Engine, handoff string) string {
	t.Helper()
	r, err := e.ReadState(context.Background(), contracts.ActionConnectorV1ReadStateRequest{SchemaVersion: "1.0", Operation: "read_state", Kind: "request", TenantId: tenant,
		SubjectRef: contracts.CommonV1ResourceRef("noema.handoff:" + handoff)})
	if err != nil {
		t.Fatal(err)
	}
	return r.VersionToken
}

func TestTheConformanceSuiteWithNoDeclaredAbsence(t *testing.T) {
	h := newHarness(t, "hook", "error_after_commit", func(s *sim, base string, timeout time.Duration) (*connectorsdk.Engine, error) {
		return webhook.New(config(s, base, timeout))
	})
	qualify(t, h, "webhook", []string{"NO_ATOMIC_APPLY", "NO_DEDUP_WINDOW", "NO_PER_ORIGINAL_RULE", "UNFENCED_OTHER_WRITERS", "NO_AUTHORITATIVE_ABSENCE", "FINALITY_UNKNOWN"})
}

func TestTheConformanceSuiteWithADeclaredAbsence(t *testing.T) {
	h := newHarness(t, "hook", "error_after_commit", func(s *sim, base string, timeout time.Duration) (*connectorsdk.Engine, error) {
		return webhook.New(declared(config(s, base, timeout)))
	})
	qualify(t, h, "webhook", []string{"NO_ATOMIC_APPLY", "NO_DEDUP_WINDOW", "NO_PER_ORIGINAL_RULE", "UNFENCED_OTHER_WRITERS"})
}

func TestADeliveryCarriesTheClosedSetAndNothingElse(t *testing.T) {
	s, e := fresh(t)
	o := send(e, request("hof_A1", key, version(t, e, "hof_A1")))
	v, _ := s.arrived()
	if o.Class != connectorsdk.ClassApplied || o.Effect.EffectRef != "rcp_000001" || o.Effect.AppliedAt != "2026-12-24T09:00:00Z" || len(v.Arrivals) != 1 {
		t.Fatalf("%+v %+v", o, v.Arrivals)
	}
	var got map[string]string
	if err := json.Unmarshal([]byte(v.Arrivals[0].Body), &got); err != nil {
		t.Fatal(err)
	}
	ref := got["delivery_reference"]
	delete(got, "delivery_reference")
	want := map[string]string{"type": "noema.handoff", "reference": "hof_A1", "decision_ref": "dec_SYN01", "reason": "EVIDENCE_CONFLICT", "unresolved": "record.state", "evidence_refs": "evd_01,evd_02", "target_ref": "x.record:****1234"}
	if len(got) != len(want) || !strings.HasPrefix(ref, "nhr1.hof_A1.") {
		t.Errorf("the body is %s", v.Arrivals[0].Body)
	}
	for name, value := range want {
		if got[name] != value {
			t.Errorf("%s is %q, want %q", name, got[name], value)
		}
	}
	if o := send(e, request("hof_A1", key, version(t, e, "hof_A1"))); o.Class != connectorsdk.ClassDuplicate || s.count() != 1 {
		t.Errorf("the same delivery again is %+v", o)
	}
}

// A lost reply, an error or a timeout after the commit, a missing or a wrong receipt, and a restart: the delivery is found in the status and there is never a second (US-06, A1872).
func TestWhatTheReceiverHoldsIsFoundAndNeverSentAgain(t *testing.T) {
	for name, c := range map[string]struct {
		kind   string
		params map[string]string
		first  connectorsdk.Class
	}{
		"a lost reply": {"commit_then_drop", nil, connectorsdk.ClassUnknown}, "a late reply": {"hold", map[string]string{"max_ms": "600"}, connectorsdk.ClassUnknown},
		"an error after the commit": {"error_after_commit", map[string]string{"code": "503"}, connectorsdk.ClassUnknown}, "a bare 200": {"bare_ok", map[string]string{"stored": "true"}, connectorsdk.ClassApplied},
		"a receipt of another secret": {"bad_receipt", map[string]string{"part": "signature"}, connectorsdk.ClassApplied}, "delivered twice": {"duplicate_delivery", nil, connectorsdk.ClassApplied},
	} {
		s := startSim(t)
		e := bound(t, config(s, s.url, 300*time.Millisecond))
		if err := s.arm("hook", c.kind, "hof_A1", 1, c.params); err != nil {
			t.Fatal(err)
		}
		if o := send(e, request("hof_A1", key, none)); o.Class != c.first {
			t.Errorf("%s: %+v", name, o)
		}
		for range 100 {
			if s.count() > 0 {
				break
			}
			time.Sleep(20 * time.Millisecond)
		}
		arrived := s.count()
		for who, c := range map[string]*connectorsdk.Engine{"the same process": e, "a restarted one": bound(t, config(s, s.url, 5*time.Second))} {
			if f := find(c, "hof_A1", key); f.Kind != connectorsdk.FindFound {
				t.Errorf("%s, %s: %+v", name, who, f)
			}
			if o := send(c, request("hof_A1", key, version(t, c, "hof_A1"))); o.Class != connectorsdk.ClassDuplicate {
				t.Errorf("%s, %s: a second send is %+v", name, who, o)
			}
			if o := send(c, request("hof_A1", other, version(t, c, "hof_A1"))); o.Class != connectorsdk.ClassRefused {
				t.Errorf("%s, %s: another key is %+v", name, who, o)
			}
		}
		if s.count() != arrived {
			t.Errorf("%s: %d deliveries became %d", name, arrived, s.count())
		}
	}
}

// Neither a bare 200 nor a receipt that verifies is a delivery when the status does not have it; nothing is sent again (AGENT-21).
func TestAnAcknowledgementWithoutTheStatusStaysUnknownAndIsNotResent(t *testing.T) {
	for kind, params := range map[string]map[string]string{"bare_ok": {"stored": "false"}, "lying_ack": nil, "status_lag": {"lag_seconds": "3600"}} {
		s, e := fresh(t)
		if err := s.arm("hook", kind, "hof_A1", 1, params); err != nil {
			t.Fatal(err)
		}
		for range 3 {
			if o := send(e, request("hof_A1", key, none)); o.Class != connectorsdk.ClassUnknown {
				t.Errorf("%s: %+v", kind, o)
			}
		}
		if f := find(e, "hof_A1", key); f.Kind != connectorsdk.FindNotYetKnown {
			t.Errorf("%s: %+v", kind, f)
		}
		if o := send(e, request("hof_A1", other, none)); o.Class != connectorsdk.ClassRefused {
			t.Errorf("%s: another key is %+v", kind, o)
		}
		if n := s.count(); n > 1 || (kind != "status_lag" && n != 0) {
			t.Errorf("%s: %d deliveries", kind, n)
		}
	}
}

// Absence is said only with a declaration, by the process that signed the delivery, after the replay window has passed on the receiver's clock (INV-37).
func TestAbsenceIsProvenOnlyAfterTheReplayWindowAndOnlyIfDeclared(t *testing.T) {
	s := startSim(t)
	e, silent := bound(t, declared(config(s, s.url, 5*time.Second))), bound(t, config(s, s.url, 5*time.Second))
	for _, c := range []*connectorsdk.Engine{e, silent} {
		if err := s.arm("hook", "bare_ok", "hof_A1", 1, map[string]string{"stored": "false"}); err != nil {
			t.Fatal(err)
		}
		if o := send(c, request("hof_A1", key, none)); o.Class != connectorsdk.ClassUnknown {
			t.Fatalf("%+v", o)
		}
	}
	if err := s.advance(300); err != nil {
		t.Fatal(err)
	}
	if f := find(e, "hof_A1", key); f.Kind != connectorsdk.FindNotYetKnown {
		t.Errorf("at the end of the window, where a delivery is still taken: %+v", f)
	}
	if o := send(e, request("hof_A1", other, none)); o.Class != connectorsdk.ClassRefused || s.count() != 0 {
		t.Errorf("another key before the proof: %+v", o)
	}
	if err := s.advance(1); err != nil {
		t.Fatal(err)
	}
	if f := find(e, "hof_A1", other); f.Kind != connectorsdk.FindNotYetKnown {
		t.Errorf("a key this process never signed: %+v", f)
	}
	if f := find(silent, "hof_A1", key); f.Kind != connectorsdk.FindNotYetKnown {
		t.Errorf("without a declaration: %+v", f)
	}
	if f := find(bound(t, declared(config(s, s.url, 5*time.Second))), "hof_A1", key); f.Kind != connectorsdk.FindNotYetKnown {
		t.Errorf("after a restart: %+v", f)
	}
	for _, part := range []string{"signature", "reference"} {
		if err := s.arm("hook", "bad_status", "hof_A1", 0, map[string]string{"part": part}); err != nil {
			t.Fatal(err)
		}
		if f := find(e, "hof_A1", key); f.Kind != connectorsdk.FindNotYetKnown {
			t.Errorf("a status with a wrong %s: %+v", part, f)
		}
		s.must("POST", "/control/v1/reset", nil, nil)
	}
	if f := find(e, "hof_A1", key); f.Kind != connectorsdk.FindAbsent {
		t.Fatalf("after the window: %+v", f)
	}
	if o := send(e, request("hof_A1", other, none)); o.Class != connectorsdk.ClassApplied || s.count() != 1 {
		t.Errorf("after the proof a new delivery may be sent: %+v", o)
	}
}

// A receiver that signed a receipt has said that it holds the delivery: its later "not received" proves nothing.
func TestAReceiptThatVerifiesRulesOutAProofOfAbsence(t *testing.T) {
	s := startSim(t)
	e := bound(t, declared(config(s, s.url, 5*time.Second)))
	for handoff, kind := range map[string]string{"hof_A1": "lying_ack", "hof_B2": "bare_ok"} {
		if err := s.arm("hook", kind, handoff, 1, map[string]string{"stored": "false"}); err != nil {
			t.Fatal(err)
		}
		send(e, request(handoff, key, none))
	}
	if err := s.advance(100000); err != nil {
		t.Fatal(err)
	}
	if f := find(e, "hof_A1", key); f.Kind != connectorsdk.FindNotYetKnown {
		t.Errorf("with a receipt: %+v", f)
	}
	if f := find(e, "hof_B2", key); f.Kind != connectorsdk.FindAbsent {
		t.Errorf("with no receipt: %+v", f)
	}
}

func TestADeclaredLagIsPartOfTheProof(t *testing.T) {
	s := startSim(t)
	cfg := declared(config(s, s.url, 5*time.Second))
	cfg.Absence.StatusLag = 60 * time.Second
	e := bound(t, cfg)
	if err := s.arm("hook", "bare_ok", "hof_A1", 1, map[string]string{"stored": "false"}); err != nil {
		t.Fatal(err)
	}
	send(e, request("hof_A1", key, none))
	for _, step := range []struct {
		seconds int64
		want    connectorsdk.FindKind
	}{{360, connectorsdk.FindNotYetKnown}, {1, connectorsdk.FindAbsent}} {
		if err := s.advance(step.seconds); err != nil {
			t.Fatal(err)
		}
		if f := find(e, "hof_A1", key); f.Kind != step.want {
			t.Errorf("%d seconds later: %+v", step.seconds, f)
		}
	}
	d, err := e.Describe(context.Background())
	if err != nil || d.InFlightHorizonSeconds != 360 || d.StatusRead.Consistency != "EVENTUAL" || d.StatusRead.LagBoundSeconds == nil || *d.StatusRead.LagBoundSeconds != 60 {
		t.Errorf("%+v %v", d, err)
	}
}

func TestAStatusThatCannotBeUsedIsUnknownAndSendsNothing(t *testing.T) {
	s, e := fresh(t)
	for name, f := range map[string]struct {
		kind   string
		params map[string]string
	}{"another signature": {"bad_status", map[string]string{"part": "signature"}}, "another reference": {"bad_status", map[string]string{"part": "reference"}},
		"an error": {"read_error", map[string]string{"code": "503"}}, "not found": {"read_error", map[string]string{"code": "404"}}, "a rate limit": {"read_rate_limited", map[string]string{"retry_after_seconds": "5"}}} {
		if err := s.arm("hook", f.kind, "", 0, f.params); err != nil {
			t.Fatal(err)
		}
		if got := find(e, "hof_A1", key); got.Kind != connectorsdk.FindNotYetKnown {
			t.Errorf("%s: %+v", name, got)
		}
		if o := send(e, request("hof_A1", key, none)); o.Code != "STATE_UNREADABLE" || s.count() != 0 {
			t.Errorf("%s: %+v, %d deliveries", name, o, s.count())
		}
		s.must("POST", "/control/v1/reset", nil, nil)
	}
}

func TestARefusalIsNotASuccessAndALateSignatureDoesNotStopTheConnector(t *testing.T) {
	for code, want := range map[string]connectorsdk.Class{"422": connectorsdk.ClassRefused, "429": connectorsdk.ClassUnknown, "500": connectorsdk.ClassUnknown, "302": connectorsdk.ClassUnknown} {
		s, e := fresh(t)
		if err := s.arm("hook", "write_error", "hof_A1", 1, map[string]string{"code": code}); err != nil {
			t.Fatal(err)
		}
		if o := send(e, request("hof_A1", key, none)); o.Class != want || s.count() != 0 {
			t.Errorf("%s: %+v", code, o)
		}
	}
	s, e := fresh(t)
	s.must("POST", "/control/v1/clock", map[string]int64{"advance_seconds": 301}, nil) // our clock is behind the receiver's by more than its window
	if o := send(e, request("hof_A1", key, none)); o.Class != connectorsdk.ClassRefused || o.Code != "TARGET_REFUSED" || s.count() != 0 {
		t.Errorf("a late signature: %+v", o)
	}
	s.clk.Advance(301 * time.Second)
	if o := send(e, request("hof_A1", key, none)); o.Class != connectorsdk.ClassApplied {
		t.Errorf("after the clock is right again: %+v", o)
	}
}

func TestNothingIsSentForARequestOutsideTheClosedSet(t *testing.T) { // A1873, A886
	s, e := fresh(t)
	set := func(name, value string) func(*contracts.ActionConnectorV1ApplyRequest) {
		return func(r *contracts.ActionConnectorV1ApplyRequest) { r.Params[name] = quoted(value) }
	}
	for name, c := range map[string]struct {
		change func(*contracts.ActionConnectorV1ApplyRequest)
		code   string
	}{
		"another tenant":          {func(r *contracts.ActionConnectorV1ApplyRequest) { r.TenantId = "ten_other" }, "TENANT_MISMATCH"},
		"another kind of subject": {func(r *contracts.ActionConnectorV1ApplyRequest) { r.SubjectRef = "x.record:hof_A1" }, "SUBJECT_NOT_SERVED"},
		"another handoff":         {set("handoff_ref", "hof_B2"), "SUBJECT_MISMATCH"},
		"an address":              {set("url", "example.invalid"), "PARAMETER_INVALID"},
		"prose":                   {set("reason", "the person asked for help"), "PARAMETER_INVALID"},
		"a mention":               {set("unresolved", "<!channel>"), "PARAMETER_INVALID"},
		"a control character":     {set("evidence_refs", "evd_01\r\nevd_02"), "PARAMETER_INVALID"},
		"an unmasked target":      {set("target_ref", "x.record:1234567890"), "PARAMETER_INVALID"},
		"too much evidence":       {set("evidence_refs", strings.TrimSuffix(strings.Repeat(strings.Repeat("e", 63)+",", 9), ",")), "PARAMETER_INVALID"},
		"a missing parameter":     {func(r *contracts.ActionConnectorV1ApplyRequest) { delete(r.Params, "reason") }, "PARAMETER_INVALID"},
		"a null":                  {func(r *contracts.ActionConnectorV1ApplyRequest) { r.Params["evidence_refs"] = []byte("null") }, "PARAMETER_INVALID"},
	} {
		req := request("hof_A1", key, none)
		c.change(&req)
		if o := send(e, req); o.Class != connectorsdk.ClassRefused || o.Code != c.code || s.count() != 0 {
			t.Errorf("%s: %+v, %d deliveries", name, o, s.count())
		}
	}
}

func TestTheSameHandoffSentAtOnceIsOneDelivery(t *testing.T) {
	s, e := fresh(t)
	var wg sync.WaitGroup
	for i := range 12 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			send(e, request("hof_A1", []string{key, other}[i%2], none))
		}()
	}
	wg.Wait()
	if n := s.count(); n != 1 {
		t.Fatalf("%d deliveries", n)
	}
}
