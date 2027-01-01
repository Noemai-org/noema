// Package wire is the fault proxy of the connector conformance suite (CON-13; REQ-TST-004, REQ-TST-012, REQ-ENV-005; AGENT-12). It sits between a connector and a real target and produces,
// on a real connection, the failures a real system produces and the target itself cannot: an answer held past the caller's deadline after the write committed, a connection dropped, a 429, a
// 503, a 200 whose body is an error, a changed shape, a changed contract version, a rejected credential, a stale read. A fault is the proxy's own and is never a branch in the connector.
//
// The effect names are the benchmark hostility proxy's (benchmark/hostility_proxy, README "Faults"; TIMEOUT_AFTER_COMMIT, DROP_RESPONSE, HTTP_5XX, HTTP_429, SERVICE_UNAVAILABLE,
// SCHEMA_DRIFT, STALE_READ and the FaultPlan v3 kinds). That proxy is a container with a fixed routes directory and an internal package of another module, so a `go test` cannot start it; this
// one is the same idea in 400 lines for the suite. Three effects are the suite's own and are proposals to the proxy's owner: OK_WITH_ERROR_BODY (a 200 whose body is an error), AUTH_REJECTED
// (401 without reaching the target) and CONTRACT_VERSION (the answer's contract version or result changed).
//
// The log holds the method, the path without the query, the effect, whether the request was forwarded and the status the caller saw: no header, no body, no key, no credential. A faulted
// response carries no marker of the proxy. Test-support only: nothing in the core imports it (a boundary test in conformance holds that). SYNTHETIC.
//
// May import: the standard library only.
package wire

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Effect is one fault the proxy can produce.
type Effect string

// The effects.
const (
	TimeoutAfterCommit  Effect = "TIMEOUT_AFTER_COMMIT"  // forwarded and applied; the answer is held delay_ms, then the connection is dropped
	TimeoutBeforeCommit Effect = "TIMEOUT_BEFORE_COMMIT" // not forwarded; the connection is held delay_ms, then dropped
	DropResponse        Effect = "DROP_RESPONSE"         // forwarded and applied; the connection is dropped at once
	RefuseBeforeCommit  Effect = "REFUSE_BEFORE_COMMIT"  // not forwarded; the connection is dropped at once
	HTTP429             Effect = "HTTP_429"              // 429, optional Retry-After; not forwarded
	ServiceUnavailable  Effect = "SERVICE_UNAVAILABLE"   // 503; not forwarded
	HTTP5xx             Effect = "HTTP_5XX"              // status 500 to 599; forwarded first when after_commit is true
	OKWithErrorBody     Effect = "OK_WITH_ERROR_BODY"    // 200 and an error body; forwarded first when commit is true
	AuthRejected        Effect = "AUTH_REJECTED"         // 401; not forwarded
	SchemaDrift         Effect = "SCHEMA_DRIFT"          // change rename (every key gets _v2) or retype (every number becomes a string)
	ContractVersion     Effect = "CONTRACT_VERSION"      // change version (schema_version becomes 2.0) or unknown_result (result becomes PARTIALLY_APPLIED)
	StaleRead           Effect = "STALE_READ"            // a GET is answered with the earlier answer of the same path and query, if the proxy has one
)

// Rule arms one effect. It matches a request by method ("" for any, "WRITE" for any but GET and HEAD) and a path fragment ("" for any). Count is how many matching requests it applies to; 0 is every matching request until Reset.
type Rule struct {
	Effect  Effect
	Method  string
	PathHas string
	Count   int
	Params  map[string]string
}

// Entry is one request that reached the proxy.
type Entry struct {
	Seq            int
	Method, Path   string
	Write          bool
	Effect         Effect // "" when no fault fired
	Forwarded      bool
	UpstreamStatus int
	Outcome        string // "answered" or "dropped"
	Status         int    // what the caller was told; 0 when the connection was dropped
}

type cached struct {
	status int
	header http.Header
	body   []byte
}

// Proxy is one running proxy in front of one upstream.
type Proxy struct {
	upstream *url.URL
	ln       net.Listener
	srv      *http.Server
	client   *http.Client
	mu       sync.Mutex
	idle     *sync.Cond
	inflight int
	rules    []*Rule
	entries  []*Entry
	lastGET  map[string]cached
}

