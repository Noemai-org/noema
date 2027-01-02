package app

// UI-08 slice 1 (REQ-UI-003, REQ-SEC-001, REQ-SEC-004; AGENT-16, A2028): the process refuses to start without every setting, refuses a real tenant on values labelled SYNTHETIC, refuses a database
// that disagrees with its settings (another tenant, another class, a login that is not a console login), and when it starts it signs a person in through the real database role. SYNTHETIC.

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/console/oidc/idptest"
	"github.com/Noemai-org/noema/services/core/console/settings"
	"github.com/Noemai-org/noema/services/core/internal/testpg"
	"github.com/Noemai-org/noema/services/core/migrations"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/db"
)

// heldPorts are the ports picked by freePort and still bound by the harness, by port. A port that is closed at once can be taken by another process of a shared runner before the console binds it; the
// harness keeps it bound until the console reads its own listen address (world.getenv), a moment before it listens (noema#2026).
var heldPorts sync.Map

func freePort(t *testing.T) int {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := l.Addr().(*net.TCPAddr).Port
	heldPorts.Store(port, l)
	t.Cleanup(func() { releasePort(port) })
	return port
}

// releasePort closes the harness's hold on a port; it is safe to call twice.
func releasePort(port int) {
	if l, ok := heldPorts.LoadAndDelete(port); ok {
		_ = l.(net.Listener).Close()
	}
}

// selfSigned writes a SYNTHETIC certificate for 127.0.0.1 and its key (mode 0400) and returns the paths and the certificate.
func selfSigned(t *testing.T, dir string) (crt, key string, cert *x509.Certificate) {
	t.Helper()
	k, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	tpl := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "synthetic console"}, NotBefore: clock.System{}.Now().Add(-time.Hour), NotAfter: clock.System{}.Now().Add(time.Hour),
		KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}, IPAddresses: []net.IP{net.ParseIP("127.0.0.1")}, BasicConstraintsValid: true}
	der, _ := x509.CreateCertificate(rand.Reader, tpl, tpl, &k.PublicKey, k)
	kd, _ := x509.MarshalECPrivateKey(k)
	crt, key = filepath.Join(dir, "tls.crt"), filepath.Join(dir, "tls.key")
	_ = os.WriteFile(crt, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0o444)
	_ = os.WriteFile(key, pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: kd}), 0o400)
	cert, _ = x509.ParseCertificate(der)
	return
}

type world struct {
	dir  string
	env  map[string]string
	idp  *idptest.Provider
	cert *x509.Certificate
	port int
	pool *pgxpool.Pool // the console login
	dsn  string
	// the migrating pool and the database's address, to make more logins and to move stored state
	admin   *pgxpool.Pool
	baseDSN string
	pki     *opsPKI
	groups  string // the path of the group and permission map
}

func (w *world) getenv(k string) string {
	if k == settings.EnvListenAddr {
		releasePort(w.port)
	}
	return w.env[k]
}

func secret(t *testing.T, dir, name, body string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte(body), 0o400); err != nil {
		t.Fatal(err)
	}
	return p
}

