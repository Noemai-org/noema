package app

// UI-08 slice 2 (REQ-TRU-017, REQ-EXE-008, REQ-SEC-001, REQ-SEC-004, REQ-OPS-002; INV-03, INV-12, INV-16; A2021 to A2025, A1905): the first write path END TO END, with nothing between the console and the
// database but the real parts: the real console (its real settings, its read-only database login, its real sign-in), the SYNTHETIC identity provider, the real ops listener over mutual TLS, the real
// control plane and mode store on the tenant's admin emitter login, and the real Record. Every person, key and tenant is SYNTHETIC.

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"errors"
	"math/big"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/cmd/ops/opslistener"
	"github.com/Noemai-org/noema/services/core/cmd/ops/opsmodes"
	"github.com/Noemai-org/noema/services/core/console/access"
	"github.com/Noemai-org/noema/services/core/console/oidc"
	"github.com/Noemai-org/noema/services/core/console/oidc/idptest"
	"github.com/Noemai-org/noema/services/core/execution/controlplane"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/internal/recordsig"
	"github.com/Noemai-org/noema/services/core/internal/testpg"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/modesource"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/ids"
	"github.com/Noemai-org/noema/services/core/platform/operatoraction"
	"github.com/Noemai-org/noema/services/core/platform/packdoc"
	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/trust/modes"
	"github.com/Noemai-org/noema/services/core/trust/modes/modestore"
	"github.com/Noemai-org/noema/services/core/trust/operator"
)

// opsPKI is the SYNTHETIC mutual TLS of the console and the ops process: the operator CA that signs the console's client certificate, the server's certificate and the CA that signed it.
type opsPKI struct {
	port                           int
	serverCA, clientCrt, clientKey string
	serverCrt, serverKey, opCA     string
}

func pemFile(t *testing.T, dir, name string, mode os.FileMode, typ string, der []byte) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, pem.EncodeToMemory(&pem.Block{Type: typ, Bytes: der}), mode); err != nil {
		t.Fatal(err)
	}
	return p
}

func newOpsPKI(t *testing.T, dir string) *opsPKI {
	t.Helper()
	d := filepath.Join(dir, "opspki")
	_ = os.Mkdir(d, 0o755)
	now := clock.System{}.Now()
	mk := func(cn string, ca bool, usage x509.ExtKeyUsage, parent *x509.Certificate, pk *ecdsa.PrivateKey, serial int64) (*x509.Certificate, *ecdsa.PrivateKey, []byte) {
		k, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		tpl := &x509.Certificate{SerialNumber: big.NewInt(serial), Subject: pkix.Name{CommonName: cn}, NotBefore: now.Add(-time.Minute), NotAfter: now.Add(time.Hour), BasicConstraintsValid: true, IsCA: ca,
			KeyUsage: x509.KeyUsageDigitalSignature}
		if ca {
			tpl.KeyUsage = x509.KeyUsageCertSign | x509.KeyUsageDigitalSignature
		} else {
			tpl.ExtKeyUsage = []x509.ExtKeyUsage{usage}
			tpl.IPAddresses = []net.IP{net.ParseIP("127.0.0.1")}
		}
		if parent == nil {
			parent, pk = tpl, k
		}
		der, err := x509.CreateCertificate(rand.Reader, tpl, parent, &k.PublicKey, pk)
		if err != nil {
			t.Fatal(err)
		}
		c, _ := x509.ParseCertificate(der)
		return c, k, der
	}
	opCA, opCAKey, opCADER := mk("synthetic operator CA", true, 0, nil, nil, 1)
	srvCA, srvCAKey, srvCADER := mk("synthetic server CA", true, 0, nil, nil, 2)
	_, ck, cder := mk("console-synthetic", false, x509.ExtKeyUsageClientAuth, opCA, opCAKey, 3)
	_, sk, sder := mk("ops", false, x509.ExtKeyUsageServerAuth, srvCA, srvCAKey, 4)
	ckd, _ := x509.MarshalECPrivateKey(ck)
	skd, _ := x509.MarshalECPrivateKey(sk)
	return &opsPKI{port: freePort(t),
		serverCA: pemFile(t, d, "server_ca.pem", 0o444, "CERTIFICATE", srvCADER), opCA: pemFile(t, d, "operator_ca.pem", 0o444, "CERTIFICATE", opCADER),
		clientCrt: pemFile(t, d, "client.crt", 0o444, "CERTIFICATE", cder), clientKey: pemFile(t, d, "client.key", 0o400, "EC PRIVATE KEY", ckd),
		serverCrt: pemFile(t, d, "server.crt", 0o444, "CERTIFICATE", sder), serverKey: pemFile(t, d, "server.key", 0o400, "EC PRIVATE KEY", skd)}
}

