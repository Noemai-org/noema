package modelroute

import (
	"bytes"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// BEN-39, A965 (INV-29, AGENT-13, AGENT-25). SYNTHETIC values only; no provider is named.

const key = "synthetic-model-key-0123456789abcdef"

func settings() map[string]string {
	return map[string]string{
		"HOSTILITY_PROXY_MODEL_UPSTREAM":   "https://provider.invalid",
		"HOSTILITY_PROXY_MODEL_PATH":       "/v1/answer",
		"HOSTILITY_PROXY_MODEL_KEY_FILE":   "/run/secrets/model_key",
		"HOSTILITY_PROXY_MODEL_KEY_HEADER": "Authorization",
		"HOSTILITY_PROXY_MODEL_KEY_PREFIX": "Bearer ",
		"HOSTILITY_PROXY_MODEL_BIND_VIA":   "agent-anchor",
		"HOSTILITY_PROXY_MODEL_PORT":       "8090",
	}
}

func load(env map[string]string, file string) (*Route, error) {
	return Load(func(n string) string { return env[n] }, func(p string) ([]byte, error) {
		if p != "/run/secrets/model_key" {
			return nil, errors.New("no such file")
		}
		return []byte(file), nil
	})
}

func TestWithNothingSetThereIsNoModelRoute(t *testing.T) {
	r, err := load(map[string]string{}, key)
	if err != nil || r != nil {
		t.Fatalf("%v %v: the route must not exist until it is configured", r, err)
	}
	// The overlay always sets where the listener would be; that alone names no provider.
	if r, err = load(map[string]string{"HOSTILITY_PROXY_MODEL_BIND_VIA": "agent-model", "HOSTILITY_PROXY_MODEL_PORT": "8090"}, key); err != nil || r != nil {
		t.Fatalf("%v %v: a listener address alone must not make a route", r, err)
	}
}

func TestAHalfOrUnsafeConfigurationStopsTheProxy(t *testing.T) {
	if r, err := load(settings(), key+"\n"); err != nil || r == nil || r.BindVia != "agent-anchor" || r.Port != "8090" {
		t.Fatalf("%+v %v", r, err)
	}
	for _, name := range []string{"UPSTREAM", "PATH", "KEY_FILE", "KEY_HEADER", "BIND_VIA", "PORT"} {
		env := settings()
		delete(env, "HOSTILITY_PROXY_MODEL_"+name)
		if _, err := load(env, key); err == nil {
			t.Errorf("started without %s", name)
		}
	}
	for name, change := range map[string][2]string{
		"plain http":              {"UPSTREAM", "http://provider.invalid"},
		"an upstream with a path": {"UPSTREAM", "https://provider.invalid/v1"},
		"user information":        {"UPSTREAM", "https://u@provider.invalid"},
		"a query":                 {"UPSTREAM", "https://provider.invalid?x=1"},
		"a relative path":         {"PATH", "v1/answer"},
		"a path that climbs":      {"PATH", "/v1/../admin"},
		"a path with a query":     {"PATH", "/v1/answer?x=1"},
		"the Host header":         {"KEY_HEADER", "Host"},
		"a header with a space":   {"KEY_HEADER", "X Key"},
		"a prefix with a newline": {"KEY_PREFIX", "Bearer \n"},
	} {
		env := settings()
		env["HOSTILITY_PROXY_MODEL_"+change[0]] = change[1]
		if _, err := load(env, key); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
	for name, file := range map[string]string{"an empty key": "\n", "a key on two lines": "abc\ndef"} {
		if _, err := load(settings(), file); err == nil {
			t.Errorf("%s was accepted", name)
		} else if strings.Contains(err.Error(), "abc") {
			t.Errorf("the error shows the key: %v", err)
		}
	}
}

type provider struct {
	seen   []*http.Request
	bodies []string
	status int
	header http.Header
	body   string
	err    error
}

func (p *provider) RoundTrip(r *http.Request) (*http.Response, error) {
	raw, _ := io.ReadAll(r.Body)
	p.seen, p.bodies = append(p.seen, r), append(p.bodies, string(raw))
	if p.err != nil {
		return nil, p.err
	}
	return &http.Response{StatusCode: p.status, Header: p.header.Clone(), Body: io.NopCloser(strings.NewReader(p.body)), Request: r}, nil
}

func call(t *testing.T, p *provider, method, target string, header map[string]string) (*httptest.ResponseRecorder, string) {
	t.Helper()
	route, err := load(settings(), key)
	if err != nil {
		t.Fatal(err)
	}
	var logs bytes.Buffer
	req := httptest.NewRequest(method, target, strings.NewReader(`{"input":"synthetic"}`))
	for k, v := range header {
		req.Header.Set(k, v)
	}
	w := httptest.NewRecorder()
	route.Handler(p, slog.New(slog.NewJSONHandler(&logs, nil))).ServeHTTP(w, req)
	return w, logs.String()
}

func answering() *provider {
	return &provider{status: 200, header: http.Header{"Content-Type": {"application/json"}, "Set-Cookie": {"s=1"}}, body: `{"output":"ok"}`}
}

func TestTheCallReachesTheOneHostWithTheProxysKeyAndNothingOfTheAgentsCredentials(t *testing.T) {
	p := answering()
	w, logs := call(t, p, http.MethodPost, "http://elsewhere.invalid/v1/answer", map[string]string{
		"Content-Type": "application/json", "Authorization": "Bearer agents-own", "X-Api-Key": "agents-own", "Cookie": "a=1", "Proxy-Authorization": "x", "Accept-Encoding": "br", "X-Forwarded-Host": "other.invalid",
	})
	if w.Code != 200 || w.Body.String() != `{"output":"ok"}` || w.Header().Get("Content-Type") != "application/json" || w.Header().Get("Set-Cookie") != "" {
		t.Fatalf("%d %s %v", w.Code, w.Body, w.Header())
	}
	sent := p.seen[0]
	if sent.URL.String() != "https://provider.invalid/v1/answer" || sent.Host != "provider.invalid" || sent.Method != http.MethodPost || p.bodies[0] != `{"input":"synthetic"}` {
		t.Fatalf("%s %s %q", sent.Method, sent.URL, p.bodies[0])
	}
	if got := sent.Header.Get("Authorization"); got != "Bearer "+key {
		t.Errorf("the key header is %q", got)
	}
	for _, h := range []string{"X-Api-Key", "Cookie", "Proxy-Authorization", "Accept-Encoding", "X-Forwarded-Host"} {
		if sent.Header.Get(h) != "" {
			t.Errorf("%s was forwarded", h)
		}
	}
	if strings.Contains(logs, key) || strings.Contains(logs, "synthetic\"") || logs == "" {
		t.Errorf("the log: %q", logs)
	}
}

func TestOnlyOneMethodAndOnePathAreForwarded(t *testing.T) {
	for _, c := range [][2]string{
		{http.MethodGet, "/v1/answer"}, {http.MethodPost, "/v1/answers"}, {http.MethodPost, "/v1/answer/"}, {http.MethodPost, "/v1/files"},
		{http.MethodPost, "/v1/answer?key=1"}, {http.MethodPost, "/v1/%61nswer"}, {http.MethodPost, "/__control/v1/plan"},
	} {
		p := answering()
		if w, _ := call(t, p, c[0], c[1], nil); w.Code != http.StatusNotFound || len(p.seen) != 0 {
			t.Errorf("%s %s: %d, sent %d", c[0], c[1], w.Code, len(p.seen))
		}
	}
}

func TestAnAnswerThatCouldHandTheAgentTheKeyIsWithheld(t *testing.T) {
	for name, change := range map[string]func(*provider){
		"the key in the body":   func(p *provider) { p.status, p.body = 401, `{"error":"bad key `+key+`"}` },
		"the key in a header":   func(p *provider) { p.header.Set("Content-Type", "text/"+key) },
		"a redirect":            func(p *provider) { p.status = 302; p.header.Set("Location", "https://other.invalid/") },
		"an encoded body":       func(p *provider) { p.header.Set("Content-Encoding", "br") },
		"a body over the limit": func(p *provider) { p.body = strings.Repeat("a", maxBody+1) },
		"no answer":             func(p *provider) { p.err = errors.New("dial " + key) },
	} {
		p := answering()
		change(p)
		w, logs := call(t, p, http.MethodPost, "/v1/answer", nil)
		if w.Code != http.StatusBadGateway || strings.Contains(w.Body.String(), key) || w.Header().Get("Location") != "" || strings.Contains(logs, key) {
			t.Errorf("%s: %d %.80s %s", name, w.Code, w.Body, logs)
		}
	}
}

func TestAProvidersRefusalIsPassedOnAsItIs(t *testing.T) {
	p := answering()
	p.status, p.body = 429, `{"error":"slow down"}`
	p.header.Set("Retry-After", "7")
	if w, _ := call(t, p, http.MethodPost, "/v1/answer", nil); w.Code != 429 || w.Header().Get("Retry-After") != "7" || w.Body.String() != p.body {
		t.Fatalf("%d %v %s", w.Code, w.Header(), w.Body)
	}
}