// newWorld migrates a database, gives tenant ten_a the class SYNTHETIC, maps a console login to it and writes every file the process reads.
func newWorld(t *testing.T) *world {
	t.Helper()
	admin, dsn := testpg.NewDatabase(t)
	mctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	if _, err := db.Migrate(mctx, admin, migrations.FS); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{`INSERT INTO tenant (tenant_id, name) VALUES ('ten_aa', 'Synthetic tenant A'), ('ten_bb', 'Synthetic tenant B')`, `SELECT tenant_class_set('ten_aa', 'SYNTHETIC')`} {
		if _, err := admin.Exec(context.Background(), q); err != nil {
			t.Fatal(err)
		}
	}
	login := testpg.TenantLogin(t, admin, dsn, "console_read", "ten_aa")
	dir := t.TempDir()
	crt, key, cert := selfSigned(t, dir)
	idp := idptest.New(idptest.Options{Alg: "ES256", Tenant: "ten_aa", Lifetime: 4 * time.Minute})
	t.Cleanup(idp.Close)
	idp.AddPerson("ops-person", idptest.Person{Subject: "usr_opsone", Groups: []string{"noema-ops"}, AuthAgo: 20 * time.Second, AMR: []string{"pwd", "hwk"}, Permissions: []string{"mode.change", "brake.clear", "handoff.open"}})
	// the sign-ins a fresh action refuses (A2138.2): a provider that keeps the old login time, a token with no amr, and one with a factor the policy does not allow
	idp.AddPerson("stale-ops", idptest.Person{Subject: "usr_staleo", Groups: []string{"noema-ops"}, AuthAgo: 20 * time.Minute, IgnoresFresh: true, AMR: []string{"pwd", "hwk"}, Permissions: []string{"mode.change", "brake.clear", "handoff.open"}})
	idp.AddPerson("no-amr-ops", idptest.Person{Subject: "usr_noamro", Groups: []string{"noema-ops"}, AuthAgo: 20 * time.Second})
	idp.AddPerson("wrong-amr-ops", idptest.Person{Subject: "usr_wrongo", Groups: []string{"noema-ops"}, AuthAgo: 20 * time.Second, AMR: []string{"pwd", "sms"}})
	idp.AddPerson("stranger", idptest.Person{Subject: "usr_strang", Groups: []string{"everyone"}, AuthAgo: 20 * time.Second, AMR: []string{"pwd", "hwk"}})
	idp.AddPerson("approver-person", idptest.Person{Subject: "usr_appone", Groups: []string{"noema-approvers"}, AuthAgo: 20 * time.Second, AMR: []string{"pwd", "hwk"}})
	idp.AddPerson("audit-person", idptest.Person{Subject: "usr_audone", Groups: []string{"noema-audit"}, AuthAgo: 20 * time.Second, AMR: []string{"pwd", "hwk"}})
	idp.AddPerson("wrong-tenant-person", idptest.Person{Subject: "usr_wrongt", Groups: []string{"noema-ops"}, Tenant: "ten_other1", AuthAgo: 20 * time.Second, AMR: []string{"pwd", "hwk"}})
	idp.AddPerson("ops-other", idptest.Person{Subject: "usr_opstwo", Groups: []string{"noema-ops"}, AuthAgo: 20 * time.Second, AMR: []string{"pwd", "hwk"}, Permissions: []string{"mode.change", "brake.clear", "handoff.open"}})
	idp.AddPerson("ops-no-permission", idptest.Person{Subject: "usr_opsnop", Groups: []string{"noema-ops"}, AuthAgo: 20 * time.Second, AMR: []string{"pwd", "hwk"}})
	port := freePort(t)
	bundle := filepath.Join(dir, "bundle")
	_ = os.Mkdir(bundle, 0o755)
	_ = os.WriteFile(filepath.Join(bundle, "index.html"), []byte("<!doctype html><title>Noema console</title>"), 0o444)
	_ = os.WriteFile(filepath.Join(bundle, "app.js"), []byte("export {}"), 0o444)
	_ = os.WriteFile(filepath.Join(bundle, "tokens.css"), []byte(":root{}"), 0o444)
	keys := filepath.Join(dir, "idp_keys.json")
	_ = os.WriteFile(keys, idp.KeysJSON(), 0o444)
	groups := filepath.Join(dir, "groups.json")
	_ = os.WriteFile(groups, []byte(`{"groups":{"noema-ops":"ops","noema-approvers":"approver","noema-audit":"audit"},"permissions":{"noema-ops":["mode.change","brake.engage","brake.clear","handoff.open"]}}`), 0o444)
	pki := newOpsPKI(t, dir)
	w := &world{dir: dir, idp: idp, cert: cert, port: port, pool: login, dsn: login.Config().ConnString(), admin: admin, baseDSN: dsn, pki: pki, groups: groups}
	w.env = map[string]string{
		settings.EnvTenantID: "ten_aa", settings.EnvTenantClass: "SYNTHETIC", settings.EnvValuesOrigin: "SYNTHETIC",
		settings.EnvListenAddr: "127.0.0.1:" + strconv.Itoa(port), settings.EnvTLSCertFile: crt, settings.EnvTLSKeyFile: key,
		settings.EnvDSNFile: secret(t, dir, "dsn", w.dsn), settings.EnvBundleDir: bundle,
		settings.EnvOIDCIssuer: idp.Issuer(), settings.EnvOIDCClientID: idp.ClientID, settings.EnvOIDCClientSecretFile: secret(t, dir, "client_secret", idp.ClientSecret),
		settings.EnvOIDCRedirectURI: "https://127.0.0.1:" + strconv.Itoa(port) + "/console/v1/login/callback", settings.EnvOIDCAuthorizeURL: idp.AuthorizeURL(), settings.EnvOIDCTokenURL: idp.TokenURL(),
		settings.EnvOIDCKeysFile: keys, settings.EnvOIDCAlg: "ES256", settings.EnvOIDCGroupsClaim: "groups", settings.EnvOIDCGroupMapFile: groups,
		settings.EnvSessionAbsoluteSeconds: "3600", settings.EnvSessionIdleSeconds: "600", settings.EnvFreshLoginMaxAgeSeconds: "300", settings.EnvPendingLoginSeconds: "120",
		settings.EnvCredentialMaxLifetime: "300", settings.EnvClockSkewSeconds: "60", settings.EnvIdPTimeoutMS: "10000", settings.EnvDBTimeoutMS: "5000", settings.EnvMaxSessions: "50", settings.EnvMaxSessionsPerPrincipal: "3",
		settings.EnvPageSize: "25", settings.EnvPageSizeMax: "50", settings.EnvActionScanMax: "500", settings.EnvAnalyticsRowsMax: "20000", settings.EnvHeartbeatSeconds: "15", settings.EnvRefreshSeconds: "10",
		settings.EnvHeaderTimeoutMS: "5000", settings.EnvReadTimeoutMS: "10000", settings.EnvWriteTimeoutMS: "10000", settings.EnvIdleTimeoutMS: "60000", settings.EnvMaxHeaderBytes: "16384",
		settings.EnvOIDCActionRedirectURI: "https://127.0.0.1:" + strconv.Itoa(port) + "/console/v1/actions/callback", settings.EnvOpsURL: "https://127.0.0.1:" + strconv.Itoa(pki.port), settings.EnvOpsCAFile: pki.serverCA,
		settings.EnvOpsClientCertFile: pki.clientCrt, settings.EnvOpsClientKeyFile: pki.clientKey, settings.EnvOpsTimeoutMS: "5000", settings.EnvActionPendingSeconds: "300", settings.EnvFreshAllowedAMR: "pwd,hwk", settings.EnvFreshPossessionAMR: "hwk",
	}
	w.packFiles(t)
	return w
}

