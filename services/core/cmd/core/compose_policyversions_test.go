package main

// TRU-08 (US-08; REQ-TRU-004, REQ-TRU-005; INV-16, INV-26, AGENT-16; D8, A297): a policy version that is published while the core runs is evaluated under its own document, when the core was given that
// document. With none it stays refused (ErrNoDocument), and a document whose hash is not the published one is refused too. Everything is SYNTHETIC.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/internal/predicate"
	"github.com/Noemai-org/noema/services/core/trust/intake"
	"github.com/Noemai-org/noema/services/core/trust/intakeadapters"
	"github.com/Noemai-org/noema/services/core/trust/policy"
	"github.com/Noemai-org/noema/services/core/trust/policystore"
)

// pvPack is a real pack of the repository with its policy's version (and, when given, its policy id) changed, as a later pack version carries it.
func pvPack(t *testing.T, raw []byte, version, policyID string) []byte {
	t.Helper()
	var m map[string]json.RawMessage
	var pol map[string]json.RawMessage
	if json.Unmarshal(raw, &m) != nil || json.Unmarshal(m["policy"], &pol) != nil {
		t.Fatal("the pack does not decode")
	}
	pol["version"], _ = json.Marshal(version)
	if policyID != "" {
		pol["policy_id"], _ = json.Marshal(policyID)
	}
	m["policy"], _ = json.Marshal(pol)
	out, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func pvFile(t *testing.T, raw []byte) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "pack.json")
	if err := os.WriteFile(p, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func pvEnv(files, bound string) Env {
	return Env{Getenv: envMap{EnvPolicyPackFiles: files, EnvPackMaxBytes: bound}.get, ReadFile: os.ReadFile}
}

// pvPublished is a tenant whose policy versions were published one after the other.
type pvPublished []policystore.Publication

func (p pvPublished) Published(context.Context, string, string) ([]policystore.Publication, error) {
	return p, nil
}

func pvHash(t *testing.T, raw []byte) string {
	t.Helper()
	var m map[string]json.RawMessage
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	h, err := policy.DocumentHash(m["policy"])
	if err != nil {
		t.Fatal(err)
	}
	return h
}

func TestAVersionPublishedWhileTheCoreRunsIsEvaluatedUnderTheDocumentItWasGiven(t *testing.T) {
	in := tiInWithLists(t)
	own := in.Verified.Pack
	next := pvPack(t, own, "99.2", "")
	given, err := policyVersions(pvEnv(pvFile(t, next), "4194304"))
	if err != nil || len(given) != 1 {
		t.Fatalf("documents %d, %v; want the one given", len(given), err)
	}
	var first struct {
		Policy struct {
			Version string `json:"version"`
			Rules   []struct {
				AppliesTo []string `json:"applies_to"`
			} `json:"rules"`
		} `json:"policy"`
	}
	if err := json.Unmarshal(own, &first); err != nil {
		t.Fatal(err)
	}
	node, _ := tiOwnedNode(t)
	evaluate := func(others [][]byte, hash string) error {
		book, err := policyBook(own, others)
		if err != nil {
			t.Fatal(err)
		}
		p, err := intakeadapters.NewPolicies(intakeadapters.PoliciesConfig{Book: book, Admissions: admFake{}, Facts: confirmFacts{values: map[string]predicate.Value{}, t: t},
			Publications: pvPublished{{Version: first.Policy.Version, PublishedAt: 1, DocumentHash: pvHash(t, own)}, {Version: "99.2", PublishedAt: 5, DocumentHash: hash}}})
		if err != nil {
			t.Fatal(err)
		}
		_, err = p.Evaluate(context.Background(), intake.PolicyQuery{TenantID: "ten_aa", IntentID: "int_1", IntentVersion: 1, Now: 10, CapabilityID: first.Policy.Rules[0].AppliesTo[0], IntentNode: node, SnapshotID: "evs_s1"})
		return err
	}
	if err := evaluate(nil, pvHash(t, next)); !errors.Is(err, intakeadapters.ErrNoDocument) {
		t.Errorf("with no document for the published version: %v; want ErrNoDocument", err)
	}
	if err := evaluate(given, pvHash(t, next)); errors.Is(err, intakeadapters.ErrNoDocument) || errors.Is(err, intakeadapters.ErrDrift) {
		t.Errorf("with the document of the published version: %v; want the version in force to be evaluated", err)
	}
	if err := evaluate(given, pvHash(t, own)); !errors.Is(err, intakeadapters.ErrDrift) {
		t.Errorf("with a document that is not the published one: %v; want ErrDrift", err)
	}
}

// A pack of a tenant's set takes the versions of its own policy and no other's; the same version as the pack's own, or one with another vocabulary, is no book at all.
func TestAPolicyVersionServesOnlyThePackWhosePolicyItIs(t *testing.T) {
	own := tiInWithLists(t).Verified.Pack
	other := pvPack(t, own, "99.2", "synth.other")
	if _, err := policyBook(own, [][]byte{other, pvPack(t, own, "99.2", "")}); err != nil {
		t.Errorf("another policy's version beside the pack's own: %v; want it left to its own pack", err)
	}
	var held struct {
		Policy struct {
			Version string `json:"version"`
		} `json:"policy"`
	}
	if err := json.Unmarshal(own, &held); err != nil {
		t.Fatal(err)
	}
	if b, err := policyBook(own, [][]byte{pvPack(t, own, held.Policy.Version, "")}); err == nil || b != nil {
		t.Errorf("the pack's own version given twice: a book %t, %v; want an error and none", b != nil, err)
	}
	if err := servesAPolicy([][]byte{other}, [][]byte{own}); err == nil {
		t.Error("a document no loaded pack can use was accepted")
	}
	if err := servesAPolicy([][]byte{pvPack(t, own, "99.2", "")}, [][]byte{own}); err != nil {
		t.Errorf("a document of a loaded pack's policy: %v", err)
	}
}

func TestThePolicyVersionFilesAreReadWholeOrNotAtAll(t *testing.T) {
	own := tiInWithLists(t).Verified.Pack
	good := pvFile(t, pvPack(t, own, "99.2", ""))
	if got, err := policyVersions(pvEnv("", "")); err != nil || got != nil {
		t.Errorf("no setting: %d documents, %v; want none", len(got), err)
	}
	for name, env := range map[string]Env{
		"a file that is not there":  pvEnv(good+" "+filepath.Join(t.TempDir(), "SYNTHETIC-LEAK"), "4194304"),
		"a relative path":           pvEnv("SYNTHETIC-LEAK/pack.json", "4194304"),
		"the same file twice":       pvEnv(good+" "+good, "4194304"),
		"a file over the bound":     pvEnv(good, "10"),
		"no bound":                  pvEnv(good, ""),
		"a file that is not a pack": pvEnv(pvFile(t, []byte(`{"SYNTHETIC-LEAK":1}`)), "4194304"),
		"a file that is not JSON":   pvEnv(pvFile(t, []byte(`SYNTHETIC-LEAK`)), "4194304"),
		"only spaces":               pvEnv("  ", "4194304"),
	} {
		got, err := policyVersions(env)
		if err == nil || got != nil {
			t.Errorf("%s: %d documents, %v; want an error and none", name, len(got), err)
		} else if strings.Contains(err.Error(), "SYNTHETIC-LEAK") {
			t.Errorf("%s: the error carries a path or content: %v", name, err)
		}
	}
	if got, err := policyVersions(pvEnv(good, "4194304")); err != nil || len(got) != 1 || !bytes.Contains(got[0], []byte("99.2")) {
		t.Errorf("one good file: %d documents, %v", len(got), err)
	}
}

// The setting reaches the composition: a document that no loaded pack can use stops the process, and one of the pack's own policy does not.
func TestTheTrustWiringTakesThePolicyVersionFiles(t *testing.T) {
	own := tiInWithLists(t).Verified.Pack
	for name, tc := range map[string]struct {
		pack  []byte
		stops bool
	}{
		"another version of the pack's own policy": {pvPack(t, own, "99.2", ""), false},
		"a policy no loaded pack has":              {pvPack(t, own, "99.2", "synth.other"), true},
		"the version the pack itself carries":      {own, true}, // it reaches the policy book, which refuses a version given twice
	} {
		in := twIn(t)
		twEnv(&in, map[string]string{EnvPolicyPackFiles: pvFile(t, tc.pack), EnvPackMaxBytes: "4194304"})
		w, err := wireTrustInputs(in)
		if (err != nil) != tc.stops {
			t.Errorf("%s: %v; want stopped %t", name, err, tc.stops)
		}
		if !tc.stops && err == nil && w.Inputs.Policies == nil {
			t.Errorf("%s: no Policies adapter was built", name)
		}
	}
}

// The document the bench overlay gives the core (deploy/compose/bench-policy-publisher.yml) loads beside the pack as it is now: a stale copy stops the process at its start.
func TestTheBenchDocumentOfAPublishedVersionLoadsWithThePack(t *testing.T) {
	files, err := filepath.Glob(filepath.Join("..", "..", "..", "..", "benchmark", "policies", "*.json"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no bench policy document: %v", err)
	}
	own := tiInWithLists(t).Verified.Pack
	for _, f := range files {
		raw, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		if policyOfPack(raw) != policyOfPack(own) {
			continue // another pack's policy
		}
		if _, err := policyBook(own, [][]byte{raw}); err != nil {
			t.Errorf("%s does not load with the pack: %v", filepath.Base(f), err)
		}
	}
}
