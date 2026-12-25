package opsclient_test

// UI-08 slice 2 (REQ-SEC-004, REQ-SEC-006, REQ-TRU-017; INV-12, INV-16; A2021, A2023): the console's only way to write is the ops process over mutual TLS. The client sends the person's own token and the
// action's one-time ID and nothing that names a tenant or a person in a body; it reads the ops answers from a closed set; it never follows a redirect and never retries a write. SYNTHETIC.

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/console/opsclient"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/operatoraction"
)

const tenant = "ten_bench1"
const oneTime = "ota_AAAAAAAAAAAAAAAAAAAAAA"

var fixedNow = time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC) // SYNTHETIC: every certificate here is valid around it, and both ends check at it

type seen struct {
	method, path, auth, id, ctype, body string
	cn                                  string
}

type fakeOps struct {
	t      *testing.T
	srv    *httptest.Server
	mu     sync.Mutex
	calls  []seen
	status int
	body   string
}

func (f *fakeOps) got() []seen {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]seen(nil), f.calls...)
}

func ca(t *testing.T, name string) (*x509.Certificate, *ecdsa.PrivateKey) {
	t.Helper()
	k, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	tpl := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: name}, NotBefore: fixedNow.Add(-time.Hour), NotAfter: fixedNow.Add(time.Hour), IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign}
	der, _ := x509.CreateCertificate(rand.Reader, tpl, tpl, &k.PublicKey, k)
	c, _ := x509.ParseCertificate(der)
	return c, k
}

func leaf(t *testing.T, issuer *x509.Certificate, ik *ecdsa.PrivateKey, cn string, usage x509.ExtKeyUsage) tls.Certificate {
	t.Helper()
	k, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	tpl := &x509.Certificate{SerialNumber: big.NewInt(2), Subject: pkix.Name{CommonName: cn}, NotBefore: fixedNow.Add(-time.Minute), NotAfter: fixedNow.Add(time.Hour), ExtKeyUsage: []x509.ExtKeyUsage{usage}, DNSNames: []string{"localhost"}, IPAddresses: []net.IP{net.ParseIP("127.0.0.1")}}
	der, _ := x509.CreateCertificate(rand.Reader, tpl, issuer, &k.PublicKey, ik)
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: k}
}

type world struct {
	f      *fakeOps
	client *opsclient.Client
}

func newWorld(t *testing.T) *world {
	t.Helper()
	opCA, opKey := ca(t, "synthetic operator CA")
	srvCA, srvKey := ca(t, "synthetic server CA")
	f := &fakeOps{t: t, status: 200, body: `{}`}
	clients := x509.NewCertPool()
	clients.AddCert(opCA)
	f.srv = httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		cn := ""
		if r.TLS != nil && len(r.TLS.PeerCertificates) > 0 {
			cn = r.TLS.PeerCertificates[0].Subject.CommonName
		}
		f.mu.Lock()
		f.calls = append(f.calls, seen{r.Method, r.URL.Path, r.Header.Get("Authorization"), r.Header.Get("Noema-Action-Id"), r.Header.Get("Content-Type"), string(b), cn})
		st, body := f.status, f.body
		f.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(st)
		_, _ = w.Write([]byte(body))
	}))
	f.srv.TLS = &tls.Config{Time: func() time.Time { return fixedNow }, ClientAuth: tls.RequireAndVerifyClientCert, ClientCAs: clients, Certificates: []tls.Certificate{leaf(t, srvCA, srvKey, "ops", x509.ExtKeyUsageServerAuth)}}
	f.srv.StartTLS()
	t.Cleanup(f.srv.Close)
	roots := x509.NewCertPool()
	roots.AddCert(srvCA)
	cl, err := opsclient.New(opsclient.Config{BaseURL: f.srv.URL, TenantID: tenant, Roots: roots, Cert: leaf(t, opCA, opKey, "console-synthetic", x509.ExtKeyUsageClientAuth), Timeout: 5 * time.Second, Clock: clock.NewManual(fixedNow)})
	if err != nil {
		t.Fatal(err)
	}
	return &world{f: f, client: cl}
}

func modeReq() contracts.ModeChangeRequestV1 {
	return contracts.ModeChangeRequestV1{SchemaVersion: "1.0", CapabilityId: "tst.cap.example_write", ExpectedVersion: 3, ReadEnabled: true, WriteMode: "SHADOW"}
}

