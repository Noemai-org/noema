package slack_test

// CON-14 (INV-38, AGENT-13, AGENT-16; A1881): what the connector refuses to start with, and where its credentials may go. SYNTHETIC.

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/adapters/slack"
	"github.com/Noemai-org/noema/services/core/platform/connectorsdk"
)

func TestBindRefusesACredentialThatIsNotTheConfiguredAuthor(t *testing.T) {
	s := startSim(t)
	for name, change := range map[string]func(*slack.Config){
		"another workspace":              func(c *slack.Config) { c.Team = "TOTHER" },
		"another bot":                    func(c *slack.Config) { c.BotID = "BOTHER" },
		"another bot user":               func(c *slack.Config) { c.BotUser = "UOTHER" },
		"the credentials swapped":        func(c *slack.Config) { c.PostTokenFile, c.ReadTokenFile = c.ReadTokenFile, c.PostTokenFile },
		"a credential that is not there": func(c *slack.Config) { c.PostTokenFile = s.file("NOTHING") },
		"a credential nobody has":        func(c *slack.Config) { c.ReadTokenFile = s.file("BENCH_CREDENTIAL") },
	} {
		cfg := config(s, s.url, 5*time.Second)
		change(&cfg)
		e, err := slack.New(cfg)
		if err != nil {
			t.Fatal(err)
		}
		if err := e.Bind(context.Background()); err == nil || strings.Contains(err.Error(), "SYNTHETIC-") {
			t.Errorf("%s: %v", name, err)
		}
		if o := send(e, request("hof_A1", key, none)); o.Code != "NOT_BOUND" || s.count() != 0 {
			t.Errorf("%s: %+v", name, o)
		}
	}
	same := config(s, s.url, 5*time.Second)
	raw, _ := os.ReadFile(s.file("POST_TOKEN"))
	if err := os.WriteFile(s.file("COPY"), raw, 0o600); err != nil {
		t.Fatal(err)
	}
	same.ReadTokenFile = s.file("COPY")
	if e, err := slack.New(same); err != nil || e.Bind(context.Background()) == nil {
		t.Error("one credential for both uses was accepted")
	}
}

func TestAnIncompleteOrUnsafeConfigurationIsRefused(t *testing.T) {
	s := startSim(t)
	for name, change := range map[string]func(*slack.Config){
		"plain http outside the simulator": func(c *slack.Config) { c.Synthetic = false },
		"another host":                     func(c *slack.Config) { c.Host = "example.invalid" },
		"a user in the address":            func(c *slack.Config) { c.BaseURL = strings.Replace(c.BaseURL, "http://", "http://u@", 1) },
		"another scheme":                   func(c *slack.Config) { c.BaseURL = strings.Replace(c.BaseURL, "http://", "ftp://", 1) },
		"a query":                          func(c *slack.Config) { c.BaseURL += "?a=b" },
		"no host":                          func(c *slack.Config) { c.Host = "" },
		"no tenant":                        func(c *slack.Config) { c.Tenant = "" },
		"a channel by name":                func(c *slack.Config) { c.Channel = "#handoffs" },
		"no bot":                           func(c *slack.Config) { c.BotID = "" },
		"one credential file":              func(c *slack.Config) { c.ReadTokenFile = c.PostTokenFile },
		"no timeout":                       func(c *slack.Config) { c.Timeout = 0 },
		"no answer size":                   func(c *slack.Config) { c.MaxAnswerBytes = 0 },
		"no page limit":                    func(c *slack.Config) { c.PageLimit = 0 },
		"a page above the documented one":  func(c *slack.Config) { c.PageLimit = 1000 },
		"no page count":                    func(c *slack.Config) { c.MaxPages = 0 },
		"no lookback":                      func(c *slack.Config) { c.Lookback = 0 },
		"no clock":                         func(c *slack.Config) { c.Clock = nil },
	} {
		cfg := config(s, s.url, time.Second)
		change(&cfg)
		if _, err := slack.New(cfg); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
	cfg := config(s, "https://chat.example.invalid", time.Second)
	cfg.Synthetic = false
	if _, err := slack.New(cfg); err != nil {
		t.Errorf("https on the configured host: %v", err)
	}
}

// The credential goes only to the configured host: a redirect is not followed. An answer above the limit is not read. The proxy records what reaches each server.
func TestNoRedirectIsFollowedAndNoLongAnswerIsRead(t *testing.T) {
	s := startSim(t)
	var elsewhere, posts int
	other := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { elsewhere++ }))
	defer other.Close()
	mode := ""
	upstream, _ := url.Parse(s.url)
	front := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/chat.postMessage" {
			posts++
		}
		switch {
		case mode == "redirect" && r.URL.Path != "/api/auth.test":
			http.Redirect(w, r, other.URL+r.URL.Path, http.StatusTemporaryRedirect)
		case mode == "redirect post" && r.URL.Path == "/api/chat.postMessage":
			http.Redirect(w, r, other.URL+r.URL.Path, http.StatusTemporaryRedirect)
		case mode == "long" && r.URL.Path != "/api/auth.test":
			_, _ = w.Write([]byte(`{"ok":true,"has_more":false,"messages":[]}` + strings.Repeat(" ", 1<<20)))
		default:
			forward(w, r, upstream)
		}
	}))
	defer front.Close()
	e := bound(t, config(s, front.URL, 5*time.Second))
	for _, mode = range []string{"redirect", "long"} {
		if f := find(e, "hof_A1", key); f.Kind != connectorsdk.FindNotYetKnown {
			t.Errorf("%s: %+v", mode, f)
		}
		if o := send(e, request("hof_A1", key, none)); o.Code != "STATE_UNREADABLE" {
			t.Errorf("%s: %+v", mode, o)
		}
	}
	mode = "redirect post"
	if o := send(e, request("hof_A1", key, none)); o.Class != connectorsdk.ClassUnknown || posts != 1 {
		t.Errorf("a redirected post: %+v, %d posts", o, posts)
	}
	if elsewhere != 0 || s.count() != 0 {
		t.Errorf("%d requests went to another host, %d messages", elsewhere, s.count())
	}
}

