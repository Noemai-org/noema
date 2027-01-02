package main

// A1172 (G1 owner's order of 11 Dec 2026): the whole core composed with SYNTHETIC inputs for every setting and every seam, and /readyz must report no gap. The settings are the ones the bench
// Compose file gives the core (deploy/compose/bench-stack.yml, the `core` service), every one of them, so a setting the stack sets and this test does not is a test failure. A path
// in a setting is replaced by a synthetic file or directory made here; no value is a real secret. The seams are the production ones (productionDeps): nothing stands in for a seam that
// is missing, so what /readyz names is exactly what G1 still lacks. REQ-STM-001; INV-12, INV-14, INV-29, INV-30; AGENT-16.

import (
	"bufio"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/edge"
	"github.com/Noemai-org/noema/services/core/edge/edgetest"
	"github.com/Noemai-org/noema/services/core/edge/oidcidp/idptest"
	"github.com/Noemai-org/noema/services/core/evidence/effectsource"
	"github.com/Noemai-org/noema/services/core/evidence/portread"
	"github.com/Noemai-org/noema/services/core/evidence/readseal"
	"github.com/Noemai-org/noema/services/core/orchestrator"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/ids"
	"github.com/Noemai-org/noema/services/core/trust/packset"
)

const fullTenant = "ten_alpha"

// benchCoreSettings reads the `environment:` of the `core` service of the bench Compose file: name to the literal value, with ${X:-d} as d and ${X:?...} as a synthetic number.
func benchCoreSettings(t *testing.T) map[string]string {
	t.Helper()
	out := map[string]string{}
	for _, name := range []string{"docker-compose.yml", "bench-stack.yml"} { // the base file's core service, then the bench overlay's (a later value replaces an earlier one, as Compose merges)
		coreSettingsOf(t, filepath.Join("..", "..", "..", "..", "deploy", "compose", name), out)
	}
	if len(out) < 100 {
		t.Fatalf("read %d core settings from the Compose files; the parser is wrong", len(out))
	}
	return out
}

func coreSettingsOf(t *testing.T, path string, out map[string]string) {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	inCore, inEnv := false, false
	line := regexp.MustCompile(`^      (NOEMA_[A-Z0-9_]+): *(.*?) *$`)
	dflt := regexp.MustCompile(`\$\{[A-Z_0-9]+:-([^}]*)\}`)
	must := regexp.MustCompile(`\$\{[A-Z_0-9]+:\?[^}]*\}`)
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	for sc.Scan() {
		s := sc.Text()
		switch {
		case strings.HasPrefix(s, "  core:"):
			inCore, inEnv = true, false
		case inCore && regexp.MustCompile(`^  [a-z]`).MatchString(s):
			inCore, inEnv = false, false
		case inCore && strings.HasPrefix(s, "    environment:"):
			inEnv = true
		case inCore && inEnv && regexp.MustCompile(`^    [a-z]`).MatchString(s):
			inEnv = false
		}
		if m := line.FindStringSubmatch(s); inCore && inEnv && m != nil {
			v := strings.Trim(m[2], `"`)
			v = dflt.ReplaceAllString(v, "$1")
			v = must.ReplaceAllString(v, "1048576")
			out[m[1]] = v
		}
	}
}