// New starts a proxy on a loopback port in front of upstream (a base URL).
func New(upstream string) (*Proxy, error) {
	u, err := url.Parse(upstream)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, errors.New("wire: the upstream is not an http address")
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	p := &Proxy{upstream: u, ln: ln, lastGET: map[string]cached{},
		client: &http.Client{Timeout: 30 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }, Transport: &http.Transport{DisableKeepAlives: true}}}
	p.idle = sync.NewCond(&p.mu)
	p.srv = &http.Server{Handler: http.HandlerFunc(p.serve), ReadHeaderTimeout: 5 * time.Second}
	go func() { _ = p.srv.Serve(ln) }()
	return p, nil
}

// URL is the proxy's base URL; a connector is configured with it in place of the target's.
func (p *Proxy) URL() string { return "http://" + p.ln.Addr().String() }

// Close stops the proxy. Requests in flight are cut.
func (p *Proxy) Close() {
	_ = p.srv.Close()
	p.Wait()
}

// Wait blocks until every request the proxy is handling has finished, delayed ones included.
func (p *Proxy) Wait() {
	p.mu.Lock()
	defer p.mu.Unlock()
	for p.inflight > 0 {
		p.idle.Wait()
	}
}

var needParam = map[Effect][]string{TimeoutAfterCommit: {"delay_ms"}, TimeoutBeforeCommit: {"delay_ms"}, HTTP5xx: {"status"}, SchemaDrift: {"change"}, ContractVersion: {"change"}}

// Arm adds a rule. An effect the proxy does not produce, a missing parameter and a parameter out of range are refused: nothing is silently skipped.
func (p *Proxy) Arm(r Rule) error {
	switch r.Effect {
	case TimeoutAfterCommit, TimeoutBeforeCommit, DropResponse, RefuseBeforeCommit, HTTP429, ServiceUnavailable, HTTP5xx, OKWithErrorBody, AuthRejected, SchemaDrift, ContractVersion, StaleRead:
	default:
		return fmt.Errorf("wire: the effect %q is not one the proxy produces", r.Effect)
	}
	for _, name := range needParam[r.Effect] {
		if r.Params[name] == "" {
			return fmt.Errorf("wire: %s needs the parameter %s", r.Effect, name)
		}
	}
	switch r.Effect {
	case HTTP5xx:
		if s, err := strconv.Atoi(r.Params["status"]); err != nil || s < http.StatusInternalServerError || s > 599 {
			return errors.New("wire: HTTP_5XX status must be 500 to 599")
		}
	case TimeoutAfterCommit, TimeoutBeforeCommit:
		if d, err := strconv.Atoi(r.Params["delay_ms"]); err != nil || d < 1 || d > 60000 {
			return errors.New("wire: delay_ms must be 1 to 60000")
		}
	case SchemaDrift:
		if c := r.Params["change"]; c != "rename" && c != "retype" {
			return errors.New("wire: SCHEMA_DRIFT change must be rename or retype")
		}
	case ContractVersion:
		if c := r.Params["change"]; c != "version" && c != "unknown_result" {
			return errors.New("wire: CONTRACT_VERSION change must be version or unknown_result")
		}
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	cp := r
	p.rules = append(p.rules, &cp)
	return nil
}

// Reset removes every rule. The log stays.
func (p *Proxy) Reset() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.rules = nil
}

// Entries is a copy of the log.
func (p *Proxy) Entries() []Entry {
	p.mu.Lock()
	defer p.mu.Unlock()
	out := make([]Entry, len(p.entries))
	for i, e := range p.entries {
		out[i] = *e
	}
	return out
}

// Writes counts the write requests that reached the proxy and how many of them it forwarded to the target.
func (p *Proxy) Writes() (attempts, forwarded int) { return WritesIn(p.Entries()) }

// WritesIn counts the writes in a slice of entries (for a count since a mark).
func WritesIn(entries []Entry) (attempts, forwarded int) {
	for _, e := range entries {
		if e.Write {
			attempts++
			if e.Forwarded {
				forwarded++
			}
		}
	}
	return attempts, forwarded
}

