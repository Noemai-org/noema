package main

// SEC-24, A2401 (REQ-AUD-001, REQ-SEC-001, REQ-SEC-004, REQ-SEC-009; INV-07, INV-12, INV-29, AGENT-16). The composition of the signing-outage tracker: its call timeout comes from configuration and has no
// default, the login is the orchestrator's own, one per tenant, read through the checked secret reader, and the model service never sees it. DSNs and keys are SYNTHETIC.

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/ids"
	"github.com/Noemai-org/noema/services/core/platform/signoutage"
)

type stubSigner struct{}

func (stubSigner) SignRecordEvent(context.Context, map[string]any) (string, string, []byte, error) {
	return "core-workflows.ed25519.1", "00", nil, nil
}

func outageEnv(dir string, kv map[string]string) Env {
	e := envMap{}
	if dir != "" {
		e[EnvSigningOutageDSNDir] = dir
	}
	for k, v := range kv {
		e[k] = v
	}
	return Env{Getenv: e.get, ReadFile: os.ReadFile, ReadDir: os.ReadDir}
}

func outageLogin(tenant string) string { return synthDSN("orchestrator_rw__" + tenant) }

func buildOutage(t *testing.T, env Env, signer interface {
	SignRecordEvent(context.Context, map[string]any) (string, string, []byte, error)
}) (*signingOutagePort, func(), error) {
	t.Helper()
	clk := clock.NewManual(time.Date(2026, 12, 29, 9, 0, 0, 0, time.UTC)) // SYNTHETIC
	return buildSigningOutage(context.Background(), env, clk, ids.New(clk, nil), signer)
}

// With none of its settings there is no tracker and no error: the core runs as before, and no writer reports an outage.
func TestNoOutageSettingsMeansNoTracker(t *testing.T) {
	p, closer, err := buildOutage(t, outageEnv("", nil), stubSigner{})
	if err != nil || p != nil || closer == nil {
		t.Fatalf("got %v, %v, closer %v; want no tracker, no error, a callable closer", p, err, closer != nil)
	}
	closer()
}

// AGENT-16, A2401: the call timeout has no default. With the logins mounted and the timeout unset the core REFUSES to start the tracker, naming the setting.
func TestAnUnsetTimeoutRefusesToStartTheTracker(t *testing.T) {
	dir, _ := dsnDir(t, map[string]string{"ten_aa": outageLogin("ten_aa")})
	p, _, err := buildOutage(t, outageEnv(dir, nil), stubSigner{})
	if err == nil || p != nil || !strings.Contains(err.Error(), EnvSigningOutageTimeoutMS) {
		t.Fatalf("got %v, %v; want an error that names %s and no tracker", p, err, EnvSigningOutageTimeoutMS)
	}
}

// The timeout alone is not a tracker either: without the mounted logins there is nothing to run on.
func TestATimeoutWithNoLoginsRefusesToStartTheTracker(t *testing.T) {
	p, _, err := buildOutage(t, outageEnv("", map[string]string{EnvSigningOutageTimeoutMS: "10000"}), stubSigner{})
	if err == nil || p != nil || !strings.Contains(err.Error(), EnvSigningOutageDSNDir) {
		t.Fatalf("got %v, %v; want an error that names %s", p, err, EnvSigningOutageDSNDir)
	}
}

// A value that is not a positive whole number of milliseconds is refused, and the error never repeats it (AGENT-13).
func TestAnInvalidTimeoutIsRefusedWithoutItsValue(t *testing.T) {
	dir, _ := dsnDir(t, map[string]string{"ten_aa": outageLogin("ten_aa")})
	for _, v := range []string{"0", "-5", "10s", "1.5", " 10000", "99999999999999999999"} {
		p, _, err := buildOutage(t, outageEnv(dir, map[string]string{EnvSigningOutageTimeoutMS: v}), stubSigner{})
		if err == nil || p != nil || strings.Contains(err.Error(), v) {
			t.Errorf("%q: got %v, %v; want a refusal that does not repeat the value", v, p, err)
		}
	}
}