// fullEnv gives each setting a synthetic value of its kind: a directory of one login per served tenant for a DSN directory, a directory with one SYNTHETIC key for a key directory, a
// file for a file setting, the repository's own packs and currencies for those two. Everything else keeps the Compose literal.
func fullEnv(t *testing.T) envMap {
	t.Helper()
	e := envMap{}
	root := filepath.Join("..", "..", "..", "..")
	iss := edgetest.NewIssuer(t)
	for k, v := range benchCoreSettings(t) {
		e[k] = v
	}

	ca := newTestCA(t, "synthetic-ca")
	crt, key := ca.issue(t, "core", false)
	mt := writeMTLS(t, crt, key, ca.pem)
	e[EnvModelClientCertFile], e[EnvModelClientKeyFile], e[EnvModelCAFile] = mt.cert, mt.key, mt.ca
	e[EnvPackDir] = filepath.Join(root, "packs")
	if _, fromProvider := e[EnvIdpIssuer]; fromProvider {
		// A2222: the bench stack's core takes its sessions from the identity provider (NOEMA_IDP_*) and holds no verifier of the synthetic session beside it (the core refuses two sources). The provider
		// is the bench provider of the adapter's own tests, a real HTTP server on a loopback port, with the files it needs; the Compose literals of the twelve settings give way to its values.
		for k, v := range idpEnvOf(t, idptest.New(t, "ES256"), "5s") {
			e[k] = v
		}
		e[EnvIdpTenants] = fullTenant
	} else {
		for k, v := range sessionEnv(t, iss) {
			e[k] = v
		}
		e[edge.EnvTenants] = fullTenant
	}
	for k, v := range e {
		switch {
		case strings.HasSuffix(k, "_DSN_DIR") && k != EnvRecordReadDSNDir:
			d, _ := dsnDir(t, map[string]string{fullTenant: synthDSN(loginOf(k))})
			e[k] = d
		case k == EnvRecordReadDSNDir:
			d, _ := dsnDir(t, map[string]string{fullTenant: synthDSN("record_read")})
			e[k] = d
		case k == EnvGrantSigningKeyDir:
			d := t.TempDir()
			writeKey(t, d, "trust.ed25519.1.key", strings.Repeat("a1", 32), 0o400)
			writeKey(t, d, "trust.ed25519.2.key", strings.Repeat("b2", 32), 0o400)
			e[k] = d
		case k == EnvGrantPublicKeyDir: // empty: Trust's custody writes the public halves of its keys there at start (SEC-20)
			e[k] = t.TempDir()
		case k == "NOEMA_QUALIFICATION_KEY_DIR":
			d := t.TempDir()
			writeKey(t, d, "qualification.hmac.1.key", strings.Repeat("c3", 32), 0o400)
			e[k] = d
		case strings.HasSuffix(k, "_KEY_DIR"):
			d := t.TempDir()
			writeKey(t, d, keyNameOf(k)+".ed25519.1.key", aSeed, 0o400)
			e[k] = d
		case strings.HasSuffix(k, "_KEY_FILE") && strings.HasPrefix(v, "/run/") && (k == EnvExplainerKeyFile || k == EnvEvidenceKeyFile):
			d := t.TempDir()
			name := filepath.Base(v)
			writeKey(t, d, name, aSeed, 0o400)
			e[k] = filepath.Join(d, name)
		case k == EnvModelClientCertFile || k == EnvModelClientKeyFile || k == EnvModelCAFile:
			// set above
		case k == "NOEMA_TEMPORAL_TLS_CA_FILE":
			e[k] = mt.ca
		case k == EnvTemporalTLSCert:
			e[k] = mt.cert
		case k == EnvTemporalTLSKey:
			e[k] = mt.key
		case k == EnvCurrenciesFile:
			e[k] = filepath.Join(root, "contracts", "currencies.json")
		case strings.HasSuffix(k, "_FILE") && strings.HasPrefix(v, "/run/"):
			d := t.TempDir()
			f := filepath.Join(d, filepath.Base(v))
			if err := os.WriteFile(f, []byte(fmt.Sprintf("%x", sha256.Sum256([]byte(k)))+"\n"), 0o400); err != nil {
				t.Fatal(err)
			}
			e[k] = f
		}
	}
	governedTargetsOf(t, e)
	return e
}

