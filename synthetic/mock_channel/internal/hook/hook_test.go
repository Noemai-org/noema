package hook

// CON-14, CON-15 (A1877, A1885): the receiver takes a delivery only with a signature inside its replay window, stands behind its receipt and its status read, and deduplicates nothing. SYNTHETIC.

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/synthetic/mock_channel/internal/auth"
	"github.com/Noemai-org/noema/synthetic/mock_channel/internal/world"
)

var cfg = Config{System: "synthetic-desk", Tenant: "tenant-one", HookSecret: "SYNTHETIC-hook", ReceiptSecret: "SYNTHETIC-receipt", StatusKey: "SYNTHETIC-status", ReplayWindow: 300 * time.Second}

const body = `{"reference":"hof_a","delivery_reference":"d1"}`

type rig struct {
	t *testing.T
	s *httptest.Server
	w *world.World
}

func newRig(t *testing.T) *rig {
	t.Helper()
	w := world.New(time.Date(2026, 12, 24, 9, 0, 0, 0, time.UTC), nil)
	s := httptest.NewServer(New(cfg, w))
	t.Cleanup(s.Close)
	return &rig{t, s, w}
}

func (r *rig) send(method, path string, h map[string]string, content string) (*http.Response, []byte, error) {
	r.t.Helper()
	req, _ := http.NewRequest(method, r.s.URL+"/hook/v1/"+path, strings.NewReader(content))
	for k, v := range h {
		req.Header.Set(k, v)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, nil, err
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(res.Body)
	return res, raw, nil
}

func (r *rig) deliver(content string, signedAt time.Time) (*http.Response, []byte, error) {
	r.t.Helper()
	return r.send("POST", "deliveries", map[string]string{SignatureHeader: auth.Sign(cfg.HookSecret, signedAt, []byte(content))}, content)
}

type status struct {
	Reference, State string
	AsOf             string `json:"as_of"`
	Deliveries       []Receipt
}

func (r *rig) status(ref string) (status, bool) {
	r.t.Helper()
	res, raw, err := r.send("GET", "deliveries/"+ref, map[string]string{"Authorization": "Bearer " + cfg.StatusKey}, "")
	if err != nil || res.StatusCode != 200 {
		r.t.Fatalf("status: %v", err)
	}
	var s status
	_ = json.Unmarshal(raw, &s)
	_, ok := auth.Verify(cfg.ReceiptSecret, res.Header.Get(ReceiptHeader), raw, r.w.Now(), 0)
	return s, ok
}

func TestADeliveryIsTakenOnlyWithASignatureInsideTheReplayWindow(t *testing.T) {
	r := newRig(t)
	now := r.w.Now()
	good := auth.Sign(cfg.HookSecret, now, []byte(body))
	for name, c := range map[string]struct{ header, body, reason string }{
		"no signature":        {"", body, "malformed_signature"},
		"another secret":      {auth.Sign("SYNTHETIC-x", now, []byte(body)), body, "bad_signature"},
		"a changed body":      {good, body + " ", "bad_signature"},
		"a changed time":      {strings.Replace(good, "t=1", "t=2", 1), body, "bad_signature"},
		"a time with a sign":  {strings.Replace(good, "t=", "t=+", 1), body, "malformed_signature"},
		"too old":             {auth.Sign(cfg.HookSecret, now.Add(-301*time.Second), []byte(body)), body, "outside_replay_window"},
		"too far ahead":       {auth.Sign(cfg.HookSecret, now.Add(301*time.Second), []byte(body)), body, "outside_replay_window"},
		"no reference inside": {auth.Sign(cfg.HookSecret, now, []byte(`{}`)), `{}`, "no_reference"},
	} {
		_, raw, err := r.send("POST", "deliveries", map[string]string{SignatureHeader: c.header}, c.body)
		if err != nil || !strings.Contains(string(raw), c.reason) || len(r.w.Log()) != 0 {
			t.Errorf("%s: %s %v, %d stored", name, raw, err, len(r.w.Log()))
		}
	}
	for _, edge := range []time.Duration{-300 * time.Second, 300 * time.Second} {
		if res, _, err := r.deliver(body, now.Add(edge)); err != nil || res.StatusCode != 200 {
			t.Errorf("at the edge of the window %s: %v", edge, err)
		}
	}
}

func TestTheReceiptIsSignedAndBindsTheReferencesAndTheBody(t *testing.T) {
	r := newRig(t)
	res, raw, err := r.deliver(body, r.w.Now())
	var got struct{ Receipt Receipt }
	if err != nil || json.Unmarshal(raw, &got) != nil {
		t.Fatal(err)
	}
	if _, ok := auth.Verify(cfg.ReceiptSecret, res.Header.Get(ReceiptHeader), raw, r.w.Now(), 0); !ok {
		t.Error("the receipt's signature does not verify")
	}
	rc := got.Receipt
	if rc.Reference != "hof_a" || rc.DeliveryReference != "d1" || rc.BodySHA256 != r.w.Log()[0].BodyHash || rc.ReceiptID != "rcp_000001" || rc.ReceivedAt != "2026-12-24T09:00:00Z" {
		t.Errorf("%+v", rc)
	}
}

func TestTheStatusReadShowsEveryDeliveryOfAReferenceAndNothingElse(t *testing.T) {
	r := newRig(t)
	if s, ok := r.status("hof_a"); !ok || s.State != "NOT_RECEIVED" || len(s.Deliveries) != 0 || s.AsOf != "2026-12-24T09:00:00Z" {
		t.Fatalf("%+v signed=%v", s, ok)
	}
	for range 2 { // no deduplication
		if _, _, err := r.deliver(body, r.w.Now()); err != nil {
			t.Fatal(err)
		}
	}
	if s, ok := r.status("hof_a"); !ok || s.State != "RECEIVED" || len(s.Deliveries) != 2 {
		t.Fatalf("%+v signed=%v", s, ok)
	}
	if s, _ := r.status("hof_b"); s.State != "NOT_RECEIVED" {
		t.Fatalf("%+v", s)
	}
	for _, token := range []string{"", "Bearer SYNTHETIC-hook"} {
		if res, _, err := r.send("GET", "deliveries/hof_a", map[string]string{"Authorization": token}, ""); err != nil || res.StatusCode != 401 {
			t.Errorf("a status read with %q was answered", token)
		}
	}
}

func TestADeliveryHeldPastTheReplayWindowNeverLands(t *testing.T) {
	r := newRig(t)
	if err := r.w.Arm(world.Fault{ID: "f", Kind: "hold", Face: world.FaceHook, Count: 1, Params: map[string]string{"max_ms": "20000"}}); err != nil {
		t.Fatal(err)
	}
	code := make(chan int, 1)
	signed := r.w.Now()
	go func() {
		res, _, err := r.deliver(body, signed)
		if err != nil {
			code <- 0
			return
		}
		code <- res.StatusCode
	}()
	for r.w.Held() == 0 {
		time.Sleep(time.Millisecond)
	}
	_, _ = r.w.Advance(301 * time.Second)
	r.w.Release()
	if got := <-code; got != 401 || len(r.w.Log()) != 0 {
		t.Fatalf("answered %d, %d stored", got, len(r.w.Log()))
	}
}

func TestEachFaultDoesWhatItSays(t *testing.T) {
	for name, c := range map[string]struct {
		kind           string
		params         map[string]string
		stored, status int
		receipt        bool // the answer carries a receipt that verifies and binds
	}{
		"lying ack": {"lying_ack", nil, 0, 200, true}, "drop": {"commit_then_drop", nil, 1, 0, false}, "twice": {"duplicate_delivery", nil, 2, 200, true},
		"bare ok, stored": {"bare_ok", map[string]string{"stored": "true"}, 1, 200, false}, "bare ok, lost": {"bare_ok", map[string]string{"stored": "false"}, 0, 200, false},
		"receipt signature": {"bad_receipt", map[string]string{"part": "signature"}, 1, 200, false}, "receipt reference": {"bad_receipt", map[string]string{"part": "reference"}, 1, 200, false},
		"receipt body": {"bad_receipt", map[string]string{"part": "body"}, 1, 200, false}, "rate limit": {"rate_limited", map[string]string{"retry_after_seconds": "4"}, 0, 429, false},
		"error": {"write_error", map[string]string{"code": "503"}, 0, 503, false}, "error after": {"error_after_commit", map[string]string{"code": "502"}, 1, 502, false},
	} {
		r := newRig(t)
		if err := r.w.Arm(world.Fault{ID: "f", Kind: c.kind, Face: world.FaceHook, Count: 1, Params: c.params}); err != nil {
			t.Fatal(err)
		}
		res, raw, err := r.deliver(body, r.w.Now())
		status, receipt := 0, false
		if err == nil {
			status = res.StatusCode
			var got struct{ Receipt Receipt }
			_, signed := auth.Verify(cfg.ReceiptSecret, res.Header.Get(ReceiptHeader), raw, r.w.Now(), 0)
			_ = json.Unmarshal(raw, &got)
			receipt = signed && got.Receipt.DeliveryReference == "d1" && got.Receipt.BodySHA256 != "sha256:"+strings.Repeat("0", 64)
		}
		if status != c.status || receipt != c.receipt || len(r.w.Log()) != c.stored {
			t.Errorf("%s: status %d, receipt %v, %d stored", name, status, receipt, len(r.w.Log()))
		}
	}
}