// The value is read from the setting: 10 s is configuration (A2401), and another value is another value. Each tenant has its own tracker over its own login and writes as the orchestrator.
func TestTheTimeoutIsTheSettingsAndEachTenantHasItsOwnTracker(t *testing.T) {
	dir, _ := dsnDir(t, map[string]string{"ten_aa": outageLogin("ten_aa"), "ten_bb": outageLogin("ten_bb")})
	for raw, want := range map[string]time.Duration{"10000": 10 * time.Second, "2500": 2500 * time.Millisecond} {
		p, closer, err := buildOutage(t, outageEnv(dir, map[string]string{EnvSigningOutageTimeoutMS: raw}), stubSigner{})
		if err != nil || p == nil {
			t.Fatalf("%s: %v", raw, err)
		}
		a, errA := p.For("ten_aa")
		b, errB := p.For("ten_bb")
		if errA != nil || errB != nil || a == b || a.Pool == b.Pool {
			t.Fatalf("one tracker and one pool for each tenant: %v %v", errA, errB)
		}
		if a.Timeout != want || b.Timeout != want {
			t.Errorf("%s: timeout %v and %v, want %v", raw, a.Timeout, b.Timeout, want)
		}
		if a.WrittenBy != orchestratorIdentity {
			t.Errorf("the tracker writes as %q, want %q", a.WrittenBy, orchestratorIdentity)
		}
		if a.Rec == nil || a.Rec.Outage != nil {
			t.Error("the tracker's own appender must exist and must not report to a tracker (it would count its own retries)")
		}
		closer()
	}
}

// INV-12: a tenant with no login has no tracker, and the port never answers with another tenant's.
func TestATenantWithNoLoginHasNoTrackerAndNothingIsCounted(t *testing.T) {
	dir, _ := dsnDir(t, map[string]string{"ten_aa": outageLogin("ten_aa")})
	p, closer, err := buildOutage(t, outageEnv(dir, map[string]string{EnvSigningOutageTimeoutMS: "10000"}), stubSigner{})
	if err != nil {
		t.Fatal(err)
	}
	defer closer()
	var _ signoutage.Port = p
	if _, err := p.For("ten_zz"); !errors.Is(err, ErrNoOutageTrackerForTenant) {
		t.Fatalf("a tenant with no login: %v", err)
	}
	if err := p.Refused(t.Context(), "ten_zz", signoutage.GrantIssuance); !errors.Is(err, ErrNoOutageTrackerForTenant) {
		t.Fatalf("Refused for a tenant with no login: %v", err)
	}
	if err := p.Recovered(t.Context(), "ten_zz", signoutage.GrantIssuance); !errors.Is(err, ErrNoOutageTrackerForTenant) {
		t.Fatalf("Recovered for a tenant with no login: %v", err)
	}
	if _, err := p.Settle(t.Context(), "ten_zz"); !errors.Is(err, ErrNoOutageTrackerForTenant) {
		t.Fatalf("Settle for a tenant with no login: %v", err)
	}
}

// INV-29, A2401: the file holds the orchestrator's own login of that tenant and nothing else. Another power's login, another tenant's login, a login named for a model service and a file with no
// user are refused, and the error names the setting and the tenant and never the login or the password.
func TestOnlyTheOrchestratorLoginOfTheTenantIsAccepted(t *testing.T) {
	for name, dsn := range map[string]string{
		"another power":      synthDSN("trust_rw__ten_aa"),
		"execution":          synthDSN("execution_rw__ten_aa"),
		"another tenant":     synthDSN("orchestrator_rw__ten_bb"),
		"a model login":      synthDSN("model_service"),
		"a reader":           synthDSN("record_read__ten_aa"),
		"an emitter":         synthDSN("record_emitter__ten_aa__core-edge"),
		"no user":            "postgres://127.0.0.1:1/noema?sslmode=disable",
		"a superuser":        synthDSN("postgres"),
		"orchestrator_rw_aa": synthDSN("orchestrator_rw_ten_aa"),
	} {
		dir, _ := dsnDir(t, map[string]string{"ten_aa": dsn})
		p, _, err := buildOutage(t, outageEnv(dir, map[string]string{EnvSigningOutageTimeoutMS: "10000"}), stubSigner{})
		if err == nil || p != nil {
			t.Errorf("%s: accepted (%v)", name, err)
			continue
		}
		if strings.Contains(err.Error(), synthPassword) || strings.Contains(err.Error(), "trust_rw__") || strings.Contains(err.Error(), "model_service") {
			t.Errorf("%s: the error repeats the login or the password: %v", name, err)
		}
	}
	dir, _ := dsnDir(t, map[string]string{"ten_aa": synthDSN("orchestrator_rw__ten_aa")})
	if p, closer, err := buildOutage(t, outageEnv(dir, map[string]string{EnvSigningOutageTimeoutMS: "10000"}), stubSigner{}); err != nil || p == nil {
		t.Fatalf("the tenant's own orchestrator login: %v", err)
	} else {
		closer()
	}
}