// governedTargetsOf gives the governed connector's settings, as the overlay of the bench that has a target gives them (deploy/compose/bench-gw1.yml): the target of record is the only system the core
// acts on (A2309), so without them there is no write path. Nothing answers at the address: the composition dials no target.
func governedTargetsOf(t *testing.T, e envMap) {
	t.Helper()
	command := ""
	for _, d := range packDescriptors(t) {
		if d.GovernedWrite != nil && d.AdapterBinding != nil {
			command = d.AdapterBinding.Command
		}
	}
	raw, _, _ := rcvBindingFile(t, command)
	var binding struct {
		Kinds map[string]string `json:"kinds"`
	}
	if err := json.Unmarshal(raw, &binding); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	write := func(name string, b []byte) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, b, 0o400); err != nil {
			t.Fatal(err)
		}
		return p
	}
	token := func(use string) string {
		return write(use, []byte(fmt.Sprintf("%x\n", sha256.Sum256([]byte("SYNTHETIC "+use)))))
	}
	read, writes := token("read_token"), token("write_token")
	targets := map[string]map[string]string{}
	for _, name := range binding.Kinds {
		targets[name] = map[string]string{"base_url": "http://127.0.0.1:9", "read_token_file": read, "write_token_file": writes}
	}
	doc, err := json.Marshal(targets)
	if err != nil {
		t.Fatal(err)
	}
	e[effectsource.EnvBindingFile], e[effectsource.EnvTargetsFile], e[effectsource.EnvTenant] = write("binding.json", raw), write("targets.json", doc), fullTenant
}

func keyNameOf(setting string) string {
	switch setting {
	case EnvOrchestratorKeyDir:
		return "core-workflows"
	case EnvEdgeKeyDir:
		return "core-edge"
	case EnvExecutionKeyDir:
		return "core-execution"
	case EnvOutcomeKeyDir:
		return "core-outcome"
	case EnvTrustKeyDir:
		return "core-trust"
	}
	return "core-" + strings.ToLower(strings.TrimSuffix(strings.TrimPrefix(setting, "NOEMA_"), "_KEY_DIR"))
}

// A1172: the whole core, every setting, every seam, SYNTHETIC. /readyz reports no gap; when it does, the test prints the full list of them, one per line, which is the G1 work list.
func TestTheWholeCoreComposesWithEverySettingAndSeamAndReadyzReportsNoGap(t *testing.T) {
	e := fullEnv(t)
	clk := clock.NewManual(time.Date(2026, 12, 11, 9, 0, 0, 0, time.UTC))
	var sink strings.Builder
	d := productionDeps()
	d = withNoRouteStart(d)
	d.StandingStart = noStandingStart // the tenants' logins are lazy here and cannot answer; the real start-up check runs against a real database in compose_standing_test.go
	var log []string
	var packs *packRegistry
	wire := d.WireTrust
	d.WireTrust = func(in trustWiringIn) (trustWired, error) { // the tenant's pack bindings are read from Postgres: a synthetic set, bound with a locale, stands for that read (A1195)
		packs = in.Understanding.Packs
		w, err := wire(in)
		if err != nil {
			return w, err
		}
		set := realSetBoundTo(t, "en-NG") // the real packs, each with the members the write path reads (A1397)
		w.PackSets = map[string]packset.Set{fullTenant: set}
		return w, nil
	}
	d.Surfaces.Recovery = &sfReader{}                        // the Postgres list of idle investigations is not on this test's machine: a reader that lists none lets the startup pass end by itself, so /readyz never depends on when it ends
	d.WorkerDial = mcWorkerDeps(&log, nil, false).WorkerDial // the Temporal server is infrastructure, not a seam of the core: a synthetic connection stands for it, and nothing else is replaced
	p, err := newProcess(t.Context(), mcEnvOf(e), clk, ids.New(clk, nil), &sink, d)
	if p != nil && p.Close != nil {
		t.Cleanup(p.Close)
	}
	if err != nil {
		t.Fatalf("the composition stopped on a setting (the error names it, never its value): %v", err)
	}
	if p.Surfaces == nil || p.Surfaces.Recovery == nil { // a gap of the recovery surface leaves no pass to wait for: say what /readyz names instead of dereferencing nothing
		rec := httptest.NewRecorder()
		p.Handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/readyz", nil))
		t.Fatalf("the recovery surface was not built; /readyz is %d, the G1 work list:\n  %s", rec.Code, strings.ReplaceAll(rec.Body.String(), ", ", "\n  "))
	}
	if packs.owner.own == nil {
		t.Error("nothing can say whose a named resource is: the composed Ownership is not given to the Interpreters (AMB-01)")
	}
	if p.Surfaces.Recovery == nil {
		rec := httptest.NewRecorder()
		p.Handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/readyz", nil))
		t.Fatalf("recovery is not built; /readyz is %d:\n  %s", rec.Code, strings.ReplaceAll(rec.Body.String(), ", ", "\n  "))
	}
	<-p.Surfaces.Recovery.Done() // the pass has ended, whatever the machine's load: the answer below is the same on a quiet machine and a loaded one (no sleep, no retry)
	rec := httptest.NewRecorder()
	p.Handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/readyz", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("/readyz is %d, the G1 work list (each gap is one line, in the order /readyz names them):\n  %s", rec.Code, strings.ReplaceAll(rec.Body.String(), ", ", "\n  "))
	}
	if router, ok := composedReads(p.Components.Ports.Evidence); !ok || !isGenericRead(router[fullTenant].(*readseal.Adapter).Transactions) { // EVD-07: /readyz 200 is of a core whose evidence is read through the generic reader
		t.Fatalf("the composed core does not read the tenant's transactions through the generic reader (%T)", p.Components.Ports.Evidence)
	}
	if targets, known := freshTargetsOf(p.Components.Ports.Evidence); !known || len(targets[fullTenant]) == 0 { // RES-04, INV-20: /readyz cannot see it either; without a reader the check before each write knows no compensation and no freeze
		t.Fatalf("the check before a write has no reader of the tenant's targets (%T)", p.Components.Ports.Evidence)
	}
	if h := p.Components.heldSlots; h == nil || h.views[fullTenant] == nil || len(h.families) == 0 { // EXE-05, INV-37: /readyz cannot see it either; without the view Trust allows a write whose slot is held
		t.Fatalf("the composed Trust has no view of the tenant's effect slots (%+v)", h)
	}
	if p.Components.OutcomeWatch.Arrivals.Verifiers[fullTenant] == nil { // /readyz cannot see it: without the orchestrator's recorder the round verifies nothing and every handoff stays ESCALATING (A1869)
		t.Fatal("the composed watch does not verify the tenant's handoffs")
	}
}

