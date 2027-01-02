package keycustody_test

// SEC-24 step 6 (A1894, A1895, A2017; REQ-SEC-005; SoT §47.4; INV-03; design note §1.4, §1.5): the key-custody part of the GOVERNED check. On a real tenant GOVERNED needs the signing keys in a managed key
// service, a rotation in force and the Record chain heads anchored, with no waiver. This package decides those three facts from the composition and the live status, never from tenant data, and the one
// mode check (trust/modes.CheckGoverned, at the set-time and at issuance) calls it. SYNTHETIC identities and times, AGENT-25.

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/signer"
	"github.com/Noemai-org/noema/services/core/platform/signer/keyservicetest"
	"github.com/Noemai-org/noema/services/core/platform/signer/managed"
	"github.com/Noemai-org/noema/services/core/platform/sigverify/sigtest"
	"github.com/Noemai-org/noema/services/core/trust/keycustody"
)

var now = time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)

var identities = []string{"trust", "core-trust", "core-execution", "core-outcome", "core-workflows", "core-edge", "core-evidence", "core-explainer", "admin"}

type managedLike struct{ signer.Signer }

func (managedLike) Backend() string { return "managed" }

func goodInputs() keycustody.Inputs {
	in := keycustody.Inputs{Now: now, Identities: identities, RotationInterval: 90 * 24 * time.Hour, AnchorInterval: time.Hour, AnchorTolerance: 2 * time.Hour,
		Signers: map[string]signer.Signer{}, ActiveKeyCreated: map[string]time.Time{}, NewestAnchor: now.Add(-30 * time.Minute), AnchorFound: true}
	for _, id := range identities {
		in.Signers[id] = managedLike{}
		in.ActiveKeyCreated[id] = now.Add(-24 * time.Hour)
	}
	return in
}

func TestTheBackendIsTheTypeOfTheComposedSigner(t *testing.T) {
	if keycustody.BackendOf(managedLike{}) != keycustody.Managed {
		t.Fatal("a signer that declares managed is not managed")
	}
	if keycustody.BackendOf(sigtest.NewRing(t, "kc", "trust.ed25519.1")) != keycustody.File {
		t.Fatal("a key-file signer is not file")
	}
	if keycustody.BackendOf(nil) != keycustody.File {
		t.Fatal("no signer must read as file, the safe side")
	}
}

func TestARealTenantIsAllowedGOVERNEDOnlyWithAllThreeParts(t *testing.T) {
	if err := keycustody.Refusal(false, goodInputs()); err != nil {
		t.Fatalf("all three parts present: %v", err)
	}
	cases := map[string]struct {
		mutate func(*keycustody.Inputs)
		want   string
	}{
		"one identity on a key file": {func(in *keycustody.Inputs) {
			in.Signers["core-outcome"] = sigtest.NewRing(t, "kc", "core-outcome.ed25519.1")
		}, "managed key service"},
		"one identity missing":       {func(in *keycustody.Inputs) { delete(in.Signers, "admin") }, "managed key service"},
		"no identities":              {func(in *keycustody.Inputs) { in.Identities, in.Signers = nil, nil }, "managed key service"},
		"rotation lapsed":            {func(in *keycustody.Inputs) { in.ActiveKeyCreated["trust"] = now.Add(-91 * 24 * time.Hour) }, "rotation"},
		"rotation unknown":           {func(in *keycustody.Inputs) { delete(in.ActiveKeyCreated, "core-edge") }, "rotation"},
		"rotation interval not set":  {func(in *keycustody.Inputs) { in.RotationInterval = 0 }, "rotation"},
		"key created in the future":  {func(in *keycustody.Inputs) { in.ActiveKeyCreated["trust"] = now.Add(time.Second) }, "rotation"},
		"no anchor":                  {func(in *keycustody.Inputs) { in.AnchorFound = false }, "anchor"},
		"anchor stale":               {func(in *keycustody.Inputs) { in.NewestAnchor = now.Add(-3*time.Hour - time.Second) }, "anchor"},
		"anchor dated in the future": {func(in *keycustody.Inputs) { in.NewestAnchor = now.Add(time.Second) }, "anchor"},
		"anchor settings not set":    {func(in *keycustody.Inputs) { in.AnchorInterval, in.AnchorTolerance = 0, 0 }, "anchor"},
		"anchor status unreadable":   {func(in *keycustody.Inputs) { in.AnchorUnreadable = true }, "anchor"},
	}
	for name, c := range cases {
		in := goodInputs()
		c.mutate(&in)
		err := keycustody.Refusal(false, in)
		if err == nil {
			t.Errorf("%s: GOVERNED was allowed", name)
			continue
		}
		if !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: the reason %q does not name %q", name, err.Error(), c.want)
		}
		if strings.ContainsAny(err.Error(), "0123456789") {
			t.Errorf("%s: the reason carries a value: %q", name, err.Error())
		}
	}
}

