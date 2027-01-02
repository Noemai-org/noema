package main

// A2222 (REQ-SEC-001, AGENT-16, AGENT-25; INV-12): `prepare` writes the files the core and the console read, and `serve` runs the service from them. The material is made here per test, never stored,
// never printed, and every person and value is SYNTHETIC.

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/edge/oidcidp"
	"github.com/Noemai-org/noema/services/core/edge/session"
	"github.com/Noemai-org/noema/services/core/platform/clock"
)

func runPrepare(t *testing.T, dir string, extra ...string) (string, error) {
	t.Helper()
	var out bytes.Buffer
	args := append([]string{"prepare", "-dir", dir, "-kid", kid}, extra...)
	err := run(args, &out, clock.System{})
	return out.String(), err
}

func TestPrepareWritesTheFilesTheCoreAndTheConsoleReadAndPrintsNoSecret(t *testing.T) { // REQ-SEC-001, AGENT-25
	dir := filepath.Join(t.TempDir(), "idp")
	out, err := runPrepare(t, dir, "-person", "ten_synthA:usr_ops1:ops:ops-one", "-person", "ten_synthA:usr_appr1:approver")
	if err != nil {
		t.Fatal(err)
	}
	modes := map[string]os.FileMode{"private.pem": 0o600, "client.secret": 0o600, "public.pem": 0o644, "jwks.json": 0o644, "directory.credential": 0o644, "group_roles.json": 0o644, "users.json": 0o644}
	for f, want := range modes {
		st, err := os.Stat(filepath.Join(dir, f))
		if err != nil || st.Mode().Perm() != want {
			t.Errorf("%s: %v %v, want mode %v", f, st, err, want)
		}
	}
	if st, err := os.Stat(dir); err != nil || st.Mode().Perm() != 0o700 {
		t.Errorf("the directory: %v %v", st, err)
	}
	for _, f := range []string{"private.pem", "client.secret", "directory.credential"} {
		raw, _ := os.ReadFile(filepath.Join(dir, f))
		if len(strings.TrimSpace(string(raw))) < 32 {
			t.Errorf("%s is too short to be a credential", f)
		}
		if strings.Contains(out, strings.TrimSpace(string(raw))) {
			t.Errorf("the output prints the content of %s", f)
		}
	}
	if strings.Contains(out, "PRIVATE") || strings.Contains(out, "BEGIN") {
		t.Errorf("the output prints key material: %q", out)
	}
	// the key set is loaded by the core's own adapter, and a token the issuer signs with the private key passes it
	keys, _ := os.ReadFile(filepath.Join(dir, "jwks.json"))
	roles := map[string]session.Role{}
	raw, _ := os.ReadFile(filepath.Join(dir, "group_roles.json"))
	if err := json.Unmarshal(raw, &roles); err != nil || len(roles) == 0 {
		t.Fatalf("%v %s", err, raw)
	}
	dirClient, _ := oidcidp.NewHTTPDirectory("http://127.0.0.1:1/directory", nil, func(context.Context) (string, error) { return "x", nil })
	a, err := oidcidp.New(oidcidp.Config{Issuer: issuerURL, Audience: coreAudience, Alg: "ES256", Tenants: []string{tenantA}, MaxLifetime: session.CeilingLifetime, Skew: 30 * time.Second,
		Clock: clock.NewManual(rigEpoch), Mapping: oidcidp.GroupMapping{TenantClaim: "tenant_id", GroupsClaim: "roles", Roles: roles}, Directory: dirClient, MaxAnswerAge: 0, AnswerTimeout: time.Second})
	if err != nil {
		t.Fatalf("the group-role file is not one the core accepts: %v", err)
	}
	if err := a.LoadKeys(keys); err != nil {
		t.Fatalf("the core cannot load the key set: %v", err)
	}
	var tok bytes.Buffer
	if err := run([]string{"issue", "-key", filepath.Join(dir, "private.pem"), "-kid", kid, "-aud", coreAudience, "-tenant", tenantA, "-principal", "usr_ops1", "-role", "approver", "-ttl", "5m", "-iss", issuerURL}, &tok, clock.NewManual(rigEpoch)); err != nil {
		t.Fatal(err)
	}
	if p, err := a.Authenticate(context.Background(), strings.TrimSpace(tok.String())); err != nil || p.Role != session.RoleApprover {
		t.Fatalf("%v %+v", err, p)
	}
	users, err := LoadUsers(filepath.Join(dir, "users.json"))
	if err != nil || users.Label != "SYNTHETIC" || len(users.Tenants[tenantA]) != 2 || !users.Tenants[tenantA]["usr_ops1"].Active || users.Tenants[tenantA]["usr_ops1"].Name != "ops-one" ||
		users.Tenants[tenantA]["usr_appr1"].Name != "usr_appr1" || strings.Join(users.Tenants[tenantA]["usr_appr1"].Groups, ",") != "approver" {
		t.Fatalf("%v %+v", err, users)
	}
}