func (w *world) start(t *testing.T) *App {
	t.Helper()
	a, err := Build(context.Background(), w.getenv, clock.System{}, w.idp.HTTPClient())
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- a.Serve(ctx) }()
	t.Cleanup(func() { cancel(); <-done; a.Close() })
	return a
}

func (w *world) browser(t *testing.T) *http.Client {
	pool := x509.NewCertPool()
	pool.AddCert(w.cert)
	pool.AddCert(w.idp.Server.Certificate())
	jar, _ := cookiejar.New(nil)
	return &http.Client{Jar: jar, Transport: &http.Transport{TLSClientConfig: &tls.Config{RootCAs: pool, MinVersion: tls.VersionTLS12}},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }, Timeout: 10 * time.Second}
}

var pick = regexp.MustCompile(`href="(/authorize/pick\?[^"]+)"`)

func get(t *testing.T, c *http.Client, u string) (*http.Response, string) {
	t.Helper()
	res, err := c.Get(u)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	return res, string(b)
}

func (w *world) signIn(t *testing.T, c *http.Client, person string) *http.Response {
	t.Helper()
	base := "https://127.0.0.1:" + strconv.Itoa(w.port)
	res, _ := get(t, c, base+"/console/v1/login")
	_, page := get(t, c, res.Header.Get("Location"))
	m := pick.FindStringSubmatch(page)
	if m == nil {
		t.Fatal("no picker")
	}
	pu, _ := url.Parse(strings.ReplaceAll(m[1], "&amp;", "&"))
	q := pu.Query()
	q.Set("person", person)
	res, _ = get(t, c, w.idp.Server.URL+pu.Path+"?"+q.Encode())
	res, _ = get(t, c, res.Header.Get("Location"))
	return res
}