func TestAModeChangeCarriesThePersonsTokenTheOneTimeIDAndTheRequestAndNothingMore(t *testing.T) { // A2021, INV-12
	w := newWorld(t)
	w.f.body = `{"mode_change":"applied","version":4,"change":"LOWER","effective_mode":"SHADOW","capped_by":["TIER"]}`
	a, err := w.client.ModeChange(t.Context(), "aaa.bbb.ccc", oneTime, modeReq())
	if err != nil || !a.Applied || a.Version != 4 || a.Change != "LOWER" || a.EffectiveMode != "SHADOW" || len(a.CappedBy) != 1 {
		t.Fatalf("%+v %v", a, err)
	}
	got := w.f.got()
	if len(got) != 1 || got[0].method != "POST" || got[0].path != "/v1/ops/tenants/"+tenant+"/modes" || got[0].auth != "Bearer aaa.bbb.ccc" || got[0].id != oneTime || got[0].ctype != "application/json" || got[0].cn != "console-synthetic" {
		t.Fatalf("%+v", got)
	}
	var body map[string]any
	if json.Unmarshal([]byte(got[0].body), &body) != nil || len(body) != 6 || body["capability_id"] != "tst.cap.example_write" || body["expected_version"] != float64(3) {
		t.Fatalf("body %s", got[0].body)
	}
	for _, leak := range []string{"tenant", "principal", "token", "ota_"} {
		if strings.Contains(got[0].body, leak) {
			t.Errorf("the body names %q", leak)
		}
	}
}

func TestEveryRefusalCodeOfTheOpsProcessIsReadAndAnUnknownOneIsNotTrusted(t *testing.T) { // closed set, INV-16
	for status, code := range map[int]string{403: "STEP_UP_REQUIRED", 409: "TOKEN_REPLAYED"} {
		w := newWorld(t)
		w.f.status, w.f.body = status, `{"error":"refused","code":"`+code+`","reason":"a sentence that is never shown"}`
		a, err := w.client.ModeChange(t.Context(), "aaa.bbb.ccc", oneTime, modeReq())
		if err != nil || a.Applied || a.RefusedCode != code {
			t.Errorf("%d: %+v %v", status, a, err)
		}
	}
	w := newWorld(t)
	w.f.status, w.f.body = 409, `{"error":"refused","code":"SOMETHING_NEW","reason":"x"}`
	if _, err := w.client.ModeChange(t.Context(), "aaa.bbb.ccc", oneTime, modeReq()); err == nil {
		t.Fatal("a code outside the closed set was read as an answer")
	}
	for _, c := range []struct {
		status int
		body   string
	}{{401, `{"error":"not_authenticated"}`}, {500, `{"error":"internal"}`}, {200, `not json`}, {200, `{"mode_change":"applied"}`}, {200, `{}`}, {302, ``}} {
		w := newWorld(t)
		w.f.status, w.f.body = c.status, c.body
		a, err := w.client.ModeChange(t.Context(), "aaa.bbb.ccc", oneTime, modeReq())
		if a.Applied || (c.status == 401 && (err != nil || a.RefusedCode != "NOT_PERMITTED")) || (c.status != 401 && err == nil) {
			t.Errorf("%d %q: %+v %v", c.status, c.body, a, err)
		}
	}
}

func TestAWriteIsNeverRetriedAndARedirectIsNeverFollowed(t *testing.T) { // A2021: a second call would be a second action
	w := newWorld(t)
	w.f.status, w.f.body = 503, `{"error":"internal"}`
	if _, err := w.client.ModeChange(t.Context(), "aaa.bbb.ccc", oneTime, modeReq()); err == nil {
		t.Fatal("a 503 was an answer")
	}
	if n := len(w.f.got()); n != 1 {
		t.Fatalf("%d calls for one write", n)
	}
	w = newWorld(t)
	w.f.status = 307
	if _, err := w.client.Brake(t.Context(), "aaa.bbb.ccc", oneTime, operatoraction.BrakeEngage, "tenant", ""); err == nil || len(w.f.got()) != 1 {
		t.Fatalf("a redirect: %v, %d calls", err, len(w.f.got()))
	}
}