func TestPrepareNeverReplacesAKeyOrACredentialAndRewritesThePeople(t *testing.T) { // REQ-SEC-001: a key is never replaced in place
	dir := filepath.Join(t.TempDir(), "idp")
	if _, err := runPrepare(t, dir, "-person", "ten_synthA:usr_ops1:ops"); err != nil {
		t.Fatal(err)
	}
	before := map[string][]byte{}
	for _, f := range []string{"private.pem", "public.pem", "client.secret", "directory.credential", "jwks.json"} {
		before[f], _ = os.ReadFile(filepath.Join(dir, f))
	}
	if _, err := runPrepare(t, dir, "-person", "ten_synthA:usr_cust1:"+string(session.RoleEndUser)); err != nil {
		t.Fatal(err)
	}
	for f, b := range before {
		if now, _ := os.ReadFile(filepath.Join(dir, f)); !bytes.Equal(now, b) {
			t.Errorf("a second run changed %s", f)
		}
	}
	users, err := LoadUsers(filepath.Join(dir, "users.json"))
	if err != nil || len(users.Tenants[tenantA]) != 1 || users.Tenants[tenantA]["usr_cust1"].Name == "" {
		t.Fatalf("the people were not rewritten: %v %+v", err, users)
	}
	// a key readable by others is not used: it has been exposed
	if err := os.Chmod(filepath.Join(dir, "private.pem"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := runPrepare(t, dir); err == nil {
		t.Fatal("prepare used a private key that others can read")
	}
	// the key and its public half must agree
	other := filepath.Join(t.TempDir(), "other")
	if _, err := runPrepare(t, other); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(filepath.Join(dir, "private.pem"), 0o600); err != nil {
		t.Fatal(err)
	}
	pub, _ := os.ReadFile(filepath.Join(other, "public.pem"))
	if err := os.WriteFile(filepath.Join(dir, "public.pem"), pub, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := runPrepare(t, dir); err == nil {
		t.Fatal("prepare accepted a public key that is not the private key's")
	}
}

func TestPrepareRefusesWhatItCannotMakeSafely(t *testing.T) { // AGENT-16
	for name, args := range map[string][]string{
		"no directory":             {"prepare", "-kid", kid},
		"no key id":                {"prepare", "-dir", t.TempDir() + "/a"},
		"a key id with a space":    {"prepare", "-dir", t.TempDir() + "/b", "-kid", "bad kid"},
		"a person with no role":    {"prepare", "-dir", t.TempDir() + "/c", "-kid", kid, "-person", "ten_a:usr_x1"},
		"a role that is not one":   {"prepare", "-dir", t.TempDir() + "/d", "-kid", kid, "-person", "ten_a:usr_x1:root"},
		"a subject that is no usr": {"prepare", "-dir", t.TempDir() + "/e", "-kid", kid, "-person", "ten_a:alice:ops"},
		"a tenant with a colon":    {"prepare", "-dir", t.TempDir() + "/f", "-kid", kid, "-person", "te:n:usr_x1:ops"},
		"a person given twice":     {"prepare", "-dir", t.TempDir() + "/g", "-kid", kid, "-person", "ten_a:usr_x1:ops", "-person", "ten_a:usr_x1:audit"},
		"an unknown flag":          {"prepare", "-dir", t.TempDir() + "/h", "-kid", kid, "-force"},
		"tls names with no life":   {"prepare", "-dir", t.TempDir() + "/i", "-kid", kid, "-tls-san", "localhost"},
		"a tls life with no name":  {"prepare", "-dir", t.TempDir() + "/j", "-kid", kid, "-tls-valid-for", "24h"},
	} {
		var out bytes.Buffer
		if err := run(args, &out, clock.System{}); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestPrepareMakesATLSPairForTheNamesGivenAndNothingElse(t *testing.T) { // A2222: the console listener is https off loopback
	dir := filepath.Join(t.TempDir(), "idp")
	if _, err := runPrepare(t, dir, "-tls-san", "localhost", "-tls-san", "127.0.0.1", "-tls-san", "synthetic-idp", "-tls-valid-for", "24h"); err != nil {
		t.Fatal(err)
	}
	if st, err := os.Stat(filepath.Join(dir, "tls.key")); err != nil || st.Mode().Perm() != 0o600 {
		t.Fatalf("%v %v", st, err)
	}
	if st, err := os.Stat(filepath.Join(dir, "tls.crt")); err != nil || st.Mode().Perm() != 0o644 {
		t.Fatalf("%v %v", st, err)
	}
	cert, err := tls.LoadX509KeyPair(filepath.Join(dir, "tls.crt"), filepath.Join(dir, "tls.key"))
	if err != nil {
		t.Fatal(err)
	}
	leaf, _ := x509.ParseCertificate(cert.Certificate[0])
	if strings.Join(leaf.DNSNames, ",") != "localhost,synthetic-idp" || len(leaf.IPAddresses) != 1 || leaf.IPAddresses[0].String() != "127.0.0.1" {
		t.Fatalf("%v %v", leaf.DNSNames, leaf.IPAddresses)
	}
	if !leaf.NotBefore.Before(leaf.NotAfter) || leaf.NotAfter.Sub(leaf.NotBefore) > 25*time.Hour {
		t.Fatalf("%v %v", leaf.NotBefore, leaf.NotAfter)
	}
	if leaf.Subject.CommonName != "synthetic-idp SYNTHETIC" {
		t.Fatalf("the certificate is not labelled: %q", leaf.Subject.CommonName)
	}
	before, _ := os.ReadFile(filepath.Join(dir, "tls.key"))
	if _, err := runPrepare(t, dir, "-tls-san", "localhost", "-tls-valid-for", "24h"); err != nil {
		t.Fatal(err)
	}
	if now, _ := os.ReadFile(filepath.Join(dir, "tls.key")); !bytes.Equal(now, before) {
		t.Fatal("a second run replaced the TLS key")
	}
}

type lockedBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (l *lockedBuffer) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.Write(p)
}

func (l *lockedBuffer) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.String()
}

// serveArgs are the flags of a complete `serve` over a prepared directory.
func serveArgs(dir string, extra ...string) []string {
	base := []string{"serve", "-profile", "test", "-dir", dir, "-kid", kid, "-issuer", issuerURL, "-client-id", clientID, "-redirect", redirectOne, "-groups-claim", groupsClaim,
		"-id-token-ttl", "5m", "-code-ttl", "60s", "-max-pending", "4"}
	return append(base, extra...)
}

func startServe(t *testing.T, args []string) (out *lockedBuffer, stop func() error) {
	t.Helper()
	out = &lockedBuffer{}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- serve(ctx, args[1:], out, clock.System{}) }()
	t.Cleanup(cancel)
	return out, func() error {
		cancel()
		select {
		case err := <-done:
			return err
		case <-time.After(5 * time.Second):
			t.Fatal("serve did not stop")
			return nil
		}
	}
}

func waitFor(t *testing.T, out *lockedBuffer, prefix string) string {
	t.Helper()
	for i := 0; i < 500; i++ { // up to five seconds in steps of ten milliseconds
		for _, l := range strings.Split(out.String(), "\n") {
			if strings.HasPrefix(l, prefix) {
				return strings.TrimSpace(strings.TrimPrefix(l, prefix))
			}
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("no %q in %q", prefix, out.String())
	return ""
}

func TestServeAnswersTheDirectoryAndTheConsoleFromThePreparedFilesAndStopsCleanly(t *testing.T) { // REQ-SEC-001
	dir := filepath.Join(t.TempDir(), "idp")
	if _, err := runPrepare(t, dir, "-person", "ten_synthA:usr_ops1:ops", "-tls-san", "127.0.0.1", "-tls-valid-for", "1h"); err != nil {
		t.Fatal(err)
	}
	out, stop := startServe(t, serveArgs(dir, "-directory-listen", "127.0.0.1:0", "-listen", "127.0.0.1:0", "-tls-cert-file", filepath.Join(dir, "tls.crt"), "-tls-key-file", filepath.Join(dir, "tls.key")))
	dirURL := waitFor(t, out, "directory ")
	conURL := waitFor(t, out, "console ")
	if !strings.HasPrefix(dirURL, "http://127.0.0.1:") || !strings.HasPrefix(conURL, "https://127.0.0.1:") {
		t.Fatalf("%q %q", dirURL, conURL)
	}
	cred, _ := os.ReadFile(filepath.Join(dir, "directory.credential"))
	req, _ := http.NewRequest(http.MethodGet, dirURL+"/directory/usr_ops1?tenant_id="+tenantA, nil)
	req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(string(cred)))
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(res.Body)
	res.Body.Close()
	if res.StatusCode != 200 || !strings.Contains(string(body), `"active":true`) {
		t.Fatalf("%d %s", res.StatusCode, body)
	}
	pool := x509.NewCertPool()
	crt, _ := os.ReadFile(filepath.Join(dir, "tls.crt"))
	pool.AppendCertsFromPEM(crt)
	hc := &http.Client{Transport: &http.Transport{TLSClientConfig: &tls.Config{RootCAs: pool, MinVersion: tls.VersionTLS12}}}
	res, err = hc.Get(conURL + "/jwks.json")
	if err != nil {
		t.Fatal(err)
	}
	keys, _ := io.ReadAll(res.Body)
	res.Body.Close()
	want, _ := os.ReadFile(filepath.Join(dir, "jwks.json"))
	if !sameJSONDoc(keys, want) {
		t.Fatalf("the served key set is not the prepared one: %s", keys)
	}
	if err := stop(); err != nil {
		t.Fatalf("a clean stop is not an error: %v", err)
	}
	if _, err := http.Get(dirURL + "/jwks.json"); err == nil {
		t.Fatal("the directory still answers after the stop")
	}
}

func sameJSONDoc(a, b []byte) bool {
	var x, y any
	if json.Unmarshal(a, &x) != nil || json.Unmarshal(b, &y) != nil {
		return false
	}
	xa, _ := json.Marshal(x)
	ya, _ := json.Marshal(y)
	return bytes.Equal(xa, ya)
}

// startsAnyway says whether serve, given these flags, started listening (it then ends only when its context does, which is soon) instead of refusing at once.
func startsAnyway(args []string) bool {
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	return serve(ctx, args, io.Discard, clock.System{}) == nil
}

func TestServeRefusesToStartIncompletelyOrOutsideTheTestAndBenchProfiles(t *testing.T) { // AGENT-16, A2222
	dir := filepath.Join(t.TempDir(), "idp")
	if _, err := runPrepare(t, dir, "-person", "ten_synthA:usr_ops1:ops"); err != nil {
		t.Fatal(err)
	}
	listen := []string{"-directory-listen", "127.0.0.1:0"}
	drop := func(flagName string) []string {
		a := serveArgs(dir, listen...)
		var out []string
		for i := 0; i < len(a); i++ {
			if a[i] == flagName {
				i++
				continue
			}
			out = append(out, a[i])
		}
		return out
	}
	for _, f := range []string{"-profile", "-dir", "-kid", "-issuer", "-client-id", "-redirect", "-groups-claim", "-id-token-ttl", "-code-ttl", "-max-pending"} {
		if startsAnyway(drop(f)[1:]) {
			t.Errorf("serve started without %s", f)
		}
	}
	for name, a := range map[string][]string{
		"the production profile":                append(drop("-profile"), "-profile", "production"),
		"no listener":                           serveArgs(dir),
		"a directory on every interface":        serveArgs(dir, "-directory-listen", "0.0.0.0:0"),
		"a directory on a named interface":      serveArgs(dir, "-directory-listen", "localhost.invalid:0"),
		"a console on every interface in plain": serveArgs(dir, "-listen", "0.0.0.0:0"),
		"a certificate with no key":             serveArgs(dir, "-listen", "127.0.0.1:0", "-tls-cert-file", dir+"/tls.crt"),
		"a certificate that does not exist":     serveArgs(dir, "-listen", "127.0.0.1:0", "-tls-cert-file", dir+"/nope.crt", "-tls-key-file", dir+"/nope.key"),
		"a token life over 15 minutes":          append(drop("-id-token-ttl"), "-id-token-ttl", "16m", "-directory-listen", "127.0.0.1:0"),
		"a token life that is not a duration":   append(drop("-id-token-ttl"), "-id-token-ttl", "soon", "-directory-listen", "127.0.0.1:0"),
		"a redirect with a wildcard":            append(drop("-redirect"), "-redirect", "https://x.invalid/*", "-directory-listen", "127.0.0.1:0"),
		"an unknown flag":                       serveArgs(dir, "-directory-listen", "127.0.0.1:0", "-insecure"),
	} {
		if startsAnyway(a[1:]) {
			t.Errorf("%s: serve started", name)
		}
	}
	if err := os.Chmod(filepath.Join(dir, "private.pem"), 0o644); err != nil {
		t.Fatal(err)
	}
	if startsAnyway(serveArgs(dir, listen...)[1:]) {
		t.Error("serve used a private key that others can read")
	}
	if err := os.Chmod(filepath.Join(dir, "private.pem"), 0o600); err != nil {
		t.Fatal(err)
	}
	if !startsAnyway(serveArgs(dir, listen...)[1:]) {
		t.Fatal("the control: serve does not start with a private key only its owner can read")
	}
	if err := os.Chmod(filepath.Join(dir, "client.secret"), 0o644); err != nil {
		t.Fatal(err)
	}
	if startsAnyway(serveArgs(dir, listen...)[1:]) {
		t.Error("serve used a client secret that others can read")
	}
}

func TestServeRefusesRegistriesThatAreNotSyntheticBeforeItListens(t *testing.T) { // AGENT-25
	dir := filepath.Join(t.TempDir(), "idp")
	if _, err := runPrepare(t, dir, "-person", "ten_synthA:usr_ops1:ops"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "users.json"), []byte(strings.Replace(registry, `"SYNTHETIC"`, `"REAL"`, 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	out := &lockedBuffer{}
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	if err := serve(ctx, serveArgs(dir, "-directory-listen", "127.0.0.1:0")[1:], out, clock.System{}); err == nil || strings.Contains(out.String(), "directory ") {
		t.Fatalf("%v %q", err, out.String())
	}
}
