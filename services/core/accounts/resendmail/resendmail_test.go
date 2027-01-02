package resendmail_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/accounts"
	"github.com/Noemai-org/noema/services/core/accounts/resendmail"
)

// The mailer is tested against a fake Resend server. The API key is a synthetic string (AGENT-25).
const apiKey = "re_synthetic_not_a_real_key"

type server struct {
	mu    sync.Mutex
	got   []map[string]any
	auth  []string
	delay time.Duration
	code  int
	ts    *httptest.Server
}

func newServer(t *testing.T) *server {
	t.Helper()
	s := &server{code: 200}
	s.ts = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		var m map[string]any
		_ = json.Unmarshal(b, &m)
		s.mu.Lock()
		s.got = append(s.got, m)
		s.auth = append(s.auth, r.Header.Get("Authorization"))
		d, c := s.delay, s.code
		s.mu.Unlock()
		time.Sleep(d)
		w.WriteHeader(c)
		_, _ = w.Write([]byte(`{"id":"synthetic"}`))
	}))
	t.Cleanup(s.ts.Close)
	return s
}

func (s *server) count() int { s.mu.Lock(); defer s.mu.Unlock(); return len(s.got) }

func config(url string) resendmail.Config {
	return resendmail.Config{
		Endpoint: url, APIKey: apiKey, From: "Decurrent <accounts@example.invalid>", QueueSize: 4, Timeout: time.Second, MaxResponseBytes: 1 << 10,
		RecoverySubject: "Reset your password", RecoveryBody: "Use {link} or the code {code}.", RecoveryLinkBase: "https://console.example.invalid/recover?token=",
		InviteSubject: "You are invited", InviteBody: "Accept at {link}", InviteLinkBase: "https://console.example.invalid/invite?token=",
	}
}

func run(t *testing.T, m *resendmail.Mailer) (stop func()) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { m.Run(ctx); close(done) }()
	return func() { cancel(); <-done }
}

func waitFor(t *testing.T, cond func() bool) {
	t.Helper()
	for i := 0; i < 200; i++ {
		if cond() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("timed out")
}

func TestARecoveryMessageIsSentAsPlainTextWithTheLinkTheCodeAndTheKeyInTheHeaderOnly(t *testing.T) {
	s := newServer(t)
	m, err := resendmail.New(config(s.ts.URL), func(string) {})
	if err != nil {
		t.Fatal(err)
	}
	defer run(t, m)()
	if err := m.Queue(context.Background(), accounts.RecoveryMessage{Email: "ada@example.invalid", Token: "tok123", Code: "12345678"}); err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool { return s.count() == 1 })
	got := s.got[0]
	if got["to"].([]any)[0] != "ada@example.invalid" || got["from"] != "Decurrent <accounts@example.invalid>" || got["subject"] != "Reset your password" {
		t.Fatalf("payload: %v", got)
	}
	text, _ := got["text"].(string)
	if !strings.Contains(text, "https://console.example.invalid/recover?token=tok123") || !strings.Contains(text, "12345678") {
		t.Fatalf("text: %q", text)
	}
	if _, html := got["html"]; html {
		t.Fatal("an HTML body has links a provider could rewrite to track; the message is plain text")
	}
	if s.auth[0] != "Bearer "+apiKey {
		t.Fatalf("auth header: %q", s.auth[0])
	}
	if b, _ := json.Marshal(got); strings.Contains(string(b), apiKey) {
		t.Fatal("the key is in the body")
	}
}

func TestInvitationsAreSentAndDecoysNeverAre(t *testing.T) {
	s := newServer(t)
	m, _ := resendmail.New(config(s.ts.URL), func(string) {})
	defer run(t, m)()
	_ = m.Queue(context.Background(), accounts.RecoveryMessage{Email: "", Token: "x", Code: "00000000", Decoy: true})
	_ = m.QueueInvite(context.Background(), accounts.InviteMessage{Email: "new@example.invalid", Token: "inv9"})
	waitFor(t, func() bool { return s.count() >= 1 })
	time.Sleep(50 * time.Millisecond)
	if s.count() != 1 || !strings.Contains(s.got[0]["text"].(string), "invite?token=inv9") {
		t.Fatalf("sent %d: %v", s.count(), s.got)
	}
}

