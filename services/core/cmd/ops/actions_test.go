package main

// UI-08 slice 2 (REQ-TRU-017, REQ-SEC-001, REQ-OPS-002; INV-12; AGENT-16; A2021, A2022, A2023): the ops process composes the person's own token path. The settings are all given or none (none: no person's act is
// accepted, so a release is refused for every caller); the token reader is the console's one fixed-algorithm check, with the tenant of the route; the permissions are the enterprise's groups mapped by the
// same file as the console's. SYNTHETIC provider, people and keys, made here.

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/console/oidc/idptest"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/operatoraction"
	"github.com/Noemai-org/noema/services/core/trust/modes"
	"github.com/Noemai-org/noema/services/core/trust/modes/modestore"
	"github.com/Noemai-org/noema/services/core/trust/operator"
)

const permissionMap = `{"groups":{"synthetic-ops":"ops","synthetic-stop":"ops","synthetic-audit":"audit"},"permissions":{"synthetic-ops":["mode.change","brake.engage","brake.clear"],"synthetic-stop":["brake.engage"]}}`

func actionEnv(t *testing.T, p *idptest.Provider, alg string) envMap {
	t.Helper()
	dir := t.TempDir()
	keys, pm := filepath.Join(dir, "keys.json"), filepath.Join(dir, "permissions.json")
	if err := os.WriteFile(keys, p.KeysJSON(), 0o444); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(pm, []byte(permissionMap), 0o444); err != nil {
		t.Fatal(err)
	}
	return envMap{
		EnvOIDCIssuer: p.Issuer(), EnvOIDCClientID: p.ClientID, EnvOIDCAlg: alg, EnvOIDCKeysFile: keys, EnvOIDCGroupsClaim: "groups", EnvOIDCPermissionMapFile: pm,
		EnvOIDCMaxLifetimeSeconds: "600", EnvOIDCSkewSeconds: "30", EnvOIDCFreshMaxAgeSeconds: "300",
	}
}

var actNow = time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC)

func provider(t *testing.T, alg string) *idptest.Provider {
	t.Helper()
	p := idptest.New(idptest.Options{Alg: alg, Tenant: "ten_aa", Now: func() time.Time { return actNow }})
	t.Cleanup(p.Close)
	return p
}

func TestWithNoPersonTokenSettingsThereIsNoPersonPath(t *testing.T) { // AGENT-16, A2023
	got, err := loadActionSettings(Env{Getenv: full().get})
	if err != nil || got != nil {
		t.Fatalf("%+v %v", got, err)
	}
}

