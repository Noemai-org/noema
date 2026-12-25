package main

// BEN-12, OUT-04 (REQ-API-008, REQ-RES-005; INV-12, INV-20; EC-S16, EC-X17): the notice the benchmark sends, through the relay's own binary and the settings of the bench overlay, becomes one row of the inbox and
// one fresh evaluation. Real: the relay, its credential steps, PostgreSQL and the Record chain. Doubles: the runner of the evaluation. All data is SYNTHETIC.

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/ids"
)

func bnFile(t *testing.T, parts ...string) []byte {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(append([]string{rcvRepoRoot()}, parts...)...))
	if err != nil {
		t.Fatalf("the bench gives the core no notice to read: %v", err)
	}
	return raw
}

// bnRelay is the relay as the stack runs it: its binary, with the files its two steps wrote.
type bnRelay struct {
	url   string
	token string // the path of the core's token file
	key   []byte
}

func bnStartRelay(t *testing.T) bnRelay {
	t.Helper()
	dir := t.TempDir()
	bin, secret, token := filepath.Join(dir, "webhook-relay"), filepath.Join(dir, "signing_secret"), filepath.Join(dir, "pull_token")
	build := exec.Command("go", "build", "-o", bin, "./cmd/webhook-relay")
	build.Dir = filepath.Join(rcvRepoRoot(), "synthetic", "webhook_relay")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build the relay: %v: %s", err, out)
	}
	for _, args := range [][]string{{"init-credentials", "-file=" + secret}, {"init-pull-token", "-secret=" + secret, "-file=" + token, "-uid=" + strconv.Itoa(os.Getuid())}} {
		c := exec.Command(bin, args...)
		c.Env = []string{}
		if out, err := c.CombinedOutput(); err != nil {
			t.Fatalf("%s: %v: %s", args[0], err, out)
		}
	}
	raw, err := os.ReadFile(secret)
	if err != nil {
		t.Fatal(err)
	}
	key, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(string(raw), "whsec_"))
	if err != nil {
		t.Fatal(err)
	}
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := l.Addr().String()
	if err := l.Close(); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	serve := exec.CommandContext(ctx, bin)
	serve.Env = []string{"WEBHOOK_RELAY_LISTEN=" + addr, "WEBHOOK_RELAY_SIGNING_SECRET_FILE=" + secret, "WEBHOOK_RELAY_STORE_FILE=" + filepath.Join(dir, "deliveries.jsonl")}
	if err := serve.Start(); err != nil {
		cancel()
		t.Fatal(err)
	}
	t.Cleanup(func() { cancel(); _ = serve.Wait() })
	r := bnRelay{url: "http://" + addr, token: token, key: key}
	wall := clock.System{}
	for end := wall.Now().Add(20 * time.Second); ; time.Sleep(50 * time.Millisecond) {
		if resp, err := http.Get(r.url + "/healthz"); err == nil {
			_ = resp.Body.Close()
			return r
		}
		if wall.Now().After(end) {
			t.Fatal("the relay did not start")
		}
	}
}

// send posts a delivery as the sender signs one and gives the relay's status and answer.
func (r bnRelay) send(t *testing.T, id string, body, key []byte) (int, string) {
	t.Helper()
	at := strconv.FormatInt(clock.System{}.Now().Unix(), 10)
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(id + "." + at + "."))
	mac.Write(body)
	req, err := http.NewRequestWithContext(clzCtx(t), http.MethodPost, r.url+"/webhooks", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header = http.Header{"Content-Type": {"application/json"}, "Webhook-Id": {id}, "Webhook-Timestamp": {at}, "Webhook-Signature": {"v1," + base64.StdEncoding.EncodeToString(mac.Sum(nil))}}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	answer, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return resp.StatusCode, string(answer)
}