func forward(w http.ResponseWriter, r *http.Request, to *url.URL) {
	req := r.Clone(r.Context())
	req.RequestURI, req.URL.Scheme, req.URL.Host = "", to.Scheme, to.Host
	res, err := http.DefaultTransport.RoundTrip(req)
	if err != nil {
		w.WriteHeader(http.StatusBadGateway)
		return
	}
	defer res.Body.Close()
	w.WriteHeader(res.StatusCode)
	buf := make([]byte, 1<<16)
	for {
		n, err := res.Body.Read(buf)
		_, _ = w.Write(buf[:n])
		if err != nil {
			return
		}
	}
}

// Both credentials must be of the configured workspace, and the post asks for no markup, no mention and no preview (A1873). The front reads what the connector really sends.
func TestTheReaderIsOfTheSameWorkspaceAndThePostAsksForNoMarkupOrPreview(t *testing.T) {
	s := startSim(t)
	upstream, _ := url.Parse(s.url)
	reader, body := "", map[string]any{}
	front := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/auth.test" && reader != "" && strings.HasSuffix(r.Header.Get("Authorization"), "read_token") {
			_, _ = w.Write([]byte(`{"ok":true,"team_id":"` + reader + `","user_id":"USYNTHREAD","bot_id":"BSYNTHREAD"}`))
			return
		}
		if r.Method == http.MethodPost {
			raw, _ := io.ReadAll(r.Body)
			_ = json.Unmarshal(raw, &body)
			r.Body = io.NopCloser(bytes.NewReader(raw))
		}
		forward(w, r, upstream)
	}))
	defer front.Close()
	e := bound(t, config(s, front.URL, 5*time.Second))
	if o := send(e, request("hof_A1", key, none)); o.Class != connectorsdk.ClassApplied {
		t.Fatalf("%+v", o)
	}
	for name, want := range map[string]any{"channel": channel, "parse": "none", "mrkdwn": false, "link_names": false, "unfurl_links": false, "unfurl_media": false} {
		if got, there := body[name]; !there || got != want {
			t.Errorf("%s is %v, want %v", name, got, want)
		}
	}
	if len(body) != 8 {
		t.Errorf("the post has other members: %v", body)
	}
	reader = "TOTHER"
	if err := e.Bind(context.Background()); err == nil {
		t.Error("a reader of another workspace was accepted")
	}
}