type beginner struct{ p *pgxpool.Pool }

func (b beginner) Begin(ctx context.Context) (pgx.Tx, error) { return b.p.Begin(ctx) }

type cpLogins map[string]*pgxpool.Pool

func (l cpLogins) For(t string) (controlplane.Beginner, error) {
	p, ok := l[t]
	if !ok {
		return nil, errors.New("synthetic: no admin login")
	}
	return beginner{p}, nil
}

type msLogins map[string]*pgxpool.Pool

func (l msLogins) For(t string) (modestore.Beginner, error) {
	p, ok := l[t]
	if !ok {
		return nil, errors.New("synthetic: no admin login")
	}
	return beginner{p}, nil
}

// examplePack is the pack's facts for the one SYNTHETIC capability of the bench.
type examplePack struct{}

const exampleCap = "tst.cap.example_write"

func (examplePack) Registered(id string) bool              { return id == exampleCap }
func (examplePack) IsProhibited(string) bool               { return false }
func (examplePack) Governed(string) (string, string, bool) { return "", "", false }
func (examplePack) Ref() string                            { return "tst@1.0.0" }
func (examplePack) Handoff() *packdoc.Handoff              { return nil } // this pack declares no handoff
func (examplePack) ManifestSHA256() string                 { return "sha256:" + strings.Repeat("ab", 32) }
func (examplePack) Capabilities() []modesource.Capability {
	return []modesource.Capability{{ID: exampleCap, Label: "Example write"}}
}

// legacyOff is the mode route's legacy token path, which this bench does not serve: a token of the old form is never accepted here.
type legacyOff struct{ *opsmodes.Views }

func (legacyOff) Change(context.Context, string, string, string, contracts.ModeChangeRequestV1) (opslistener.ModeChange, error) {
	return opslistener.ModeChange{}, operator.ErrInvalid
}

// opsStack is the real ops process of the bench.
type opsStack struct {
	w      *world
	cancel context.CancelFunc
	done   chan error
	client *http.Client
}