// bnSettings are the overlay's own, with the address and the two paths of this test, and its sources with this test's tenant.
func bnSettings(t *testing.T, r bnRelay) envMap {
	t.Helper()
	env := envMap{}
	for _, m := range regexp.MustCompile(`(?m)^\s+(NOEMA_NOTICE_[A-Z_]+): "?([^"\s]+)"?`).FindAllSubmatch(bnFile(t, "deploy", "compose", "bench-notices.yml"), -1) {
		env[string(m[1])] = string(m[2])
	}
	if len(env) != 7 {
		t.Fatalf("the overlay gives %d of the seven settings", len(env))
	}
	var doc struct {
		Sources []map[string]string `json:"sources"`
	}
	if err := json.Unmarshal(bnFile(t, "deploy", "compose", "bench-notice-sources.json"), &doc); err != nil {
		t.Fatal(err)
	}
	for _, s := range doc.Sources {
		s["tenant_id"] = clzTenant
	}
	raw, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	sources := filepath.Join(t.TempDir(), "sources.json")
	if err := os.WriteFile(sources, raw, 0o400); err != nil {
		t.Fatal(err)
	}
	env[EnvNoticeRelayURL], env[EnvNoticeRelayTokenFile], env[EnvNoticeSourcesFile] = r.url, r.token, sources
	return env
}

func TestTheBenchmarksNoticeGivesOneRowAndOneFreshEvaluation(t *testing.T) {
	body := bnFile(t, "deploy", "compose", "bench-notice.example.json")
	var event struct {
		Source  string         `json:"source"`
		EventID string         `json:"event_id"`
		Payload map[string]any `json:"payload"`
	}
	if err := json.Unmarshal(body, &event); err != nil {
		t.Fatal(err)
	}
	relay := bnStartRelay(t)
	w := newWtWorld(t)
	env := bnSettings(t, relay)
	puller, err := buildNotices(Env{Getenv: env.get, ReadFile: os.ReadFile}, w.clk, ids.New(w.clk, nil), w.cont, nil)
	if err != nil || puller == nil {
		t.Fatalf("the core does not start with the overlay's settings: %v", err)
	}
	w.puller = puller
	bound := puller.sources[event.Source]
	thing, _ := event.Payload[bound.SubjectMember].(string)
	w.names(bound.SubjectKind + ":" + thing)
	w.waits()

	// A body like the one the script sent before names nothing: the relay stores it and the core takes nothing from it.
	if code, answer := relay.send(t, "run:old", []byte(`{"event": "changed", "synthetic": true}`), relay.key); code != 200 {
		t.Fatalf("%d %s", code, answer)
	}
	// A notice signed with another key never reaches the core.
	other := make([]byte, 32)
	if _, err := rand.Read(other); err != nil {
		t.Fatal(err)
	}
	if code, _ := relay.send(t, event.EventID, body, other); code != 400 {
		t.Fatalf("a forged notice was answered %d", code)
	}
	w.pass()
	if w.inbox() != "" || len(w.runner.made()) != 0 || w.state() != "WAITING" {
		t.Fatalf("inbox %q, %d evaluations, %s; want nothing yet", w.inbox(), len(w.runner.made()), w.state())
	}

	for _, want := range []string{"stored", "duplicate"} {
		if code, answer := relay.send(t, event.EventID, body, relay.key); code != 200 || !strings.Contains(answer, want) {
			t.Fatalf("%d %s; want %s", code, answer, want)
		}
	}
	w.pass()
	w.pass()
	if w.inbox() != event.EventID+" TRIGGERED" || w.count("INBOUND_EVENT_RECEIVED") != 1 {
		t.Errorf("inbox %q, INBOUND_EVENT_RECEIVED %d times; want the one event, taken", w.inbox(), w.count("INBOUND_EVENT_RECEIVED"))
	}
	if calls := w.runner.made(); len(calls) != 1 || calls[0].s.TenantID != clzTenant || calls[0].s.PrincipalID != clzUser || w.triggers() != "NOTICE 4" {
		t.Errorf("%d evaluations, triggers %q; want one, by the notice, as the investigation's own session", len(calls), w.triggers())
	}
	var subject string
	if err := w.admin.QueryRow(clzCtx(t), `SELECT subject_ref FROM inbound_event`).Scan(&subject); err != nil || subject != bound.SubjectKind+":"+thing {
		t.Errorf("subject %q, %v", subject, err)
	}
}
