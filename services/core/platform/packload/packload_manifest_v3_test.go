package packload_test

import (
	"errors"
	"testing"

	"github.com/Noemai-org/noema/services/core/platform/packload"
)

// PCK-07 (A1051, A1210): manifest.v3 spells the matcher's kind `party_matcher`; manifest.v1 and manifest.v2 spell it `recipient_matcher`. The loader reads both as the one matcher,
// and refuses a kind that no manifest version declares. SYNTHETIC fixtures (AGENT-25).
const (
	kindMatcherV3 = "party_matcher"
	kindMatcherV2 = "recipient_matcher"
)

func withMatcherKind(t *testing.T, kind string) *world {
	t.Helper()
	w := versioned(t, matcherFromVersion)
	for i := range w.list {
		if w.list[i].Kind == kindMatcherV2 || w.list[i].Kind == kindMatcherV3 {
			w.list[i].Kind = kind
		}
	}
	w.seal()
	return w
}

func TestAManifestV3ListingPartyMatcherLoadsItsVerifiedBytes(t *testing.T) {
	p, err := withMatcherKind(t, kindMatcherV3).load()
	if err != nil || string(p.RecipientMatcher) != matcherBody {
		t.Fatalf("party_matcher: %v, matcher %q; want the pinned bytes", err, p.RecipientMatcher)
	}
}

func TestAManifestV2ListingRecipientMatcherStillLoads(t *testing.T) {
	p, err := withMatcherKind(t, kindMatcherV2).load()
	if err != nil || string(p.RecipientMatcher) != matcherBody {
		t.Fatalf("recipient_matcher: %v, matcher %q; want the pinned bytes", err, p.RecipientMatcher)
	}
}

func TestAKindNoManifestVersionDeclaresIsRefused(t *testing.T) {
	p, err := withMatcherKind(t, "matcher_v9").load()
	if !errors.Is(err, packload.ErrManifest) || len(p.Pack) != 0 {
		t.Fatalf("an undeclared kind: %v; want ErrManifest and an empty pack", err)
	}
}

func TestTheTwoNamesOfTheMatcherAreOneKindSoBothTogetherAreRefused(t *testing.T) {
	w := versioned(t, matcherFromVersion)
	w.write("demo/lexicons/recipient_matcher.other.json", matcherBody)
	w.list = append(w.list, entry{kindMatcherV2, "demo/lexicons/recipient_matcher.other.json", sum(matcherBody)})
	w.seal()
	if p, err := w.load(); !errors.Is(err, packload.ErrManifest) || len(p.Pack) != 0 {
		t.Fatalf("both names listed: %v; want ErrManifest", err)
	}
}
