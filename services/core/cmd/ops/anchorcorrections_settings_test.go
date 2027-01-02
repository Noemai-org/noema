package main

// REC-07 (REQ-AUD-007, REQ-SEC-001, REQ-SEC-005; INV-11, INV-12, INV-29; A2390d, A2241): the ops process composes the anchor correction route. The Record key ring (identity core-record) and the two anchor
// store identities are file-mounted, read only by this process, and all given or none; with them the listener serves the correction route, without them it does not, and a file that any other process could
// read stops the start. All material is SYNTHETIC and made here; no assertion prints a key.

import (
	"context"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/record/anchor"
)

const syntheticRecordSeed = "11223344556677889900aabbccddeeff11223344556677889900aabbccddeeff"

// storeIdentity is a SYNTHETIC store identity document.
func storeIdentity(keyID string) string {
	return `{"schema_version":"1.0","region":"eu-west-1","bucket":"synthetic-anchors","key_id":"` + keyID + `","secret":"synthetic-secret-` + keyID + `"}`
}

// withCorrections adds the correction settings and their files to the environment of writeBuildEnv; every file is 0400.
func withCorrections(t *testing.T, e envMap) string {
	t.Helper()
	root := t.TempDir()
	for _, d := range []string{"record-keys", "anchor"} {
		if err := os.MkdirAll(filepath.Join(root, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	put := func(rel, body string) string {
		p := filepath.Join(root, rel)
		if err := os.WriteFile(p, []byte(body), 0o400); err != nil {
			t.Fatal(err)
		}
		return p
	}
	put("record-keys/core-record.ed25519.1.key", syntheticRecordSeed+"\n")
	e[EnvRecordKeyDir], e[EnvRecordKeyMaxActive] = filepath.Join(root, "record-keys"), "2"
	e[anchor.EnvWriterFile] = put("anchor/writer.json", storeIdentity("SYNTHETICWRITER"))
	e[anchor.EnvVerifierFile] = put("anchor/verifier.json", storeIdentity("SYNTHETICREADER"))
	return root
}

var correctionSettingNames = []string{EnvRecordKeyDir, EnvRecordKeyMaxActive, anchor.EnvWriterFile, anchor.EnvVerifierFile}

func buildOf(t *testing.T, e envMap) (*httptest.ResponseRecorder, error) {
	t.Helper()
	env := realEnv(e)
	s, err := loadSettings(env)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	l, closePools, err := build(ctx, env, clock.NewManual(mEpoch), s)
	if err != nil {
		return nil, err
	}
	defer closePools()
	rec := httptest.NewRecorder()
	l.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/v1/ops/tenants/ten_aa/anchor-corrections", strings.NewReader("{}")))
	return rec, nil
}

// REC-07, AGENT-16 (A2390d): the correction settings are all given or none; a missing one is named, and with none there is no route.
func TestTheCorrectionSettingsAreAllGivenOrNoneAndEachMissingOneIsNamed(t *testing.T) {
	e := writeBuildEnv(t, true)
	if s, err := loadSettings(realEnv(e)); err != nil || s.corrections != nil {
		t.Fatalf("no correction settings gave %v, %v; want none and no error", s.corrections, err)
	}
	withCorrections(t, e)
	if s, err := loadSettings(realEnv(e)); err != nil || s.corrections == nil {
		t.Fatalf("all correction settings gave %v, %v; want the settings", s.corrections, err)
	}
	for _, name := range correctionSettingNames {
		e := writeBuildEnv(t, true)
		withCorrections(t, e)
		delete(e, name)
		_, err := loadSettings(realEnv(e))
		if err == nil || !strings.Contains(err.Error(), name) {
			t.Errorf("without %s the error is %v; want it named", name, err)
		}
	}
}

// AGENT-16: an invalid value stops the start and the error names the setting, never the value.
func TestAnInvalidCorrectionSettingNamesTheSettingAndNotTheValue(t *testing.T) {
	for _, tc := range []struct{ name, bad string }{{EnvRecordKeyMaxActive, "none"}, {EnvRecordKeyMaxActive, "0"}, {EnvRecordKeyDir, "relative/secret-dir"}, {anchor.EnvWriterFile, "relative/secret.json"}, {anchor.EnvVerifierFile, "relative/secret.json"}} {
		e := writeBuildEnv(t, true)
		withCorrections(t, e)
		e[tc.name] = tc.bad
		_, err := loadSettings(realEnv(e))
		if err == nil || !strings.Contains(err.Error(), tc.name) || strings.Contains(err.Error(), tc.bad) {
			t.Errorf("%s=%q: error %v; want it to name the setting and not the value", tc.name, tc.bad, err)
		}
	}
}

// REQ-SEC-001 (A2390d): a person's correction needs the operator settings that verify the person; the correction settings without them do not start.
func TestTheCorrectionSettingsWithoutTheOperatorSettingsDoNotStart(t *testing.T) {
	e := writeBuildEnv(t, false)
	withCorrections(t, e)
	_, err := loadSettings(realEnv(e))
	if err == nil || !strings.Contains(err.Error(), EnvOperatorKeyDir) {
		t.Fatalf("correction settings with no operator settings gave %v; want a refusal naming %s", err, EnvOperatorKeyDir)
	}
}

// REC-07 (A2390d): with the settings the listener `build` returns serves the correction route and it answers 401 to a caller with no verified certificate; with no settings the route does not exist (404).
func TestBuildMountsTheCorrectionRouteAndItRefusesACallerWithNoOperatorIdentity(t *testing.T) {
	e := writeBuildEnv(t, true)
	withCorrections(t, e)
	rec, err := buildOf(t, e)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("the correction route answered %d, want 401 (the route exists and refuses a caller with no certificate)", rec.Code)
	}
	rec, err = buildOf(t, writeBuildEnv(t, true))
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if rec.Code != http.StatusNotFound {
		t.Fatalf("with no correction settings the route answered %d, want 404 (no route)", rec.Code)
	}
}

// REC-07 (A2390d): the route of the settings is a real corrector: the Record key ring is core-record's, the reader is the read-only identity and the store the put-only one, and they are two clients.
func TestTheCorrectionRouteOfTheSettingsIsACorrectorOverTheRecordKeyAndTheTwoStoreIdentities(t *testing.T) {
	e := writeBuildEnv(t, true)
	withCorrections(t, e)
	env := realEnv(e)
	s, err := loadSettings(env)
	if err != nil {
		t.Fatal(err)
	}
	route, err := anchorCorrectionRouteOf(env, clock.NewManual(mEpoch), s, pools{}, nil, func() (string, error) { return "corr_x", nil })
	if err != nil || route == nil {
		t.Fatalf("anchorCorrectionRouteOf gave %v, %v; want a route", route, err)
	}
	c, ok := route.(*anchorCorrector)
	if !ok {
		t.Fatalf("the route is %T, want *anchorCorrector", route)
	}
	key := c.corrector.Signer.Newest().ID()
	if key != "core-record.ed25519.1" {
		t.Fatalf("the corrector signs as %q, want the Record key core-record.ed25519.1", key)
	}
	if c.corrector.Reader == nil || c.corrector.Store == nil || c.verifier == nil || c.recorder.Writer.Logins == nil || c.timeout != s.switchTimeout || c.recorder.Writer.Timeout != s.switchTimeout {
		t.Fatalf("the corrector is not fully composed: %+v", c)
	}
	if any(c.corrector.Reader) == any(c.corrector.Store) {
		t.Fatal("the reader and the store are one client; they are two identities, read-only and put-only")
	}
}

// REQ-SEC-005, INV-29 (A2390d): a file another process could read, or that is not a regular file, stops the start; the error names the setting and never a path or a key.
func TestAFileOtherProcessesCouldReadStopsTheStartAndTheErrorNamesNoKey(t *testing.T) {
	type breakIt func(t *testing.T, root string)
	chmod := func(rel string, mode os.FileMode) breakIt {
		return func(t *testing.T, root string) {
			if err := os.Chmod(filepath.Join(root, rel), mode); err != nil {
				t.Fatal(err)
			}
		}
	}
	replaceWithLink := func(rel string) breakIt {
		return func(t *testing.T, root string) {
			p := filepath.Join(root, rel)
			if err := os.Rename(p, p+".real"); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(p+".real", p); err != nil {
				t.Fatal(err)
			}
		}
	}
	replaceWithDir := func(rel string) breakIt {
		return func(t *testing.T, root string) {
			p := filepath.Join(root, rel)
			if err := os.Remove(p); err != nil {
				t.Fatal(err)
			}
			if err := os.Mkdir(p, 0o700); err != nil {
				t.Fatal(err)
			}
		}
	}
	const key, writer, reader = "record-keys/core-record.ed25519.1.key", "anchor/writer.json", "anchor/verifier.json"
	cases := map[string]struct {
		breakIt breakIt
		setting string
	}{}
	for _, f := range []struct{ rel, setting string }{{key, EnvRecordKeyDir}, {writer, anchor.EnvWriterFile}, {reader, anchor.EnvVerifierFile}} {
		for _, m := range []os.FileMode{0o440, 0o444, 0o404, 0o600, 0o640, 0o200, 0o000} {
			cases[f.rel+" mode "+m.String()] = struct {
				breakIt breakIt
				setting string
			}{chmod(f.rel, m), f.setting}
		}
		cases[f.rel+" symbolic link"] = struct {
			breakIt breakIt
			setting string
		}{replaceWithLink(f.rel), f.setting}
		cases[f.rel+" not a regular file"] = struct {
			breakIt breakIt
			setting string
		}{replaceWithDir(f.rel), f.setting}
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			e := writeBuildEnv(t, true)
			root := withCorrections(t, e)
			tc.breakIt(t, root)
			_, err := buildOf(t, e)
			if err == nil {
				t.Fatal("the process started with a file that other processes could read; want a refusal")
			}
			text := err.Error()
			if !strings.Contains(text, tc.setting) {
				t.Errorf("the error %q does not name %s", text, tc.setting)
			}
			for _, leak := range []string{syntheticRecordSeed, "synthetic-secret", root, hex.EncodeToString([]byte(syntheticRecordSeed))} {
				if strings.Contains(text, leak) {
					t.Errorf("the error leaks %q", leak)
				}
			}
		})
	}
}