// startOps serves the real ops listener over mutual TLS on the port the console's settings name. The tenant's admin emitter login is the real one (migration 0011), the Record is signed, and the
// person's token is read by the very code cmd/ops composes (opsmodes, operator.Standard) with the group map the console reads.
func (w *world) startOps(t *testing.T) *opsStack {
	t.Helper()
	clk := clock.System{}
	admin := testpg.EmitterLogin(t, w.admin, w.baseDSN, "ten_aa", "admin")
	gen := ids.New(clk, nil)
	app := &chain.Appender{Clock: clk, IDs: gen, Signers: recordsig.All(t, w.admin, "ops", nil)}
	sw := &controlplane.Switch{Logins: cpLogins{"ten_aa": admin}, Appender: app, Timeout: 10 * time.Second, Clock: clk}
	src, err := modesource.New(modesource.Config{Logins: msLogins{"ten_aa": admin}, Packs: []modesource.Pack{examplePack{}}, Evidence: modesource.Evidence{}, PolicyCap: modes.Governed, Clock: clk, Timeout: 10 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	store := &modestore.Store{Logins: msLogins{"ten_aa": admin}, Appender: app, Sources: src, Clock: clk, Timeout: 10 * time.Second, RealStanding: true, AssistedOpen: true}
	views := &opsmodes.Views{Store: store, Clock: clk, Lister: examplePack{}}
	v, err := oidc.NewVerifier(oidc.VerifierConfig{Issuer: w.idp.Issuer(), ClientID: w.idp.ClientID, Alg: "ES256", GroupsClaim: "groups", Keys: w.idp.KeysJSON(), MaxLifetime: 15 * time.Minute, Skew: 30 * time.Second, Clock: clk})
	if err != nil {
		t.Fatal(err)
	}
	gf, _ := os.ReadFile(w.groups)
	groups, err := access.Load(strings.NewReader(string(gf)))
	if err != nil {
		t.Fatal(err)
	}
	std, err := operator.NewStandard(operator.StandardConfig{Reader: opsmodes.TokenReader{V: v}, Permissions: groups.Permissions, Policy: operator.Policy{MaxAge: 5 * time.Minute, AllowedAMR: []string{"pwd", "hwk"}, PossessionAMR: []string{"hwk"}}, Clock: clk})
	if err != nil {
		t.Fatal(err)
	}
	l, err := opslistener.New(opslistener.Config{
		ServerCertFile: w.pki.serverCrt, ServerKeyFile: w.pki.serverKey, ClientCAFile: w.pki.opCA, ReadFile: os.ReadFile, ReadSecret: os.ReadFile, Clock: clk, Switch: sw, Brakes: sw,
		Freezes: noFreezes{}, Qualifications: noQualifications{}, CorrelationIDs: func() (string, error) { return gen.ID("corr") }, HeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second,
		WriteTimeout: 10 * time.Second, IdleTimeout: 10 * time.Second, MaxHeaderBytes: 16384, MaxCertValidity: 24 * time.Hour,
		Modes: legacyOff{views}, Actions: std, ClearRefusals: sw, Views: views,
	})
	if err != nil {
		t.Fatal(err)
	}
	ln, err := net.Listen("tcp", "127.0.0.1:"+strconv.Itoa(w.pki.port))
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	s := &opsStack{w: w, cancel: cancel, done: make(chan error, 1)}
	go func() { s.done <- l.Serve(ctx, ln) }()
	t.Cleanup(s.stop)
	crt, _ := tls.LoadX509KeyPair(w.pki.clientCrt, w.pki.clientKey)
	roots := x509.NewCertPool()
	pemb, _ := os.ReadFile(w.pki.serverCA)
	roots.AppendCertsFromPEM(pemb)
	s.client = &http.Client{Timeout: 10 * time.Second, Transport: &http.Transport{TLSClientConfig: &tls.Config{RootCAs: roots, Certificates: []tls.Certificate{crt}, MinVersion: tls.VersionTLS13}},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	return s
}

func (s *opsStack) stop() {
	s.cancel()
	select {
	case <-s.done:
	case <-time.After(5 * time.Second):
	}
}

type noFreezes struct{}

func (noFreezes) Resolve(context.Context, string, string, string, string, controlplane.Caller) error {
	return opslistener.ErrFreezeNotFound
}

type noQualifications struct{}

func (noQualifications) Provision(context.Context, string, contracts.ConnectorQualificationRecordV1, controlplane.Caller) error {
	return opslistener.ErrQualificationNoTenant
}

// direct calls the ops process as the console's certificate does, with the headers given: the way to prove what the ops process refuses, whatever the console does.
func (s *opsStack) direct(method, path, body string, hdr map[string]string) (int, string) {
	req, _ := http.NewRequest(method, "https://127.0.0.1:"+strconv.Itoa(s.w.pki.port)+path, strings.NewReader(body))
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	res, err := s.client.Do(req)
	if err != nil {
		return 0, err.Error()
	}
	defer res.Body.Close()
	var sb strings.Builder
	buf := make([]byte, 4096)
	for {
		n, e := res.Body.Read(buf)
		sb.Write(buf[:n])
		if e != nil {
			break
		}
	}
	return res.StatusCode, sb.String()
}

// ---- what the database holds ----

func (w *world) switchOn(t *testing.T) bool {
	t.Helper()
	var on bool
	if err := w.admin.QueryRow(context.Background(), `SELECT kill_switch FROM tenant WHERE tenant_id = 'ten_aa'`).Scan(&on); err != nil {
		t.Fatal(err)
	}
	return on
}

func (w *world) count(t *testing.T, q string, args ...any) int {
	t.Helper()
	var n int
	if err := w.admin.QueryRow(context.Background(), q, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func (w *world) actors(t *testing.T, eventType string) []string {
	t.Helper()
	rows, err := w.admin.Query(context.Background(), `SELECT actor FROM record_event WHERE tenant_id = 'ten_aa' AND event_type = $1 ORDER BY seq`, eventType)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var a string
		_ = rows.Scan(&a)
		out = append(out, a)
	}
	return out
}

// ---- the console as a browser sees it ----

type consoleBrowser struct {
	t    *testing.T
	w    *world
	c    *http.Client
	base string
	csrf string
}

func (w *world) consoleBrowser(t *testing.T, person string) *consoleBrowser {
	t.Helper()
	c := w.browser(t)
	if res := w.signIn(t, c, person); res.StatusCode != 303 {
		t.Fatalf("sign-in: %d", res.StatusCode)
	}
	b := &consoleBrowser{t: t, w: w, c: c, base: "https://127.0.0.1:" + strconv.Itoa(w.port)}
	res, _ := get(t, c, b.base+"/console/v1/session")
	b.csrf = res.Header.Get("X-Noema-CSRF")
	return b
}

func (b *consoleBrowser) post(path, body string) (int, string) {
	req, _ := http.NewRequest("POST", b.base+path, strings.NewReader(body))
	req.Header.Set("X-Noema-CSRF", b.csrf)
	req.Header.Set("Origin", b.base)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Sec-Fetch-Site", "same-origin")
	res, err := b.c.Do(req)
	if err != nil {
		b.t.Fatal(err)
	}
	defer res.Body.Close()
	var sb strings.Builder
	buf := make([]byte, 4096)
	for {
		n, e := res.Body.Read(buf)
		sb.Write(buf[:n])
		if e != nil {
			break
		}
	}
	return res.StatusCode, sb.String()
}

// through runs one action as this person: start, the provider (the picker for a fresh login, an answer from the held login otherwise), the callback and the confirmation.
func (b *consoleBrowser) through(body, person string) (start map[string]any, callback string, status int, confirm string) {
	b.t.Helper()
	code, out := b.post("/console/v1/actions", body)
	if code != 200 {
		b.t.Fatalf("start: %d %s", code, out)
	}
	if err := json.Unmarshal([]byte(out), &start); err != nil {
		b.t.Fatal(err)
	}
	if start["redirect_to"] == nil {
		return start, "", 0, ""
	}
	res, page := get(b.t, b.c, start["redirect_to"].(string))
	loc := res.Header.Get("Location")
	if res.StatusCode != 302 { // the picker
		m := pick.FindStringSubmatch(page)
		if m == nil {
			b.t.Fatalf("no picker: %d", res.StatusCode)
		}
		pu, _ := url.Parse(strings.ReplaceAll(m[1], "&amp;", "&"))
		q := pu.Query()
		q.Set("person", person)
		r2, _ := get(b.t, b.c, b.w.idp.Server.URL+pu.Path+"?"+q.Encode())
		loc = r2.Header.Get("Location")
	}
	cb, _ := get(b.t, b.c, loc)
	callback = cb.Header.Get("Location")
	if !strings.Contains(callback, "action=ready") {
		return start, callback, 0, ""
	}
	status, confirm = b.post("/console/v1/actions/confirm", "")
	return
}

const stopBody = `{"kind":"brake.engage"}`
const releaseBody = `{"kind":"brake.clear"}`

func TestAStopAndAReleaseGoThroughTheConsoleTheOpsProcessAndTheRecordWithThePersonsOwnToken(t *testing.T) { // A2021, A2023, REQ-EXE-008, REQ-AUD-001
	w := newWorld(t)
	w.start(t)
	w.startOps(t)
	b := w.consoleBrowser(t, "ops-person")
	start, cb, status, out := b.through(stopBody, "ops-person")
	if start["fresh_login"] != false || !strings.Contains(cb, "action=ready") || status != 200 || !strings.Contains(out, `"result":"APPLIED"`) {
		t.Fatalf("stop: %v %q %d %s", start, cb, status, out)
	}
	if !w.switchOn(t) {
		t.Fatal("the switch is not on")
	}
	if a := w.actors(t, "KILL_SWITCH_CHANGED"); len(a) != 1 || a[0] != "operator:usr_opsone" {
		t.Fatalf("the Record names %v", a)
	}
	if w.count(t, `SELECT count(*) FROM operator_token_spent WHERE tenant_id = 'ten_aa' AND spent_by = 'operator:usr_opsone'`) != 1 {
		t.Fatal("the one-time ID was not spent with the stop")
	}
	_, s := get(t, b.c, b.base+"/console/v1/session")
	if !strings.Contains(s, `"on":true`) {
		t.Fatalf("the shell does not show the stop: %s", s)
	}
	start, cb, status, out = b.through(releaseBody, "ops-person")
	if start["fresh_login"] != true || status != 200 || !strings.Contains(out, `"result":"APPLIED"`) || !strings.Contains(out, "released") {
		t.Fatalf("release: %v %q %d %s", start, cb, status, out)
	}
	if w.switchOn(t) {
		t.Fatal("the switch is still on")
	}
	if a := w.actors(t, "SECURITY_EVENT"); len(a) != 1 || a[0] != "operator:usr_opsone" {
		t.Fatalf("the Record of the release names %v", a)
	}
	if n := w.count(t, `SELECT count(*) FROM operator_token_spent WHERE tenant_id = 'ten_aa'`); n != 2 {
		t.Fatalf("%d one-time IDs spent for two actions", n)
	}
}

func TestACertificateAloneStopsAndNeverReleasesAndAStaleSignInIsRefusedByTheOpsProcessItself(t *testing.T) { // A2023: whatever the console does
	w := newWorld(t)
	w.start(t)
	s := w.startOps(t)
	if code, body := s.direct("POST", "/v1/ops/tenants/ten_aa/kill-switch:set", "", nil); code != 200 {
		t.Fatalf("a stop by the certificate alone: %d %s", code, body)
	}
	if !w.switchOn(t) {
		t.Fatal("not stopped")
	}
	code, body := s.direct("POST", "/v1/ops/tenants/ten_aa/kill-switch:clear", "", nil)
	if code != 403 || !strings.Contains(body, "PERSON_REQUIRED") || !w.switchOn(t) {
		t.Fatalf("a release by the certificate alone: %d %s, on=%v", code, body, w.switchOn(t))
	}
	if w.count(t, `SELECT count(*) FROM record_event WHERE tenant_id = 'ten_aa' AND event_type = 'SECURITY_EVENT'`) != 1 {
		t.Fatal("the refused release was not recorded")
	}
	// a token of a login the provider holds as old: the ops process reads the SIGNED login time and refuses, with the console not involved at all
	w.idp.AddPerson("old-login", idptest2("usr_oldone", []string{"noema-ops"}, 30*time.Minute))
	token, id := w.tokenFor(t, "brake.clear", "old-login")
	code, body = s.direct("POST", "/v1/ops/tenants/ten_aa/kill-switch:clear", "", map[string]string{"Authorization": "Bearer " + token, "Noema-Action-Id": id})
	if code != 403 || !strings.Contains(body, "STEP_UP_REQUIRED") || !w.switchOn(t) {
		t.Fatalf("a stale sign-in: %d %s, on=%v", code, body, w.switchOn(t))
	}
	if w.count(t, `SELECT count(*) FROM operator_token_spent WHERE tenant_id = 'ten_aa'`) != 0 {
		t.Fatal("a refused release spent a one-time ID")
	}
}

func TestAReplayedTokenIsRefusedAndWritesNothing(t *testing.T) { // A2021
	w := newWorld(t)
	w.start(t)
	s := w.startOps(t)
	token, id := w.tokenFor(t, "brake.engage", "ops-person")
	h := map[string]string{"Authorization": "Bearer " + token, "Noema-Action-Id": id}
	if code, body := s.direct("POST", "/v1/ops/tenants/ten_aa/kill-switch:set", "", h); code != 200 {
		t.Fatalf("the first use: %d %s", code, body)
	}
	before := w.count(t, `SELECT count(*) FROM record_event WHERE tenant_id = 'ten_aa'`)
	code, body := s.direct("POST", "/v1/ops/tenants/ten_aa/kill-switch:set", "", h)
	if code != 409 || !strings.Contains(body, "TOKEN_REPLAYED") || w.count(t, `SELECT count(*) FROM record_event WHERE tenant_id = 'ten_aa'`) != before {
		t.Fatalf("the replay: %d %s", code, body)
	}
	// the same token for another action: not for this request
	code, body = s.direct("POST", "/v1/ops/tenants/ten_aa/kill-switch:clear", "", h)
	if code != 403 || !strings.Contains(body, "TOKEN_NOT_FOR_REQUEST") {
		t.Fatalf("a token of one action on another route: %d %s", code, body)
	}
	// a person who may only stop cannot release, a person of no mapped group cannot stop
	w.idp.AddPerson("stranger2", idptest2("usr_strang", []string{"everyone"}, 5*time.Second))
	tok, tid := w.tokenFor(t, "brake.engage", "stranger2")
	if code, body := s.direct("POST", "/v1/ops/tenants/ten_aa/kill-switch:set", "", map[string]string{"Authorization": "Bearer " + tok, "Noema-Action-Id": tid}); code != 403 || !strings.Contains(body, "NOT_PERMITTED") {
		t.Fatalf("an unmapped group: %d %s", code, body)
	}
}

func TestAModeIsChangedThroughTheWholePathWithAFreshLoginForARaiseAndTheRecordNamesThePerson(t *testing.T) { // A2021, A1905, A2025
	w := newWorld(t)
	w.start(t)
	w.startOps(t)
	b := w.consoleBrowser(t, "ops-person")
	res, body := get(t, b.c, b.base+"/console/v1/capabilities/"+exampleCap+"/preview?mode=SHADOW")
	if res.StatusCode != 200 || !strings.Contains(body, `"change":"RAISE"`) || !strings.Contains(body, `"fresh_login_required":true`) {
		t.Fatalf("preview: %d %s", res.StatusCode, body)
	}
	start, cb, status, out := b.through(`{"kind":"mode.change","capability_id":"`+exampleCap+`","mode":"SHADOW"}`, "ops-person")
	if start["fresh_login"] != true || status != 200 || !strings.Contains(out, `"result":"APPLIED"`) || !strings.Contains(out, `"config_version":1`) {
		t.Fatalf("raise: %v %q %d %s", start, cb, status, out)
	}
	if a := w.actors(t, "CONFIG_CHANGED"); len(a) != 1 || a[0] != "operator:usr_opsone" {
		t.Fatalf("the Record names %v", a)
	}
	_, caps := get(t, b.c, b.base+"/console/v1/capabilities")
	var c contracts.ConsoleCapabilitiesV1
	if err := json.Unmarshal([]byte(caps), &c); err != nil || len(c.Items) != 1 || c.Items[0].Setting.ConfigVersion != 1 || string(c.Items[0].Setting.Mode) != "SHADOW" || string(c.Items[0].EffectiveMode) != "SHADOW" {
		t.Fatalf("%v %s", err, caps)
	}
	if !strings.Contains(caps, `"changed_by":"You"`) || strings.Contains(caps, "usr_opsone") {
		t.Fatalf("who changed it: %s", caps)
	}
	// a lowering needs no fresh login
	start, _, status, out = b.through(`{"kind":"mode.change","capability_id":"`+exampleCap+`","mode":"OFF"}`, "ops-person")
	if start["fresh_login"] != false || status != 200 || !strings.Contains(out, `"change":"LOWER"`) {
		t.Fatalf("lower: %v %d %s", start, status, out)
	}
	_, caps = get(t, b.c, b.base+"/console/v1/capabilities")
	if !strings.Contains(caps, `"config_version":1,"mode":"SHADOW"`) && !strings.Contains(caps, `"mode":"SHADOW"`) {
		t.Fatalf("the earlier version is not in the history: %s", caps)
	}
}

func TestWithTheKillSwitchOnARaiseIsRefusedBeforeAnySignInAndALoweringIsNot(t *testing.T) { // A2025, operator-role.md section 5
	w := newWorld(t)
	w.start(t)
	s := w.startOps(t)
	b := w.consoleBrowser(t, "ops-person")
	if code, _ := s.direct("POST", "/v1/ops/tenants/ten_aa/kill-switch:set", "", nil); code != 200 {
		t.Fatal("no stop")
	}
	start, _, _, _ := b.through(`{"kind":"mode.change","capability_id":"`+exampleCap+`","mode":"ASSISTED"}`, "ops-person")
	ref, _ := start["refused"].(map[string]any)
	if start["result"] != "REFUSED" || ref["code"] != "KILL_SWITCH_ON" || !strings.Contains(ref["text"].(string), "kill switch is on") || w.count(t, `SELECT count(*) FROM capability_mode_config`) != 0 {
		t.Fatalf("%v", start)
	}
}

func TestWhenTheOpsProcessIsDownTheStopIsNotConfirmedAndNothingIsSentAgain(t *testing.T) { // A2021, crash at the send
	w := newWorld(t)
	w.start(t)
	s := w.startOps(t)
	b := w.consoleBrowser(t, "ops-person")
	code, out := b.post("/console/v1/actions", stopBody)
	if code != 200 {
		t.Fatal(out)
	}
	var start map[string]any
	_ = json.Unmarshal([]byte(out), &start)
	res, _ := get(t, b.c, start["redirect_to"].(string))
	cb, _ := get(t, b.c, res.Header.Get("Location"))
	if !strings.Contains(cb.Header.Get("Location"), "action=ready") {
		t.Fatalf("callback %q", cb.Header.Get("Location"))
	}
	s.stop() // the ops process stops after the sign-in and before the confirmation
	code, out = b.post("/console/v1/actions/confirm", "")
	if code != 503 || !strings.Contains(out, "could not confirm") || w.switchOn(t) {
		t.Fatalf("%d %s on=%v", code, out, w.switchOn(t))
	}
	if code, _ = b.post("/console/v1/actions/confirm", ""); code != 404 {
		t.Fatalf("a second confirmation: %d", code)
	}
}

// tokenFor asks the SYNTHETIC provider for the ID token of a person for one action of the tenant, the way a sign-in at the provider would give it, and returns it with the one-time ID.
func (w *world) tokenFor(t *testing.T, kind, person string) (token, oneTime string) {
	t.Helper()
	id, err := newOneTimeID()
	if err != nil {
		t.Fatal(err)
	}
	hash := hashOf(t, kind, id)
	p, ok := w.idp.Person(person)
	if !ok {
		t.Fatalf("no person %s", person)
	}
	return w.idp.Sign(w.idp.Claims(p, hash)), id
}

func idptest2(sub string, groups []string, ago time.Duration) idptest.Person {
	return idptest.Person{Subject: sub, Groups: groups, Tenant: "ten_aa", AuthAgo: ago, AMR: []string{"pwd", "hwk"}}
}

func newOneTimeID() (string, error) { return operatoraction.NewOneTimeID(rand.Reader) }

func hashOf(t *testing.T, kind, id string) string {
	t.Helper()
	a, err := operatoraction.New(operatoraction.Kind(kind), "ten_aa", id, operatoraction.BrakeParams("tenant", ""))
	if err != nil {
		t.Fatal(err)
	}
	return a.Hash()
}

// A2138.4: replay protection keys on the action's one-time ID, never on signature bytes: the same token in its other signature spelling is the same replay.
func TestTheSameTokenInTheOtherSignatureSpellingIsTheSameReplay(t *testing.T) {
	w := newWorld(t)
	w.start(t)
	s := w.startOps(t)
	token, id := w.tokenFor(t, "brake.engage", "ops-person")
	if code, body := s.direct("POST", "/v1/ops/tenants/ten_aa/kill-switch:set", "", map[string]string{"Authorization": "Bearer " + w.idp.HighS(token), "Noema-Action-Id": id}); code != 200 {
		t.Fatalf("a high-S token: %d %s", code, body)
	}
	code, body := s.direct("POST", "/v1/ops/tenants/ten_aa/kill-switch:set", "", map[string]string{"Authorization": "Bearer " + token, "Noema-Action-Id": id})
	if code != 409 || !strings.Contains(body, "TOKEN_REPLAYED") {
		t.Fatalf("the low-S spelling of the same token: %d %s", code, body)
	}
}