// composedReads is the process's own Evidence, behind the gate (UND-07) and with or without the held reads in front of it (A1396).
func composedReads(e orchestrator.Evidence) (tenantEvidence, bool) {
	if gate, ok := e.(evidenceGate); ok {
		e = gate.base
	}
	if held, ok := e.(routedEvidence); ok {
		e = held.base
	}
	router, ok := e.(tenantEvidence)
	return router, ok && router[fullTenant] != nil
}

func isGenericRead(r readseal.Transactions) bool {
	g, ok := r.(*portread.TransactionReader)
	return ok && g.Source != nil
}

// An error from the Execution side's build still hands back a closer that can be called: newProcess calls it on the way out, and a nil one panicked the process instead of naming the setting.
func TestAnExecutionSideThatCannotBeBuiltStillGivesACloser(t *testing.T) {
	e := fullEnv(t)
	delete(e, EnvOutcomeDSNDir)
	_, closer, err := buildExecution(t.Context(), mcEnvOf(e))
	if err == nil || closer == nil {
		t.Fatalf("closer %v, error %v; want an error that names the setting and a closer", closer != nil, err)
	}
	closer()
}

// loginOf is the database user a power's login has for the served tenant: the powers that check it name it `<power>_rw__<tenant>`: Execution and Outcome, and the signing-outage tracker, whose login is the
// tenant's own orchestrator login (A2401, INV-29; the bench core sets that directory since SEC-24 deploy).
func loginOf(setting string) string {
	switch setting {
	case EnvExecutionDSNDir:
		return "execution_rw__" + fullTenant
	case EnvOutcomeDSNDir:
		return "outcome_rw__" + fullTenant
	case EnvSigningOutageDSNDir:
		return outageLoginGroup + "__" + fullTenant
	}
	return strings.ToLower(strings.TrimSuffix(strings.TrimPrefix(setting, "NOEMA_"), "_DSN_DIR"))
}