// Queue only writes to a bounded queue: a slow or dead provider does not show in its time, and a full queue is an error the caller reports, never a block.
func TestQueueNeverWaitsForTheProviderAndAFullQueueIsAnError(t *testing.T) {
	s := newServer(t)
	s.delay = 300 * time.Millisecond
	m, _ := resendmail.New(config(s.ts.URL), func(string) {})
	defer run(t, m)()
	done := make(chan error, 1)
	go func() {
		var full error
		for i := 0; i < 12 && full == nil; i++ {
			full = m.Queue(context.Background(), accounts.RecoveryMessage{Email: "a@example.invalid", Token: "t", Code: "11111111"})
		}
		done <- full
	}()
	var full error
	select {
	case full = <-done:
	case <-time.After(100 * time.Millisecond):
		t.Fatal("Queue waited for the provider")
	}
	if full == nil {
		t.Fatal("a full queue was not an error")
	}
}

func TestAFailedDeliveryIsReportedWithoutTheKeyOrTheAddress(t *testing.T) {
	s := newServer(t)
	s.code = 500
	var mu sync.Mutex
	var reports []string
	m, _ := resendmail.New(config(s.ts.URL), func(r string) { mu.Lock(); reports = append(reports, r); mu.Unlock() })
	defer run(t, m)()
	_ = m.Queue(context.Background(), accounts.RecoveryMessage{Email: "ada@example.invalid", Token: "t", Code: "11111111"})
	waitFor(t, func() bool { mu.Lock(); defer mu.Unlock(); return len(reports) == 1 })
	if strings.Contains(reports[0], apiKey) || strings.Contains(reports[0], "ada@") {
		t.Fatalf("the report holds a secret or an address: %q", reports[0])
	}
}

func TestARedirectIsNeverFollowed(t *testing.T) {
	other := newServer(t)
	red := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, other.ts.URL, http.StatusTemporaryRedirect)
	}))
	defer red.Close()
	failed := make(chan string, 1)
	m, _ := resendmail.New(config(red.URL), func(r string) { failed <- r })
	defer run(t, m)()
	_ = m.Queue(context.Background(), accounts.RecoveryMessage{Email: "a@example.invalid", Token: "t", Code: "11111111"})
	select {
	case <-failed:
	case <-time.After(2 * time.Second):
		t.Fatal("a redirect was not reported")
	}
	if other.count() != 0 {
		t.Fatal("the key was sent to the redirect target")
	}
}

func TestEveryValueIsRequiredAndTheEndpointIsHTTPSOrLoopback(t *testing.T) {
	ok := config("https://api.example.invalid/emails")
	if _, err := resendmail.New(ok, func(string) {}); err != nil {
		t.Fatalf("a valid config: %v", err)
	}
	for name, edit := range map[string]func(*resendmail.Config){
		"key": func(c *resendmail.Config) { c.APIKey = "" }, "from": func(c *resendmail.Config) { c.From = "" }, "queue": func(c *resendmail.Config) { c.QueueSize = 0 },
		"timeout": func(c *resendmail.Config) { c.Timeout = 0 }, "response cap": func(c *resendmail.Config) { c.MaxResponseBytes = 0 },
		"subject": func(c *resendmail.Config) { c.InviteSubject = "" }, "link base": func(c *resendmail.Config) { c.RecoveryLinkBase = "" },
		"plain http": func(c *resendmail.Config) { c.Endpoint = "http://api.example.invalid/emails" }, "endpoint": func(c *resendmail.Config) { c.Endpoint = "" },
		"body without link": func(c *resendmail.Config) { c.InviteBody = "no link here" },
	} {
		c := ok
		edit(&c)
		if _, err := resendmail.New(c, func(string) {}); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}