func TestTheBrakeRoutesAreTheTenantsAndTheScopesAndAReleaseIsTheClearRoute(t *testing.T) { // A2023
	for name, c := range map[string]struct {
		kind       operatoraction.Kind
		scope, key string
		path       string
		reply      string
	}{
		"stop":              {operatoraction.BrakeEngage, "tenant", "", "/kill-switch:set", `{"kill_switch":true}`},
		"release":           {operatoraction.BrakeClear, "tenant", "", "/kill-switch:clear", `{"kill_switch":false}`},
		"stop capability":   {operatoraction.BrakeEngage, "capability", "tst.cap.example_write", "/brakes/capability/tst.cap.example_write:engage", `{"kill_switch":true,"scope":"CAPABILITY"}`},
		"release principal": {operatoraction.BrakeClear, "principal", "usr_p1", "/brakes/principal/usr_p1:clear", `{"kill_switch":false,"scope":"PRINCIPAL"}`},
	} {
		w := newWorld(t)
		w.f.body = c.reply
		a, err := w.client.Brake(t.Context(), "aaa.bbb.ccc", oneTime, c.kind, c.scope, c.key)
		got := w.f.got()
		if err != nil || !a.Applied || len(got) != 1 || got[0].path != "/v1/ops/tenants/"+tenant+c.path || got[0].auth != "Bearer aaa.bbb.ccc" || got[0].id != oneTime || got[0].body != "" {
			t.Errorf("%s: %+v %v %+v", name, a, err, got)
		}
	}
	w := newWorld(t)
	if _, err := w.client.Brake(t.Context(), "aaa.bbb.ccc", oneTime, operatoraction.ModeChange, "tenant", ""); err == nil || len(w.f.got()) != 0 {
		t.Fatal("a mode change was sent as a brake")
	}
	if _, err := w.client.Brake(t.Context(), "aaa.bbb.ccc", oneTime, operatoraction.BrakeEngage, "capability", "../../x"); err == nil || len(w.f.got()) != 0 {
		t.Fatal("a scope key that is not one was sent")
	}
}

func TestThePreviewAndTheFactsAreReadsWithTheCertificateAloneAndNoToken(t *testing.T) { // A2025
	w := newWorld(t)
	w.f.body = `{"seen":3,"before":"SHADOW","before_effective":"SHADOW","change":"RAISE","after":"ASSISTED","after_effective":"SHADOW","capped_by":["TIER"],"fresh_login_required":true,"refusal":null}`
	p, err := w.client.Preview(t.Context(), modeReq())
	if err != nil || p.Seen != 3 || p.Change != "RAISE" || !p.FreshLoginRequired || p.Refusal != nil {
		t.Fatalf("%+v %v", p, err)
	}
	w.f.body = `{"as_of":"2026-12-25T10:00:00Z","capabilities":[{"capability_id":"tst.cap.example_write","label":"Example write"}]}`
	f, err := w.client.Facts(t.Context())
	if err != nil || len(f.Capabilities) != 1 {
		t.Fatalf("%+v %v", f, err)
	}
	for _, c := range w.f.got() {
		if c.auth != "" || c.id != "" {
			t.Errorf("a read carried a token or an action id: %+v", c)
		}
	}
	w.f.body = `{"seen":3,"unknown_member":1}`
	if _, err := w.client.Preview(t.Context(), modeReq()); err == nil {
		t.Fatal("an answer with a member nobody defined was read")
	}
}

func TestTheClientRefusesToBeBuiltWithoutItsPartsAndAnOpsServerThatIsNotTheCAsIsNotTalkedTo(t *testing.T) {
	w := newWorld(t)
	other := x509.NewCertPool()
	oc, _ := ca(t, "another CA")
	other.AddCert(oc)
	if _, err := opsclient.New(opsclient.Config{BaseURL: "http://insecure.invalid", TenantID: tenant, Roots: other, Timeout: time.Second, Clock: clock.NewManual(fixedNow)}); err == nil {
		t.Fatal("a plain http address was accepted")
	}
	if _, err := opsclient.New(opsclient.Config{BaseURL: w.f.srv.URL, TenantID: "bad", Roots: other, Timeout: time.Second, Clock: clock.NewManual(fixedNow), Cert: tls.Certificate{Certificate: [][]byte{{1}}}}); err == nil {
		t.Fatal("a tenant that is not an ID was accepted")
	}
	cl, err := opsclient.New(opsclient.Config{BaseURL: w.f.srv.URL, TenantID: tenant, Roots: other, Cert: leafFor(t), Timeout: 2 * time.Second, Clock: clock.NewManual(fixedNow)})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := cl.Facts(t.Context()); err == nil || len(w.f.got()) != 0 {
		t.Fatalf("a server of another CA was talked to: %v", err)
	}
}

func leafFor(t *testing.T) tls.Certificate {
	c, k := ca(t, "x")
	return leaf(t, c, k, "c", x509.ExtKeyUsageClientAuth)
}

// UI-08 slice 3 (EXE-18; A1891, A2021): the opening of one handoff is a POST with no body to the handoff's own path, the person's own token and the action's one-time ID, and the answer is read against
// a closed set.
const handoffTok = "aaa.bbb.ccc"