func TestThePersonTokenSettingsAreAllGivenOrNoneAndEachMissingOneIsNamed(t *testing.T) { // AGENT-16
	p := provider(t, "ES256")
	good := actionEnv(t, p, "ES256")
	if s, err := loadActionSettings(Env{Getenv: good.get, ReadFile: os.ReadFile}); err != nil || s == nil || s.freshMaxAge != 5*time.Minute {
		t.Fatalf("%+v %v", s, err)
	}
	for name := range good {
		partial := envMap{}
		for k, v := range good {
			if k != name {
				partial[k] = v
			}
		}
		_, err := loadActionSettings(Env{Getenv: partial.get, ReadFile: os.ReadFile})
		if err == nil || !strings.Contains(err.Error(), name) {
			t.Errorf("without %s: %v", name, err)
		}
	}
	for name, mut := range map[string]func(envMap){
		"an algorithm that is not one": func(e envMap) { e[EnvOIDCAlg] = "HS256" },
		"a lifetime over the ceiling":  func(e envMap) { e[EnvOIDCMaxLifetimeSeconds] = "901" },
		"a fresh age over the ceiling": func(e envMap) { e[EnvOIDCFreshMaxAgeSeconds] = "901" },
		"a skew not below the life":    func(e envMap) { e[EnvOIDCSkewSeconds] = "600" },
		"half of the factor rules":     func(e envMap) { e[EnvOIDCFreshAllowedAMR] = "pwd,hwk" },
		"a zero age":                   func(e envMap) { e[EnvOIDCFreshMaxAgeSeconds] = "0" },
	} {
		e := envMap{}
		for k, v := range good {
			e[k] = v
		}
		mut(e)
		if _, err := loadActionSettings(Env{Getenv: e.get, ReadFile: os.ReadFile}); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func buildStd(t *testing.T, p *idptest.Provider, alg string) *operator.Standard {
	t.Helper()
	env := Env{Getenv: actionEnv(t, p, alg).get, ReadFile: os.ReadFile}
	s, err := loadActionSettings(env)
	if err != nil {
		t.Fatal(err)
	}
	std, err := buildActions(env, clock.NewManual(actNow), s)
	if err != nil {
		t.Fatal(err)
	}
	return std
}

func act(t *testing.T, k operatoraction.Kind) operatoraction.Action {
	t.Helper()
	id, _ := operatoraction.NewOneTimeID(strings.NewReader(strings.Repeat("x", 16)))
	params := operatoraction.BrakeParams("tenant", "")
	if k == operatoraction.ModeChange {
		params = operatoraction.ModeChangeParams("tst.cap.example_write", "", 1, true, "SHADOW", "", "")
	}
	a, err := operatoraction.New(k, "ten_aa", id, params)
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func TestAPersonsTokenOfThisActionIsVerifiedWithTheEnterprisesGroupsAndTheSignedLoginTime(t *testing.T) { // A2021, A2022
	for _, alg := range []string{"ES256", "RS256"} {
		p := provider(t, alg)
		std := buildStd(t, p, alg)
		a := act(t, operatoraction.BrakeClear)
		person := idptest.Person{Subject: "synthetic.alice", Groups: []string{"synthetic-ops"}, Tenant: "ten_aa", AuthAgo: 20 * time.Second}
		v, err := std.VerifyAction(p.Sign(p.Claims(person, a.Hash())), "ten_aa", a)
		if err != nil || v.Operator.PrincipalID != "operator:synthetic.alice" || v.Operator.TokenID != a.OneTimeID || v.Operator.Assurance != modes.AssuranceStepUp {
			t.Fatalf("%s: %+v %v", alg, v, err)
		}
		person.AuthAgo = 6 * time.Minute // older than the fresh age: SESSION, and the same token is still a token of the action
		v, err = std.VerifyAction(p.Sign(p.Claims(person, a.Hash())), "ten_aa", a)
		if err != nil || v.Operator.Assurance != modes.AssuranceSession {
			t.Fatalf("%s: a login of six minutes: %v %v", alg, v.Operator.Assurance, err)
		}
		person.Groups = []string{"synthetic-stop"} // may stop, may not release
		if _, err := std.VerifyAction(p.Sign(p.Claims(person, a.Hash())), "ten_aa", a); !errors.Is(err, operator.ErrNotPermitted) {
			t.Fatalf("%s: a person who may only stop released: %v", alg, err)
		}
		person.Groups = []string{"someone-else"}
		if _, err := std.VerifyAction(p.Sign(p.Claims(person, a.Hash())), "ten_aa", a); !errors.Is(err, operator.ErrNotPermitted) {
			t.Fatalf("%s: an unmapped group: %v", alg, err)
		}
		person.Groups = []string{"synthetic-ops"}
		other := act(t, operatoraction.BrakeEngage)
		if _, err := std.VerifyAction(p.Sign(p.Claims(person, other.Hash())), "ten_aa", a); !errors.Is(err, operator.ErrNotForThisRequest) {
			t.Fatalf("%s: a token of another action: %v", alg, err)
		}
		person.Tenant = "ten_bb"
		if _, err := std.VerifyAction(p.Sign(p.Claims(person, a.Hash())), "ten_aa", a); !errors.Is(err, operator.ErrInvalid) {
			t.Fatalf("%s: a token of another tenant: %v", alg, err)
		}
	}
}

func TestAProviderOfTheOtherAlgorithmOrAForgedTokenIsInvalid(t *testing.T) { // A2022: one fixed algorithm per provider
	p := provider(t, "RS256")
	env := Env{Getenv: actionEnv(t, p, "ES256").get, ReadFile: os.ReadFile} // keys of one kind, configured as the other
	s, err := loadActionSettings(env)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := buildActions(env, clock.NewManual(actNow), s); err == nil {
		t.Fatal("RSA keys were accepted for an ES256 provider")
	}
	std := buildStd(t, p, "RS256")
	a := act(t, operatoraction.BrakeEngage)
	claims := p.Claims(idptest.Person{Subject: "synthetic.alice", Groups: []string{"synthetic-ops"}, Tenant: "ten_aa"}, a.Hash())
	for name, tok := range map[string]string{
		"alg none": p.SignRaw(map[string]any{"alg": "none", "kid": p.Kid}, claims),
		"HS256":    p.SignRaw(map[string]any{"alg": "HS256", "kid": p.Kid}, claims),
		"garbage":  "a.b.c",
		"empty":    "",
	} {
		if _, err := std.VerifyAction(tok, "ten_aa", a); !errors.Is(err, operator.ErrInvalid) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestThePreviewAndTheFactsAreWhatTheStoreSaidInTheWireWordsAndNoMore(t *testing.T) { // A2025
	got := previewOf(modestore.Preview{Seen: 3, Before: modes.Shadow, BeforeEffective: modes.Shadow, Change: modes.DirectionRaise, After: modes.Assisted, AfterEffective: modes.Shadow, CappedBy: []modes.Cap{modes.CapTier}, FreshLoginRequired: true})
	if got.Seen != 3 || got.Before != "SHADOW" || got.After != "ASSISTED" || got.AfterEffective != "SHADOW" || got.Change != "RAISE" || len(got.CappedBy) != 1 || got.CappedBy[0] != "TIER" || !got.FreshLoginRequired || got.Refusal != nil {
		t.Fatalf("%+v", got)
	}
	r := previewOf(modestore.Preview{Refusal: &modes.Refusal{Code: modes.CodeKillSwitchOn, Reason: "the tenant ten_aa is stopped by usr_x"}})
	if r.Refusal == nil || r.Refusal.Code != "KILL_SWITCH_ON" || strings.Contains(r.Refusal.Code, "ten_") {
		t.Fatalf("%+v", r)
	}
	f := factsOf("Example write", modestore.Facts{CapabilityID: "tst.cap.example_write", Synthetic: false, Caps: modes.Caps{Pack: modes.Governed, Tier: modes.Assisted, Policy: modes.Governed},
		GovernedRefusal: &modes.Refusal{Code: modes.CodeGovernedEvidence}, RealStanding: true, KillSwitchOn: true,
		Connector: &modestore.Qualification{ConnectorID: "synthetic-conn", Found: true, Tier: "B", ValidUntil: actNow.Add(-time.Hour)}}, actNow)
	if f.CapabilityID != "tst.cap.example_write" || f.Label != "Example write" || f.CapTier != "ASSISTED" || !f.EvidenceNeeded || f.EvidenceMet || !f.ConnectorKnown || !f.ConnectorFound || !f.ConnectorExpiry || f.ConnectorUntil != "2026-12-25T09:00:00Z" || !f.KillSwitchOn {
		t.Fatalf("%+v", f)
	}
	cur := modes.Config{TenantID: "ten_aa", CapabilityID: "tst.cap.example_write", Version: 5, ReadEnabled: true, WriteMode: modes.WriteAssisted, ChangedBy: "operator:synthetic.alice", ChangedAt: actNow.Add(-time.Hour),
		Window: modes.Window{NotAfter: actNow.Add(24 * time.Hour)}}
	h := factsOf("x", modestore.Facts{CapabilityID: "tst.cap.example_write", Current: &cur, Effective: modes.Shadow, CappedBy: []modes.Cap{modes.CapTier}}, actNow)
	if h.SettingVersion != 5 || h.SettingMode != "ASSISTED" || h.Effective != "SHADOW" || len(h.CappedBy) != 1 || h.CappedBy[0] != "TIER" || h.ChangedBy != "operator:synthetic.alice" || h.ChangedAt != "2026-12-25T09:00:00Z" ||
		h.NotBefore != "" || h.NotAfter != "2026-12-26T10:00:00Z" {
		t.Fatalf("the setting in force: %+v", h)
	}
	none := factsOf("x", modestore.Facts{CapabilityID: "tst.cap.x_y"}, actNow)
	if none.SettingVersion != 0 || none.SettingMode != "OFF" || none.Effective != "OFF" || none.ChangedBy != "" || none.CappedBy == nil {
		t.Fatalf("no setting: %+v", none)
	}
	g := factsOf("x", modestore.Facts{CapabilityID: "tst.cap.x_y", Synthetic: true}, actNow)
	if g.EvidenceNeeded || !g.EvidenceMet || g.ConnectorKnown {
		t.Fatalf("a synthetic tenant, no connector facts: %+v", g)
	}
}