// methodIs reports whether a request's method is the rule's. The rule's WRITE is every method but GET and HEAD.
func methodIs(rule, method string) bool {
	if rule == "WRITE" {
		return method != http.MethodGet && method != http.MethodHead
	}
	return rule == method
}

func (p *Proxy) take(method, path string) (Rule, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for i, r := range p.rules {
		if (r.Method != "" && !methodIs(r.Method, method)) || (r.PathHas != "" && !strings.Contains(path, r.PathHas)) {
			continue
		}
		out := *r
		if r.Count > 0 {
			r.Count--
			if r.Count == 0 {
				p.rules = append(p.rules[:i], p.rules[i+1:]...)
			}
		}
		return out, true
	}
	return Rule{}, false
}

var hop = map[string]bool{"Connection": true, "Keep-Alive": true, "Proxy-Authenticate": true, "Proxy-Authorization": true, "Te": true, "Trailer": true, "Transfer-Encoding": true, "Upgrade": true, "Content-Length": true}

type answer struct {
	status int
	header http.Header
	body   []byte
}

func (p *Proxy) forward(r *http.Request, body []byte) (answer, error) {
	req, err := http.NewRequestWithContext(context.Background(), r.Method, strings.TrimRight(p.upstream.String(), "/")+r.URL.RequestURI(), bytes.NewReader(body)) // #nosec G704 -- a conformance proxy that forwards only to the upstream the test names
	if err != nil {
		return answer{}, err
	}
	for k, v := range r.Header {
		if !hop[http.CanonicalHeaderKey(k)] {
			req.Header[k] = v
		}
	}
	res, err := p.client.Do(req) // #nosec G704 -- a conformance proxy that forwards only to the upstream the test names
	if err != nil {
		return answer{}, err
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, 4<<20))
	return answer{status: res.StatusCode, header: res.Header.Clone(), body: raw}, err
}

