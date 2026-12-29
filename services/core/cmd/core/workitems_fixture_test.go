package main

// The frozen SYNTHETIC pack of an enterprise that has a case system (packs/fixtures/workitems). The shipped pack has none (A2309), and the rules that read a pack with work items (archetype bindings,
// lists, clocks, more than one binding source) still hold, so their tests read this one. It is pack data only: nothing here serves it.

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trustpack"
	"github.com/Noemai-org/noema/services/core/platform/packload"
)

func workItemsRoot() string { return filepath.Join(psrcPacks(), "fixtures", "workitems") }

func workItemsPackBytes(t *testing.T) []byte {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(workItemsRoot(), "fintech_v1.json"))
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

// workItemsVerified is the fixture pack loaded and checked through its own manifest, as a served pack is.
func workItemsVerified(t *testing.T) packload.Pack {
	t.Helper()
	p, err := packload.Load(workItemsRoot(), tiManifest, 1<<20)
	if err != nil {
		t.Fatalf("the fixture pack does not load through its manifest: %v", err)
	}
	return p
}

// workItemsSource is a pack source that gives the fixture pack.
func workItemsSource(t *testing.T) PackSource {
	t.Helper()
	v := workItemsVerified(t)
	p, err := trustpack.LoadVerified(v.Pack, v.ActionGraphs)
	if err != nil {
		t.Fatal(err)
	}
	return func(Env) (*trustpack.Pack, error) { return p, nil }
}

// workItemsIn is the input of the Trust builders over the fixture pack, with the convention of its lists.
func workItemsIn(t *testing.T) trustInputsIn {
	t.Helper()
	in := tiInWithLists(t)
	in.Verified = workItemsVerified(t)
	in.RuleSet, in.Mapping = tiParts(t, in.Verified)
	p, err := trustpack.LoadVerified(in.Verified.Pack, in.Verified.ActionGraphs)
	if err != nil {
		t.Fatal(err)
	}
	in.Pack = p
	return in
}

// workItemsWiring is the input of the Trust wiring over the fixture pack.
func workItemsWiring(t *testing.T) trustWiringIn {
	t.Helper()
	in, of := twIn(t), workItemsIn(t)
	in.Verified, in.Pack = of.Verified, of.Pack
	in.Understanding.RuleSet, in.Understanding.Mapping, in.Understanding.PackRef = of.RuleSet, of.Mapping, of.Pack.Ref()
	return in
}