// The boundary of each interval: exactly at the limit is current, one nanosecond over is not.
func TestTheBoundariesOfRotationAndAnchoringAreExact(t *testing.T) {
	in := goodInputs()
	in.ActiveKeyCreated["trust"] = now.Add(-in.RotationInterval)
	if err := keycustody.Refusal(false, in); err != nil {
		t.Fatalf("a key exactly one interval old: %v", err)
	}
	in.ActiveKeyCreated["trust"] = now.Add(-in.RotationInterval - time.Nanosecond)
	if keycustody.Refusal(false, in) == nil {
		t.Fatal("a key one nanosecond past the interval was accepted")
	}
	in = goodInputs()
	in.NewestAnchor = now.Add(-(in.AnchorInterval + in.AnchorTolerance))
	if err := keycustody.Refusal(false, in); err != nil {
		t.Fatalf("an anchor exactly at the limit: %v", err)
	}
	in.NewestAnchor = now.Add(-(in.AnchorInterval + in.AnchorTolerance) - time.Nanosecond)
	if keycustody.Refusal(false, in) == nil {
		t.Fatal("an anchor one nanosecond past the limit was accepted")
	}
}

// A1894: a synthetic tenant and ASSISTED are not touched. The caller passes synthetic=true for a synthetic tenant, and the check is then silent whatever the inputs.
func TestASyntheticTenantIsNotRefused(t *testing.T) {
	if err := keycustody.Refusal(true, keycustody.Inputs{}); err != nil {
		t.Fatalf("a synthetic tenant was refused: %v", err)
	}
}

// A1895: there is no waiver. The package has no exported way to skip a part: the inputs are the only knobs and each refuses when absent.
func TestThereIsNoWaiver(t *testing.T) {
	if err := keycustody.Refusal(false, keycustody.Inputs{Now: now}); err == nil {
		t.Fatal("empty inputs allowed GOVERNED on a real tenant")
	}
}

type credsStub struct{}

func (credsStub) Credentials(context.Context) (managed.Credentials, error) {
	return managed.Credentials{AccessKeyID: "x", SecretAccessKey: "y"}, nil
}

// The real managed signer, built the way the composition builds it, reads as managed: the fact is its type.
func TestTheRealManagedSignerReadsAsManaged(t *testing.T) {
	svc := keyservicetest.New(t, "kc", "<ref>")
	s, err := managed.NewForTest(managed.Config{KeyID: "trust.ed25519.1", ProviderKey: "<ref>", Public: svc.Public("<ref>"), Region: "eu-west-1",
		Settings: managed.Settings{Label: "SYNTHETIC", CallTimeout: time.Second, Attempts: 1, Backoff: time.Millisecond, MaxMessageBytes: 4096, CredentialMaxAge: time.Minute},
		Creds:    credsStub{}, Clock: clock.NewManual(now)}, svc.URL())
	if err != nil {
		t.Fatal(err)
	}
	if keycustody.BackendOf(s) != keycustody.Managed {
		t.Fatal("the managed signer does not read as managed")
	}
}