func TestItStartsOnTheBenchAndSignsAPersonInThroughTheRealDatabaseRole(t *testing.T) {
	w := newWorld(t)
	w.start(t)
	c := w.browser(t)
	res := w.signIn(t, c, "ops-person")
	if res.StatusCode != 303 || res.Header.Get("Location") != "/" {
		t.Fatalf("callback: %d %s", res.StatusCode, res.Header.Get("Location"))
	}
	_, body := get(t, c, "https://127.0.0.1:"+strconv.Itoa(w.port)+"/console/v1/session")
	for _, want := range []string{`"name":"Synthetic tenant A"`, `"synthetic":true`, `"role":"ops"`, `"on":false`, `"scoped_brakes":0`} {
		if !strings.Contains(body, want) {
			t.Errorf("the session answer lacks %s:\n%s", want, body)
		}
	}
	// the switch of the stored tenant shows at the next read
	if _, err := w.admin.Exec(context.Background(), `UPDATE tenant SET kill_switch = true WHERE tenant_id = 'ten_aa'`); err != nil {
		t.Fatal(err)
	}
	_, body = get(t, c, "https://127.0.0.1:"+strconv.Itoa(w.port)+"/console/v1/session")
	if !strings.Contains(body, `"on":true`) {
		t.Errorf("the switch the database holds is not shown:\n%s", body)
	}
}

func TestAStrangerGetsNothing(t *testing.T) {
	w := newWorld(t)
	w.start(t)
	c := w.browser(t)
	res := w.signIn(t, c, "stranger")
	if res.Header.Get("Location") != "/refused" {
		t.Fatalf("a person of an unmapped group: %d %s", res.StatusCode, res.Header.Get("Location"))
	}
	r2, _ := get(t, c, "https://127.0.0.1:"+strconv.Itoa(w.port)+"/console/v1/session")
	if r2.StatusCode != 401 {
		t.Fatalf("session after a refusal: %d", r2.StatusCode)
	}
}

func TestEveryMissingSettingRefusesToStartAndBindsNothing(t *testing.T) {
	w := newWorld(t)
	for name := range w.env {
		saved := w.env[name]
		delete(w.env, name)
		a, err := Build(context.Background(), w.getenv, clock.System{}, w.idp.HTTPClient())
		if err == nil {
			a.Close()
			t.Errorf("%s missing: the console started", name)
		} else if !strings.Contains(err.Error(), name) {
			t.Errorf("%s missing: the error does not name it: %v", name, err)
		}
		w.env[name] = saved
	}
	releasePort(w.port)
	if l, err := net.Listen("tcp", w.env[settings.EnvListenAddr]); err != nil {
		t.Errorf("a refused start left the address bound: %v", err)
	} else {
		l.Close()
	}
}

func TestARealTenantRefusesToStartWithAMissingValueOrSyntheticValues(t *testing.T) {
	w := newWorld(t)
	w.env[settings.EnvTenantClass] = "REAL"
	w.env[settings.EnvValuesOrigin] = "SYNTHETIC"
	if a, err := Build(context.Background(), w.getenv, clock.System{}, w.idp.HTTPClient()); err == nil {
		a.Close()
		t.Fatal("a REAL tenant started on SYNTHETIC values")
	}
	w.env[settings.EnvValuesOrigin] = "ENTERPRISE"
	delete(w.env, settings.EnvSessionIdleSeconds)
	if a, err := Build(context.Background(), w.getenv, clock.System{}, w.idp.HTTPClient()); err == nil {
		a.Close()
		t.Fatal("a REAL tenant started with no idle length")
	}
}

// One console per tenant (A2028) and the class is the database's (migration 0083): a disagreement is a refusal to start, never a guess.
func TestItRefusesADatabaseThatDisagreesWithItsSettings(t *testing.T) {
	w := newWorld(t)
	w.env[settings.EnvTenantID] = "ten_bb"
	if a, err := Build(context.Background(), w.getenv, clock.System{}, w.idp.HTTPClient()); err == nil {
		a.Close()
		t.Error("started for tenant B on a login mapped to tenant A")
	}
	w.env[settings.EnvTenantID] = "ten_aa"
	w.env[settings.EnvTenantClass] = "REAL"
	w.env[settings.EnvValuesOrigin] = "ENTERPRISE"
	if a, err := Build(context.Background(), w.getenv, clock.System{}, w.idp.HTTPClient()); err == nil {
		a.Close()
		t.Error("started as REAL on a tenant the database says is SYNTHETIC")
	}
}

func TestItRefusesALoginThatIsNotAConsoleLogin(t *testing.T) {
	w := newWorld(t)
	// the Trust login of the same database may not stand in for the console login
	trust := testpg.TenantLogin(t, w.admin, w.baseDSN, "trust_rw", "ten_aa")
	w.env[settings.EnvDSNFile] = secret(t, w.dir, "dsn_trust", trust.Config().ConnString())
	if a, err := Build(context.Background(), w.getenv, clock.System{}, w.idp.HTTPClient()); err == nil {
		a.Close()
		t.Error("started on a Trust login")
	}
}
