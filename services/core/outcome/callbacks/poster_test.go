package callbacks_test

// ING-23 (R27, R37; REQ-SEC-009, REQ-API-006; INV-29): the production poster sends only through platform/egress, only to the address of the tenant it is handed, never follows a redirect
// and never reads more of a reply than the cap. All data is SYNTHETIC (AGENT-25).

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/Noemai-org/noema/services/core/outcome/callbacks"
	"github.com/Noemai-org/noema/services/core/platform/egress"
)

type fakeEndpoints map[string]string

func (e fakeEndpoints) CallbackURL(_ context.Context, tenant string) (string, error) {
	u, ok := e[tenant]
	if !ok {
		return "", errors.New("no callback address for the tenant")
	}
	return u, nil
}

type fakeGuard struct {
	refuse map[string]bool
	seen   []string
}

func (g *fakeGuard) Resolve(_ context.Context, raw string) error {
	g.seen = append(g.seen, raw)
	if g.refuse[raw] {
		return egress.ErrEgressDenied
	}
	return nil
}

type endless struct{ read atomic.Int64 }

func (e *endless) Read(p []byte) (int, error) { e.read.Add(int64(len(p))); return len(p), nil }
func (e *endless) Close() error               { return nil }

type fakeDoer struct {
	reqs []*http.Request
	resp func(*http.Request) *http.Response
}

func (d *fakeDoer) Do(r *http.Request) (*http.Response, error) {
	d.reqs = append(d.reqs, r)
	return d.resp(r), nil
}

func poster(t *testing.T, g *fakeGuard, d *fakeDoer, max int64) *callbacks.EgressPoster {
	t.Helper()
	p, err := callbacks.NewEgressPoster(g, fakeEndpoints{"ten_A": "https://hooks-a.example.test/cb", "ten_B": "https://hooks-b.example.test/cb"}, d, max)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func okResp(*http.Request) *http.Response {
	return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(""))}
}

// Tenant-scoped: the address comes from the tenant id and from nowhere else; a tenant with no address gets no request.
func TestThePosterSendsToTheHandedTenantsAddressOnly(t *testing.T) {
	g, d := &fakeGuard{}, &fakeDoer{resp: okResp}
	p := poster(t, g, d, 1024)
	if _, err := p.Post(context.Background(), "ten_A", []byte(`{}`)); err != nil {
		t.Fatal(err)
	}
	if _, err := p.Post(context.Background(), "ten_B", []byte(`{}`)); err != nil {
		t.Fatal(err)
	}
	if d.reqs[0].URL.Host != "hooks-a.example.test" || d.reqs[1].URL.Host != "hooks-b.example.test" {
		t.Errorf("hosts %s, %s; want each tenant's own", d.reqs[0].URL.Host, d.reqs[1].URL.Host)
	}
	if _, err := p.Post(context.Background(), "ten_C", []byte(`{}`)); err == nil || len(d.reqs) != 2 {
		t.Errorf("a tenant with no callback address got a request (err %v, %d requests)", err, len(d.reqs))
	}
	if d.reqs[0].Method != "POST" || d.reqs[0].Header.Get("Content-Type") != "application/json" {
		t.Errorf("method %s, content type %q", d.reqs[0].Method, d.reqs[0].Header.Get("Content-Type"))
	}
}

// The egress guard decides before anything is sent: a refusal means the client is never called.
func TestTheEgressGuardIsAskedBeforeEveryPost(t *testing.T) {
	g, d := &fakeGuard{refuse: map[string]bool{"https://hooks-a.example.test/cb": true}}, &fakeDoer{resp: okResp}
	p := poster(t, g, d, 1024)
	_, err := p.Post(context.Background(), "ten_A", []byte(`{}`))
	if !errors.Is(err, egress.ErrEgressDenied) || len(d.reqs) != 0 {
		t.Fatalf("err %v, %d requests; want the guard's refusal and no request", err, len(d.reqs))
	}
	if _, err := p.Post(context.Background(), "ten_B", []byte(`{}`)); err != nil || len(g.seen) != 2 {
		t.Errorf("the guard was asked %d times for two posts (err %v)", len(g.seen), err)
	}
}

// A 3xx is returned as the status; the poster never issues a second request to a Location.
func TestARedirectIsReturnedAndNeverFollowed(t *testing.T) {
	g := &fakeGuard{}
	d := &fakeDoer{resp: func(*http.Request) *http.Response {
		return &http.Response{StatusCode: 302, Header: http.Header{"Location": {"https://elsewhere.example.test/"}}, Body: io.NopCloser(strings.NewReader(""))}
	}}
	status, err := poster(t, g, d, 1024).Post(context.Background(), "ten_A", []byte(`{}`))
	if err != nil || status != 302 || len(d.reqs) != 1 {
		t.Fatalf("status %d, err %v, %d requests; want 302 and one request", status, err, len(d.reqs))
	}
}

// R27: a response-size cap. The poster reads at most the cap of a reply and then drops it.
func TestTheResponseIsReadUpToTheCapOnly(t *testing.T) {
	body := &endless{}
	d := &fakeDoer{resp: func(*http.Request) *http.Response { return &http.Response{StatusCode: 200, Body: body} }}
	status, err := poster(t, &fakeGuard{}, d, 4096).Post(context.Background(), "ten_A", []byte(`{}`))
	if err != nil || status != 200 {
		t.Fatalf("status %d, err %v", status, err)
	}
	if n := body.read.Load(); n > 4096+512 {
		t.Errorf("read %d bytes of an endless reply; want about the cap (4096)", n)
	}
}

func TestThePosterNeedsItsPortsAndACap(t *testing.T) {
	if _, err := callbacks.NewEgressPoster(nil, fakeEndpoints{}, &fakeDoer{}, 1); err == nil {
		t.Error("no guard accepted")
	}
	if _, err := callbacks.NewEgressPoster(&fakeGuard{}, nil, &fakeDoer{}, 1); err == nil {
		t.Error("no endpoints accepted")
	}
	if _, err := callbacks.NewEgressPoster(&fakeGuard{}, fakeEndpoints{}, nil, 1); err == nil {
		t.Error("no client accepted")
	}
	if _, err := callbacks.NewEgressPoster(&fakeGuard{}, fakeEndpoints{}, &fakeDoer{}, 0); err == nil {
		t.Error("a response cap of zero accepted: it is a config field with no default")
	}
}