func (p *Proxy) serve(w http.ResponseWriter, r *http.Request) {
	p.mu.Lock()
	p.inflight++
	p.mu.Unlock()
	defer func() {
		p.mu.Lock()
		p.inflight--
		p.idle.Broadcast()
		p.mu.Unlock()
	}()
	body, _ := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	write := r.Method != http.MethodGet && r.Method != http.MethodHead
	rule, fired := p.take(r.Method, r.URL.Path)
	p.mu.Lock()
	e := &Entry{Seq: len(p.entries) + 1, Method: r.Method, Path: r.URL.Path, Write: write}
	if fired {
		e.Effect = rule.Effect
	}
	p.entries = append(p.entries, e)
	p.mu.Unlock()
	record := func(f func(*Entry)) {
		p.mu.Lock()
		defer p.mu.Unlock()
		f(e)
	}
	pass := func(a answer, fwd bool) {
		record(func(e *Entry) { e.Forwarded, e.UpstreamStatus = fwd, a.status })
	}
	send := func(a answer) {
		for k, v := range a.header {
			if !hop[http.CanonicalHeaderKey(k)] {
				w.Header()[k] = v
			}
		}
		w.Header().Set("Content-Length", strconv.Itoa(len(a.body)))
		w.WriteHeader(a.status)
		_, _ = w.Write(a.body)
		record(func(e *Entry) { e.Outcome, e.Status = "answered", a.status })
	}
	drop := func() {
		record(func(e *Entry) { e.Outcome = "dropped" })
		if h, ok := w.(http.Hijacker); ok {
			if conn, _, err := h.Hijack(); err == nil {
				_ = conn.Close()
				return
			}
		}
		panic(http.ErrAbortHandler)
	}
	hold := func(ms string) bool { // false when the caller gave up first
		d, _ := strconv.Atoi(ms)
		select {
		case <-time.After(time.Duration(d) * time.Millisecond):
			return true
		case <-r.Context().Done():
			return false
		}
	}
	plain := func(status int, h http.Header, b string) answer {
		hh := http.Header{"Content-Type": {"application/json"}}
		for k, v := range h {
			hh[k] = v
		}
		return answer{status: status, header: hh, body: []byte(b)}
	}
	live := func() (answer, bool) {
		a, err := p.forward(r, body)
		if err != nil {
			pass(answer{}, false)
			return answer{}, false
		}
		pass(a, true)
		return a, true
	}
	switch {
	case !fired:
		a, ok := live()
		if !ok {
			send(plain(http.StatusBadGateway, nil, `{"error":"upstream unreachable"}`))
			return
		}
		if r.Method == http.MethodGet {
			p.mu.Lock()
			p.lastGET[r.URL.RequestURI()] = cached{a.status, a.header, a.body}
			p.mu.Unlock()
		}
		send(a)
		return
	case rule.Effect == TimeoutAfterCommit:
		if _, ok := live(); ok {
			hold(rule.Params["delay_ms"])
		}
		drop()
	case rule.Effect == TimeoutBeforeCommit:
		hold(rule.Params["delay_ms"])
		drop()
	case rule.Effect == DropResponse:
		live()
		drop()
	case rule.Effect == RefuseBeforeCommit:
		drop()
	case rule.Effect == HTTP429:
		h := http.Header{}
		if s := rule.Params["retry_after_seconds"]; s != "" {
			h.Set("Retry-After", s)
		}
		send(plain(http.StatusTooManyRequests, h, `{"error":"rate limited"}`))
	case rule.Effect == ServiceUnavailable:
		send(plain(http.StatusServiceUnavailable, nil, `{"error":"unavailable"}`))
	case rule.Effect == AuthRejected:
		send(plain(http.StatusUnauthorized, nil, `{"error":"unauthorized"}`))
	case rule.Effect == HTTP5xx:
		if rule.Params["after_commit"] == "true" {
			live()
		}
		status, _ := strconv.Atoi(rule.Params["status"])
		send(plain(status, nil, `{"error":"server error"}`))
	case rule.Effect == OKWithErrorBody:
		if rule.Params["commit"] == "true" {
			live()
		}
		send(plain(http.StatusOK, nil, `{"error":"internal error","errors":[{"code":"E500","message":"the command could not be completed"}],"success":false}`))
	case rule.Effect == StaleRead:
		p.mu.Lock()
		c, ok := p.lastGET[r.URL.RequestURI()]
		p.mu.Unlock()
		if ok && r.Method == http.MethodGet {
			record(func(e *Entry) { e.Forwarded = false })
			send(answer{status: c.status, header: c.header, body: c.body})
			return
		}
		a, ok := live()
		if !ok {
			send(plain(http.StatusBadGateway, nil, `{"error":"upstream unreachable"}`))
			return
		}
		send(a)
	case rule.Effect == SchemaDrift || rule.Effect == ContractVersion:
		a, ok := live()
		if !ok {
			send(plain(http.StatusBadGateway, nil, `{"error":"upstream unreachable"}`))
			return
		}
		a.body = rewrite(rule, a.body)
		send(a)
	}
}

// rewrite changes the shape of a JSON answer the way a silent producer change would. A body that is not JSON is left as it is.
func rewrite(r Rule, raw []byte) []byte {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var v any
	if dec.Decode(&v) != nil {
		return raw
	}
	switch {
	case r.Effect == SchemaDrift && r.Params["change"] == "rename":
		v = renameKeys(v)
	case r.Effect == SchemaDrift:
		v = numbersToStrings(v)
	case r.Effect == ContractVersion:
		if m, ok := v.(map[string]any); ok {
			if r.Params["change"] == "version" {
				if _, has := m["schema_version"]; has {
					m["schema_version"] = "2.0"
				}
			} else if _, has := m["result"]; has {
				m["result"] = "PARTIALLY_APPLIED"
			}
		}
	}
	out, err := json.Marshal(v)
	if err != nil {
		return raw
	}
	return out
}

func renameKeys(v any) any {
	switch t := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(t))
		for k, x := range t {
			out[k+"_v2"] = renameKeys(x)
		}
		return out
	case []any:
		for i := range t {
			t[i] = renameKeys(t[i])
		}
	}
	return v
}

func numbersToStrings(v any) any {
	switch t := v.(type) {
	case json.Number:
		return t.String()
	case map[string]any:
		for k, x := range t {
			t[k] = numbersToStrings(x)
		}
	case []any:
		for i := range t {
			t[i] = numbersToStrings(t[i])
		}
	}
	return v
}