func TestTheOpeningOfAHandoffIsAPostWithNoBodyTheTokenAndTheOneTimeID(t *testing.T) {
	w := newWorld(t)
	w.f.body = `{"handoff":"opened","handoff_ref":"hof_01A","opened_by":"operator:usr_opsone","opened_at":"2026-12-25T10:00:01.5Z","first":true}`
	a, err := w.client.OpenHandoff(t.Context(), handoffTok, oneTime, "hof_01A")
	if err != nil || !a.Opened || a.Ref != "hof_01A" || a.By != "operator:usr_opsone" || !a.First || a.At.Format(time.RFC3339Nano) != "2026-12-25T10:00:01.5Z" {
		t.Fatalf("%+v %v", a, err)
	}
	c := w.f.got()
	if len(c) != 1 || c[0].method != "POST" || c[0].path != "/v1/ops/tenants/"+tenant+"/handoffs/hof_01A/open" || c[0].auth != "Bearer "+handoffTok || c[0].id != oneTime || c[0].body != "" {
		t.Errorf("%+v", c)
	}
	w.f.body = `{"handoff":"opened","handoff_ref":"hof_01A","opened_by":"operator:usr_opstwo","opened_at":"2026-12-25T09:00:00Z","first":false}`
	if a, err := w.client.OpenHandoff(t.Context(), handoffTok, oneTime, "hof_01A"); err != nil || !a.Opened || a.First || a.By != "operator:usr_opstwo" {
		t.Errorf("a second opening: %+v %v", a, err)
	}
}

func TestEachAnswerOfTheOpenRouteIsOneClosedCodeAndAnythingElseIsUnavailable(t *testing.T) {
	for name, c := range map[string]struct {
		status int
		body   string
		code   string
		fault  bool
	}{
		"not permitted":         {403, `{"error":"refused","code":"NOT_PERMITTED","reason":"x"}`, "NOT_PERMITTED", false},
		"another action":        {403, `{"error":"refused","code":"TOKEN_NOT_FOR_REQUEST","reason":"x"}`, "TOKEN_NOT_FOR_REQUEST", false},
		"replayed":              {409, `{"error":"refused","code":"TOKEN_REPLAYED","reason":"x"}`, "TOKEN_REPLAYED", false},
		"shadow":                {409, `{"error":"refused","code":"HANDOFF_IN_SHADOW","reason":"x"}`, "HANDOFF_IN_SHADOW", false},
		"not openable":          {409, `{"error":"refused","code":"HANDOFF_NOT_OPENABLE","reason":"x"}`, "HANDOFF_NOT_OPENABLE", false},
		"not found":             {404, `{"error":"not_found"}`, "NOT_FOUND", false},
		"token refused":         {401, `{"error":"not_authenticated"}`, "NOT_PERMITTED", false},
		"a fault":               {500, `{"error":"internal"}`, "", true},
		"an unknown code":       {409, `{"error":"refused","code":"SOMETHING","reason":"x"}`, "", true},
		"shadow code on a 403":  {403, `{"error":"refused","code":"HANDOFF_IN_SHADOW","reason":"x"}`, "", true},
		"not found with a code": {404, `{"error":"refused","code":"NOT_PERMITTED"}`, "", true},
		"success, extra member": {200, `{"handoff":"opened","handoff_ref":"hof_01A","opened_by":"operator:usr_opsone","opened_at":"2026-12-25T10:00:01Z","first":true,"x":1}`, "", true},
		"success, not opened":   {200, `{"handoff":"queued","handoff_ref":"hof_01A","opened_by":"operator:usr_opsone","opened_at":"2026-12-25T10:00:01Z","first":true}`, "", true},
		"success, no first":     {200, `{"handoff":"opened","handoff_ref":"hof_01A","opened_by":"operator:usr_opsone","opened_at":"2026-12-25T10:00:01Z"}`, "", true},
		"success, bad person":   {200, `{"handoff":"opened","handoff_ref":"hof_01A","opened_by":"someone","opened_at":"2026-12-25T10:00:01Z","first":true}`, "", true},
	} {
		w := newWorld(t)
		w.f.status, w.f.body = c.status, c.body
		a, err := w.client.OpenHandoff(t.Context(), handoffTok, oneTime, "hof_01A")
		if c.fault {
			if err == nil {
				t.Errorf("%s: %+v", name, a)
			}
			continue
		}
		if err != nil || a.Opened || a.RefusedCode != c.code {
			t.Errorf("%s: %+v %v, want %s", name, a, err, c.code)
		}
	}
}

func TestWhatIsNotAHandoffATokenOrAOneTimeIDIsNeverSent(t *testing.T) {
	w := newWorld(t)
	for _, c := range [][3]string{{handoffTok, oneTime, "case_1"}, {handoffTok, oneTime, "hof_01A/../x"}, {"x", oneTime, "hof_01A"}, {handoffTok, "id", "hof_01A"}, {"a b.c.d", oneTime, "hof_01A"}} {
		if _, err := w.client.OpenHandoff(t.Context(), c[0], c[1], c[2]); err == nil {
			t.Errorf("%q was sent", c)
		}
	}
	if len(w.f.got()) != 0 {
		t.Error("the ops process was called for input that is not valid")
	}
}
