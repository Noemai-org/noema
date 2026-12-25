package slack_test

// CON-14 (REQ-EXE-010, REQ-OPS-006; INV-07, INV-37, INV-38; AGENT-07, AGENT-08, AGENT-13, AGENT-21; US-06; A1871 to A1873, A1881): the channel connector against the simulator. SYNTHETIC.

import (
	"context"
	"encoding/json"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/adapters/slack"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/connectorsdk"
	"github.com/Noemai-org/noema/services/core/platform/connectorsdk/conformance"
)

const key = "idk_v1_ab12ab12ab12ab12ab12ab12ab12ab12ab12ab12ab12ab12ab12ab12ab12ab12"

func config(s *sim, base string, timeout time.Duration) slack.Config {
	u, _ := url.Parse(base)
	return slack.Config{Tenant: tenant, BaseURL: base + "/api", Host: u.Host, Synthetic: true, Team: team, Channel: channel, BotID: botID, BotUser: botUser, PostTokenFile: s.file("POST_TOKEN"),
		ReadTokenFile: s.file("READ_TOKEN"), Timeout: timeout, MaxAnswerBytes: 1 << 20, PageLimit: 50, MaxPages: 20, Lookback: 1000 * 24 * time.Hour, Clock: s.clk}
}

func build(s *sim, base string, timeout time.Duration) (*connectorsdk.Engine, error) {
	return slack.New(config(s, base, timeout))
}