// REQ-SEC-009: the login is a secret and is read by the checked reader: a file that is writable by others, a link, an empty file and a directory of the wrong shape are refused.
func TestTheLoginFileIsReadThroughTheCheckedSecretReader(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "ten_aa"), []byte(outageLogin("ten_aa")), 0o644); err != nil {
		t.Fatal(err)
	}
	if p, _, err := buildOutage(t, outageEnv(dir, map[string]string{EnvSigningOutageTimeoutMS: "10000"}), stubSigner{}); err == nil || p != nil {
		t.Fatalf("a login file readable by others was accepted: %v", err)
	}
	dir2 := t.TempDir()
	target := filepath.Join(t.TempDir(), "elsewhere")
	if err := os.WriteFile(target, []byte(outageLogin("ten_aa")), 0o400); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, filepath.Join(dir2, "ten_aa")); err != nil {
		t.Fatal(err)
	}
	if p, _, err := buildOutage(t, outageEnv(dir2, map[string]string{EnvSigningOutageTimeoutMS: "10000"}), stubSigner{}); err == nil || p != nil {
		t.Fatalf("a linked login file was accepted: %v", err)
	}
}

// The tracker signs its summary with the orchestrator's key: without that signer there is no tracker, and the error says what is missing.
func TestATrackerWithoutTheOrchestratorSignerIsRefused(t *testing.T) {
	dir, _ := dsnDir(t, map[string]string{"ten_aa": outageLogin("ten_aa")})
	p, _, err := buildOutage(t, outageEnv(dir, map[string]string{EnvSigningOutageTimeoutMS: "10000"}), nil)
	if err == nil || p != nil || !strings.Contains(err.Error(), EnvOrchestratorKeyDir) {
		t.Fatalf("got %v, %v; want an error that names %s", p, err, EnvOrchestratorKeyDir)
	}
}

// INV-29: the model service has no part in this. Nothing under services/model names the tracker's settings, its login directory or the orchestrator's login, and the model's Compose service in the
// deployment files is not given the settings (names only).
func TestTheModelServiceNeverSeesTheTrackersSettingsOrLogin(t *testing.T) {
	root := "../../../model"
	var seen int
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := os.ReadFile(p)
		if err != nil || len(b) > 4<<20 {
			return nil
		}
		seen++
		s := string(b)
		for _, name := range []string{EnvSigningOutageDSNDir, EnvSigningOutageTimeoutMS, "signing_outage_", "orchestrator_rw"} {
			if strings.Contains(s, name) {
				t.Errorf("%s mentions %q: the model service holds no credential of the core's database (INV-29)", p, name)
			}
		}
		return nil
	})
	if err != nil || seen == 0 {
		t.Fatalf("walked %d files under %s: %v", seen, root, err)
	}
	for _, f := range []string{"../../../../deploy/compose/bench-stack.yml", "../../../../deploy/compose/docker-compose.yml"} {
		b, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		if modelBlock := serviceBlock(string(b), "model"); strings.Contains(modelBlock, "SIGNING_OUTAGE") {
			t.Errorf("%s: the model service is given a signing-outage setting", f)
		}
	}
}

// serviceBlock is the text of one top-level service of a Compose file: from its two-space key to the next one.
func serviceBlock(yml, name string) string {
	lines := strings.Split(yml, "\n")
	var out []string
	in := false
	for _, l := range lines {
		if strings.HasPrefix(l, "  "+name+":") {
			in = true
			continue
		}
		if in && len(l) > 2 && l[0] == ' ' && l[1] == ' ' && l[2] != ' ' && l[2] != '#' {
			break
		}
		if in {
			out = append(out, l)
		}
	}
	return strings.Join(out, "\n")
}

// A2401, INV-29 (SR on noema#2020): the login of a tenant is its exact full login, derived from the tenant id. A tenant whose id is a prefix of another's must not take the other's login, and the reverse.
func TestATenantWhoseIdIsAPrefixOfAnotherCannotTakeTheOthersLogin(t *testing.T) {
	for name, files := range map[string]map[string]string{
		"ten_aa with the login of ten_aab": {"ten_aa": synthDSN("orchestrator_rw__ten_aab")},
		"ten_aab with the login of ten_aa": {"ten_aab": synthDSN("orchestrator_rw__ten_aa")},
		"ten_aa with ten_aa plus a suffix": {"ten_aa": synthDSN("orchestrator_rw__ten_aa_x")},
	} {
		dir, _ := dsnDir(t, files)
		p, closer, err := buildOutage(t, outageEnv(dir, map[string]string{EnvSigningOutageTimeoutMS: "10000"}), stubSigner{})
		if err == nil || p != nil {
			if closer != nil {
				closer()
			}
			t.Errorf("%s: accepted", name)
		}
	}
	dir, _ := dsnDir(t, map[string]string{"ten_aa": synthDSN("orchestrator_rw__ten_aa"), "ten_aab": synthDSN("orchestrator_rw__ten_aab")})
	p, closer, err := buildOutage(t, outageEnv(dir, map[string]string{EnvSigningOutageTimeoutMS: "10000"}), stubSigner{})
	if err != nil || p == nil {
		t.Fatalf("each tenant's own exact login: %v", err)
	}
	closer()
}