// REQ-SEC-001, INV-29 (A2390d): the correction is signed by the Record key and only by it. A ring directory that holds the admin key or a key of another identity does not start, and the directory of
// the admin ring is not the directory of the Record ring.
func TestTheRecordKeyRingHoldsOnlyTheRecordKeyAndIsNotTheAdminRing(t *testing.T) {
	e := writeBuildEnv(t, true)
	root := withCorrections(t, e)
	if err := os.WriteFile(filepath.Join(root, "record-keys", "admin.ed25519.1.key"), []byte(strings.Repeat("ab", 32)), 0o400); err != nil {
		t.Fatal(err)
	}
	if _, err := buildOf(t, e); err == nil || !strings.Contains(err.Error(), EnvRecordKeyDir) {
		t.Fatalf("a Record ring directory with the admin key gave %v; want a refusal naming %s", err, EnvRecordKeyDir)
	}
	e = writeBuildEnv(t, true)
	withCorrections(t, e)
	e[EnvRecordKeyDir] = e[EnvKeyDir] // the admin ring's own directory
	if _, err := buildOf(t, e); err == nil || !strings.Contains(err.Error(), EnvRecordKeyDir) {
		t.Fatalf("the admin ring directory as the Record ring gave %v; want a refusal naming %s", err, EnvRecordKeyDir)
	}
}

// SEC-14 (A2390d): the put-only identity and the read-only one are two identities; one file, or one key ID in both, is refused.
func TestTheTwoAnchorStoreIdentitiesAreTwoIdentities(t *testing.T) {
	e := writeBuildEnv(t, true)
	withCorrections(t, e)
	e[anchor.EnvVerifierFile] = e[anchor.EnvWriterFile]
	if _, err := buildOf(t, e); err == nil || !strings.Contains(err.Error(), anchor.EnvVerifierFile) {
		t.Fatalf("one file for both identities gave %v; want a refusal naming %s", err, anchor.EnvVerifierFile)
	}
	e = writeBuildEnv(t, true)
	root := withCorrections(t, e)
	same := filepath.Join(root, "anchor", "verifier-same.json")
	if err := os.WriteFile(same, []byte(storeIdentity("SYNTHETICWRITER")), 0o400); err != nil {
		t.Fatal(err)
	}
	e[anchor.EnvVerifierFile] = same
	if _, err := buildOf(t, e); err == nil || !strings.Contains(err.Error(), anchor.EnvVerifierFile) {
		t.Fatalf("one key ID in both identities gave %v; want a refusal naming %s", err, anchor.EnvVerifierFile)
	}
}