func bound(t *testing.T, cfg slack.Config) *connectorsdk.Engine {
	t.Helper()
	e, err := slack.New(cfg)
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

func version(t *testing.T, e *connectorsdk.Engine, handoff string) string {
	t.Helper()
	r, err := e.ReadState(context.Background(), contracts.ActionConnectorV1ReadStateRequest{SchemaVersion: "1.0", Operation: "read_state", Kind: "request", TenantId: tenant,
		SubjectRef: contracts.CommonV1ResourceRef("noema.handoff:" + handoff)})
	if err != nil {
		t.Fatal(err)
	}
	return r.VersionToken
}

func send(e *connectorsdk.Engine, req contracts.ActionConnectorV1ApplyRequest) connectorsdk.Outcome {
	return connectorsdk.Classify(e.Apply(context.Background(), req))
}

func find(e *connectorsdk.Engine, handoff, k string) connectorsdk.Find {
	return connectorsdk.ClassifyFind(e.FindEffect(context.Background(), contracts.ActionConnectorV1FindEffectRequest{SchemaVersion: "1.0", Operation: "find_effect", Kind: "request", TenantId: tenant,
		SubjectRef: contracts.CommonV1ResourceRef("noema.handoff:" + handoff), IdempotencyKey: contracts.CommonV1IdempotencyKeyId(k)}))
}

const none = "none-seen"

func TestTheConformanceSuiteAgainstTheSimulator(t *testing.T) {
	h := newHarness(t, "chat", "metadata_dropped", build)
	qualify(t, h, "slack", []string{"NO_ATOMIC_APPLY", "NO_DEDUP_WINDOW", "NO_PER_ORIGINAL_RULE", "UNFENCED_OTHER_WRITERS", "NO_AUTHORITATIVE_ABSENCE", "FINALITY_UNKNOWN"})
}

func TestADeliveredHandoffIsOneMessageWithFixedWordingAndOneReference(t *testing.T) {
	s, e := fresh(t)
	o := send(e, request("hof_A1", key, version(t, e, "hof_A1")))
	if o.Class != connectorsdk.ClassApplied {
		t.Fatalf("%+v", o)
	}
	v, _ := s.arrived()
	if len(v.Arrivals) != 1 || o.Effect.EffectRef != channel+":"+v.Arrivals[0].TS || o.Effect.AppliedAt != "2026-12-24T09:00:00Z" {
		t.Fatalf("%+v %+v", o.Effect, v.Arrivals)
	}
	want := "Noema handoff hof_A1\nDecision: dec_SYN01\nReason code: EVIDENCE_CONFLICT\nStill unresolved: record.state\nTarget: x.record:****1234\nEvidence references: evd_01, evd_02\n" +
		"Open the operator console to act on it. Replies to this message are not read."
	if v.Arrivals[0].Text != want {
		t.Errorf("the message says %q", v.Arrivals[0].Text)
	}
	var m struct {
		EventType    string            `json:"event_type"`
		EventPayload map[string]string `json:"event_payload"`
	}
	if json.Unmarshal(v.Arrivals[0].Metadata, &m) != nil || m.EventType != "noema_handoff" || len(m.EventPayload) != 1 || !strings.HasPrefix(m.EventPayload["reference"], "nhr1.hof_A1.") {
		t.Errorf("metadata %s", v.Arrivals[0].Metadata)
	}
	if strings.Contains(string(v.Arrivals[0].Metadata)+v.Arrivals[0].Text, tenant) {
		t.Error("the message names the tenant")
	}
}

// A lost reply, a timeout after the commit and a restart: the first message is found and there is never a second (US-06, A1872).
func TestALostReplyOrARestartNeverMakesASecondMessage(t *testing.T) {
	for _, fault := range []string{"commit_then_drop", "hold"} {
		s, e := fresh(t)
		first := e
		if fault == "hold" { // the reply comes after the deadline
			first = bound(t, config(s, s.url, 200*time.Millisecond))
		}
		if err := s.arm("chat", fault, "hof_A1", 1, map[string]string{"max_ms": "600"}); err != nil {
			t.Fatal(err)
		}
		if o := send(first, request("hof_A1", key, none)); o.Class != connectorsdk.ClassUnknown {
			t.Fatalf("%s: %+v", fault, o)
		}
		for range 100 {
			if s.count() == 1 {
				break
			}
			time.Sleep(20 * time.Millisecond)
		}
		restarted := bound(t, config(s, s.url, 5*time.Second)) // nothing of the first process is left
		for name, c := range map[string]*connectorsdk.Engine{"the same process": first, "a restarted one": restarted} {
			if f := find(c, "hof_A1", key); f.Kind != connectorsdk.FindFound {
				t.Errorf("%s, %s: %+v", fault, name, f)
			}
			if o := send(c, request("hof_A1", key, version(t, c, "hof_A1"))); o.Class != connectorsdk.ClassDuplicate {
				t.Errorf("%s, %s: a second send is %+v", fault, name, o)
			}
			if o := send(c, request("hof_A1", strings.Replace(key, "ab", "cd", 1), version(t, c, "hof_A1"))); o.Class != connectorsdk.ClassRefused {
				t.Errorf("%s, %s: another key for a handoff that has a message is %+v", fault, name, o)
			}
		}
		if n := s.count(); n != 1 {
			t.Errorf("%s: %d messages arrived", fault, n)
		}
	}
}

// When the message cannot be found the answer stays unknown and nothing is resent: a false ok:true, a history that lags, and a message whose metadata was dropped (A1881, US-06).
func TestWhatCannotBeFoundStaysUnknownAndIsNotResent(t *testing.T) {
	for fault, stored := range map[string]int{"lying_ack": 0, "status_lag": 1, "metadata_dropped": 1} {
		s, e := fresh(t)
		if err := s.arm("chat", fault, "hof_A1", 1, map[string]string{"lag_seconds": "3600"}); err != nil {
			t.Fatal(err)
		}
		for i := range 3 {
			if o := send(e, request("hof_A1", key, none)); o.Class != connectorsdk.ClassUnknown {
				t.Errorf("%s: send %d is %+v", fault, i+1, o)
			}
			if f := find(e, "hof_A1", key); f.Kind != connectorsdk.FindNotYetKnown {
				t.Errorf("%s: %+v", fault, f)
			}
		}
		if o := send(e, request("hof_A1", strings.Replace(key, "ab", "cd", 1), none)); o.Class != connectorsdk.ClassRefused {
			t.Errorf("%s: another key while the first post is unknown is %+v", fault, o)
		}
		if n := s.count(); n != stored {
			t.Errorf("%s: %d messages, want %d", fault, n, stored)
		}
		if fault == "status_lag" {
			if err := s.advance(3600); err != nil {
				t.Fatal(err)
			}
			if f := find(e, "hof_A1", key); f.Kind != connectorsdk.FindFound {
				t.Errorf("after the lag: %+v", f)
			}
		}
	}
}

func TestADuplicateDeliveryIsOneEffectAndIsReported(t *testing.T) {
	s, e := fresh(t)
	if err := s.arm("chat", "duplicate_delivery", "hof_A1", 1, nil); err != nil {
		t.Fatal(err)
	}
	o := send(e, request("hof_A1", key, none))
	v, _ := s.arrived()
	if o.Class != connectorsdk.ClassApplied || len(v.Arrivals) != 2 || o.Effect.EffectRef != channel+":"+v.Arrivals[0].TS {
		t.Fatalf("%+v %+v", o, v.Arrivals)
	}
	if got := version(t, e, "hof_A1"); !strings.HasPrefix(got, "seen-2-") {
		t.Errorf("the state hides the second copy: %q", got)
	}
}

// Only our own bot's message is evidence: a copy of its metadata by another app or a person proves nothing.
func TestACopyOfOurMetadataByAnotherAuthorIsNotADelivery(t *testing.T) {
	s, e := fresh(t)
	if o := send(e, request("hof_A1", key, none)); o.Class != connectorsdk.ClassApplied {
		t.Fatalf("%+v", o)
	}
	v, _ := s.arrived()
	copied := strings.Replace(string(v.Arrivals[0].Metadata), "hof_A1", "hof_B2", 1)
	for _, author := range []map[string]string{{"user": "UOTHER"}, {"bot_id": "BOTHER"}, {"user": botUser}, {"user": "UOTHER", "bot_id": botID}} {
		s.must("POST", "/control/v1/messages", map[string]any{"user": author["user"], "bot_id": author["bot_id"], "text": "copied", "metadata": json.RawMessage(copied)}, nil)
	}
	if f := find(e, "hof_B2", key); f.Kind != connectorsdk.FindNotYetKnown || version(t, e, "hof_B2") != none {
		t.Fatalf("another author's message was taken as a delivery: %+v", f)
	}
	if err := s.arm("chat", "lying_ack", "hof_B2", 1, nil); err != nil {
		t.Fatal(err)
	}
	if o := send(e, request("hof_B2", key, none)); o.Class != connectorsdk.ClassUnknown {
		t.Fatalf("a false ok:true and a copied message together are %+v", o)
	}
	s.must("POST", "/control/v1/messages", map[string]any{"bot_id": botID, "text": "ours", "metadata": json.RawMessage(copied)}, nil) // the control: with our author it is one
	if f := find(e, "hof_B2", key); f.Kind != connectorsdk.FindFound {
		t.Fatalf("our own bot's message is not found: %+v", f)
	}
}

// A lookup that is cut short is never an absence, whatever cuts it, and an apply that cannot look first sends nothing (INV-37).
func TestALookupThatIsCutShortIsUnknownAndSendsNothing(t *testing.T) {
	s, e := fresh(t)
	for name, f := range map[string]struct {
		kind   string
		params map[string]string
	}{"a lost cursor": {"lost_page", nil}, "a limited history": {"history_limited", nil}, "an error": {"read_error", map[string]string{"code": "internal_error"}},
		"a rate limit": {"read_rate_limited", map[string]string{"retry_after_seconds": "5"}}, "the channel is gone": {"read_error", map[string]string{"code": "channel_not_found"}}} {
		if err := s.arm("chat", f.kind, "", 0, f.params); err != nil {
			t.Fatal(err)
		}
		if got := find(e, "hof_A1", key); got.Kind != connectorsdk.FindNotYetKnown {
			t.Errorf("%s: %+v", name, got)
		}
		if o := send(e, request("hof_A1", key, none)); o.Class != connectorsdk.ClassRefused || o.Code != "STATE_UNREADABLE" || s.count() != 0 {
			t.Errorf("%s: %+v, %d messages", name, o, s.count())
		}
		s.must("POST", "/control/v1/reset", nil, nil)
	}
}

func TestAHistoryLongerThanOnePageIsReadToItsEndOrIsUnknown(t *testing.T) {
	s, e := fresh(t)
	if o := send(e, request("hof_A1", key, none)); o.Class != connectorsdk.ClassApplied {
		t.Fatalf("%+v", o)
	}
	for range 7 {
		s.must("POST", "/control/v1/messages", map[string]any{"user": "UOTHER", "text": "other talk"}, nil)
	}
	for name, c := range map[string]struct {
		limit, pages int
		want         connectorsdk.FindKind
	}{"on the last page": {2, 4, connectorsdk.FindFound}, "beyond the pages allowed": {2, 3, connectorsdk.FindNotYetKnown}} {
		cfg := config(s, s.url, 5*time.Second)
		cfg.PageLimit, cfg.MaxPages = c.limit, c.pages
		reader := bound(t, cfg)
		if f := find(reader, "hof_A1", key); f.Kind != c.want {
			t.Errorf("%s: %+v", name, f)
		}
		if o := send(reader, request("hof_A1", key, none)); (c.want == connectorsdk.FindFound) != (o.Class == connectorsdk.ClassDuplicate) || o.Class == connectorsdk.ClassApplied || s.count() != 8 {
			t.Errorf("%s: a second send is %+v with %d messages", name, o, s.count())
		}
	}
	if err := s.advance(7200); err != nil {
		t.Fatal(err)
	}
	cfg := config(s, s.url, 5*time.Second)
	cfg.Lookback = time.Hour // the message is older than the lookback: unknown, never absent
	if f := find(bound(t, cfg), "hof_A1", key); f.Kind != connectorsdk.FindNotYetKnown {
		t.Errorf("older than the lookback: %+v", f)
	}
}

func TestARefusalByTheTargetIsNotASuccessAndAnUndocumentedErrorIsUnknown(t *testing.T) {
	for code, want := range map[string]connectorsdk.Class{"channel_not_found": connectorsdk.ClassRefused, "not_in_channel": connectorsdk.ClassRefused, "invalid_auth": connectorsdk.ClassRefused,
		"missing_scope": connectorsdk.ClassRefused, "ratelimited": connectorsdk.ClassUnknown, "internal_error": connectorsdk.ClassUnknown, "a_code_nobody_documented": connectorsdk.ClassUnknown} {
		s, e := fresh(t)
		if err := s.arm("chat", "write_error", "hof_A1", 1, map[string]string{"code": code}); err != nil {
			t.Fatal(err)
		}
		if o := send(e, request("hof_A1", key, none)); o.Class != want || s.count() != 0 {
			t.Errorf("%s: %+v", code, o)
		}
		if code == "invalid_auth" { // the credential does not work: nothing more is sent until the connector is bound again
			if o := send(e, request("hof_A1", key, none)); o.Code != "NOT_BOUND" {
				t.Errorf("after a refused credential: %+v", o)
			}
		}
		if code == "channel_not_found" { // refused before the store: a later request may send
			if o := send(e, request("hof_A1", key, none)); o.Class != connectorsdk.ClassApplied {
				t.Errorf("after a refusal: %+v", o)
			}
		}
	}
}

func TestNothingIsSentForARequestOutsideTheClosedSet(t *testing.T) { // A1873, A886
	s, e := fresh(t)
	set := func(name, value string) func(*contracts.ActionConnectorV1ApplyRequest) {
		return func(r *contracts.ActionConnectorV1ApplyRequest) { r.Params[name] = quoted(value) }
	}
	for name, change := range map[string]func(*contracts.ActionConnectorV1ApplyRequest){
		"another tenant":            func(r *contracts.ActionConnectorV1ApplyRequest) { r.TenantId = "ten_other" },
		"another command":           func(r *contracts.ActionConnectorV1ApplyRequest) { r.Command = "post_text" },
		"another kind of subject":   func(r *contracts.ActionConnectorV1ApplyRequest) { r.SubjectRef = "x.record:hof_A1" },
		"another handoff":           set("handoff_ref", "hof_B2"),
		"a channel":                 set("channel", "COTHER"),
		"a text":                    set("text", "HELLO"),
		"prose as a reason":         set("reason", "the person asked for help"),
		"a mention":                 set("reason", "<!channel>"),
		"a user mention":            set("unresolved", "<@U1>"),
		"an at sign":                set("evidence_refs", "@here"),
		"markup":                    set("evidence_refs", "<https://example.invalid|x>"),
		"a control character":       set("evidence_refs", "evd_01\nevd_02"),
		"a trailing newline":        set("reason", "CODE\n"),
		"a zero byte":               set("decision_ref", "dec_a\x00"),
		"an unmasked target":        set("target_ref", "x.record:1234567890"),
		"a letter that looks right": set("reason", "СODE"),
		"a long reason":             set("reason", strings.Repeat("A", 129)),
		"too much evidence":         set("evidence_refs", strings.TrimSuffix(strings.Repeat(strings.Repeat("e", 63)+",", 9), ",")),
		"an empty evidence item":    set("evidence_refs", "evd_01,,evd_02"),
		"a missing parameter":       func(r *contracts.ActionConnectorV1ApplyRequest) { delete(r.Params, "reason") },
		"a null":                    func(r *contracts.ActionConnectorV1ApplyRequest) { r.Params["evidence_refs"] = []byte("null") },
		"a number":                  func(r *contracts.ActionConnectorV1ApplyRequest) { r.Params["reason"] = []byte("1") },
		"one name for another": func(r *contracts.ActionConnectorV1ApplyRequest) {
			delete(r.Params, "reason")
			r.Params["note"] = quoted("CODE")
		},
	} {
		req := request("hof_A1", key, none)
		change(&req)
		if o := send(e, req); o.Class != connectorsdk.ClassRefused || s.count() != 0 {
			t.Errorf("%s: %+v, %d messages", name, o, s.count())
		}
	}
	short := request("hof_A1", key, none)
	delete(short.Params, "reason")
	if o := send(e, short); o.Code != "PARAMETER_INVALID" {
		t.Errorf("a missing parameter is refused as %+v", o)
	}
	empty := request("hof_A1", key, none)
	empty.Params["evidence_refs"] = quoted("")
	if o := send(e, empty); o.Class != connectorsdk.ClassApplied {
		t.Errorf("no evidence is allowed: %+v", o)
	}
}

func TestTheSameHandoffSentAtOnceIsOneMessage(t *testing.T) {
	s, e := fresh(t)
	var wg sync.WaitGroup
	for i := range 12 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			k := key
			if i%2 == 1 {
				k = strings.Replace(key, "ab", "cd", 1)
			}
			send(e, request("hof_A1", k, none))
		}()
	}
	wg.Wait()
	if n := s.count(); n != 1 {
		t.Fatalf("%d messages", n)
	}
}

func TestTheConnectorDescribesNoGuaranteeItLacksAndNeverSaysAbsent(t *testing.T) {
	_, e := fresh(t)
	d, err := e.Describe(context.Background())
	if err != nil || d.Commands[0].DedupWindowSeconds != 0 || d.Commands[0].DedupScope != "NONE" || d.Commands[0].Atomic || d.Commands[0].PerOriginalRule != "NONE" || d.StatusRead.Consistency != "EVENTUAL" {
		t.Fatalf("%+v %v", d, err)
	}
	if f := find(e, "hof_A1", key); f.Kind != connectorsdk.FindNotYetKnown {
		t.Fatalf("nothing was ever sent, and the connector says %s", f.Kind)
	}
	var _ conformance.Connector = e
}
