package packset_test

// REQ-TRU-016 (TRU-19, N16): a tenant is bound to a set of verified packs, each keyed by its pack_ref; two packs run in one tenant and share risk signals; an unverified pack in the set
// fails the load. INV-14 (no industry term in core: the test packs are SYNTHETIC verticals `va` and `vb`), INV-16 (the pack is verified), AGENT-25 (synthetic).

import (
	"errors"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/trust/packset"
)

const (
	hashA = "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	hashB = "sha256:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
)

func va() packset.Verified {
	return packset.Verified{Ref: "va@1", ManifestSHA256: hashA, Members: map[string][]byte{"rules": []byte("rules of va"), "mapping": []byte("mapping of va")}, RiskSignals: []string{"new_payee", "high_amount"}}
}

func vb() packset.Verified {
	return packset.Verified{Ref: "vb@2", ManifestSHA256: hashB, Members: map[string][]byte{"rules": []byte("rules of vb")}, RiskSignals: []string{"recent_contact_change", "new_payee"}}
}

func bind(v ...packset.Verified) []packset.Binding {
	out := make([]packset.Binding, 0, len(v))
	for _, p := range v {
		out = append(out, packset.Binding{Ref: p.Ref, ManifestSHA256: p.ManifestSHA256})
	}
	return out
}

// REQ-TRU-016: two verified packs resolve into one set, listed in a fixed order whatever the order they were given in.
func TestTwoVerifiedPacksResolveIntoOneSet(t *testing.T) {
	s, err := packset.Resolve(bind(vb(), va()), []packset.Verified{vb(), va()})
	if err != nil {
		t.Fatal(err)
	}
	if got := s.Refs(); !reflect.DeepEqual(got, []string{"va@1", "vb@2"}) {
		t.Fatalf("refs %v", got)
	}
	want := []packset.Loaded{{Ref: "va@1", ManifestSHA256: hashA}, {Ref: "vb@2", ManifestSHA256: hashB}}
	if got := s.Loaded(); !reflect.DeepEqual(got, want) {
		t.Fatalf("loaded %v, want %v", got, want)
	}
}

// REQ-TRU-016, INV-16: a binding with no verified pack, or one whose manifest hash differs from the verified one, fails the whole load. There is no partial set.
func TestAnUnverifiedPackInTheSetFailsTheLoad(t *testing.T) {
	other := vb()
	other.ManifestSHA256 = hashA
	cases := map[string]struct {
		b []packset.Binding
		v []packset.Verified
	}{
		"no verified pack":   {bind(va(), vb()), []packset.Verified{va()}},
		"different hash":     {bind(va(), vb()), []packset.Verified{va(), other}},
		"verified other ref": {bind(va(), packset.Verified{Ref: "vb@3", ManifestSHA256: hashB}), []packset.Verified{va(), vb()}},
		"nothing verified":   {bind(va()), nil},
		"duplicate verified": {bind(va()), []packset.Verified{va(), va()}},
	}
	for name, c := range cases {
		s, err := packset.Resolve(c.b, c.v)
		if !errors.Is(err, packset.ErrUnverified) {
			t.Errorf("%s: want ErrUnverified, got %v", name, err)
		}
		if len(s.Refs()) != 0 {
			t.Errorf("%s: a failed load returned a partial set %v", name, s.Refs())
		}
	}
}

// REQ-TRU-016: a tenant with no bound pack has no default; a verified pack that is not bound is not in the set.
func TestNoBindingMeansNoSetAndAnUnboundPackIsNotLoaded(t *testing.T) {
	if _, err := packset.Resolve(nil, []packset.Verified{va()}); !errors.Is(err, packset.ErrEmpty) {
		t.Fatalf("want ErrEmpty, got %v", err)
	}
	s, err := packset.Resolve(bind(va()), []packset.Verified{va(), vb()})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := s.Member("vb@2", "rules"); ok {
		t.Fatal("a pack that was not bound is readable")
	}
	if got := s.Refs(); !reflect.DeepEqual(got, []string{"va@1"}) {
		t.Fatalf("refs %v", got)
	}
}

// REQ-TRU-016: two versions of one vertical, or one binding twice, are ambiguous and refused; a malformed ref or hash is refused.
func TestAmbiguousAndMalformedBindingsAreRefused(t *testing.T) {
	va2 := va()
	va2.Ref = "va@2"
	dup := []packset.Binding{{Ref: "va@1", ManifestSHA256: hashA}, {Ref: "va@1", ManifestSHA256: hashA}}
	if _, err := packset.Resolve(dup, []packset.Verified{va()}); !errors.Is(err, packset.ErrAmbiguous) {
		t.Errorf("same binding twice: want ErrAmbiguous, got %v", err)
	}
	if _, err := packset.Resolve(bind(va(), va2), []packset.Verified{va(), va2}); !errors.Is(err, packset.ErrAmbiguous) {
		t.Errorf("two versions of one vertical: want ErrAmbiguous, got %v", err)
	}
	for _, ref := range []string{"", "va", "va@", "va@0", "VA@1", "va@1@2", "va@01", "1a@1", "va@1234567890", "va b@1"} {
		bad := va()
		bad.Ref = ref
		if _, err := packset.Resolve(bind(bad), []packset.Verified{bad}); !errors.Is(err, packset.ErrMalformed) {
			t.Errorf("ref %q: want ErrMalformed, got %v", ref, err)
		}
	}
	for _, h := range []string{"", "sha256:xyz", "SHA256:" + strings.Repeat("a", 64), strings.Repeat("a", 64), "sha256:" + strings.Repeat("A", 64)} {
		bad := va()
		bad.ManifestSHA256 = h
		if _, err := packset.Resolve(bind(bad), []packset.Verified{bad}); !errors.Is(err, packset.ErrMalformed) {
			t.Errorf("hash %q: want ErrMalformed, got %v", h, err)
		}
	}
}

// REQ-TRU-016 (cross-pack leakage): a member name is read only through its pack_ref. The same name in two packs gives each pack its own bytes, and no ref gives another's.
func TestAMemberIsReadOnlyThroughItsPackRef(t *testing.T) {
	s, err := packset.Resolve(bind(va(), vb()), []packset.Verified{va(), vb()})
	if err != nil {
		t.Fatal(err)
	}
	if b, ok := s.Member("va@1", "rules"); !ok || string(b) != "rules of va" {
		t.Fatalf("va rules: %q %v", b, ok)
	}
	if b, ok := s.Member("vb@2", "rules"); !ok || string(b) != "rules of vb" {
		t.Fatalf("vb rules: %q %v", b, ok)
	}
	if _, ok := s.Member("vb@2", "mapping"); ok {
		t.Fatal("vb reads va's mapping: a member leaked across packs")
	}
	for _, ref := range []string{"", "va", "va@2", "vc@1", "rules"} {
		if _, ok := s.Member(ref, "rules"); ok {
			t.Errorf("ref %q resolved a member", ref)
		}
	}
}

// REQ-TRU-016: the set holds copies. Changing the caller's bytes after Resolve, or the bytes Member returned, never changes the set.
func TestTheSetHoldsCopies(t *testing.T) {
	a := va()
	s, err := packset.Resolve(bind(a), []packset.Verified{a})
	if err != nil {
		t.Fatal(err)
	}
	a.Members["rules"][0] = 'X'
	a.RiskSignals[0] = "changed"
	got, _ := s.Member("va@1", "rules")
	if string(got) != "rules of va" {
		t.Fatalf("the input changed the set: %q", got)
	}
	got[0] = 'Y'
	again, _ := s.Member("va@1", "rules")
	if string(again) != "rules of va" {
		t.Fatalf("the returned bytes changed the set: %q", again)
	}
	sig := s.RiskSignals()
	if !reflect.DeepEqual(sig, []string{"high_amount", "new_payee"}) {
		t.Fatalf("signals %v", sig)
	}
	sig[0] = "changed"
	if again := s.RiskSignals(); again[0] != "high_amount" {
		t.Fatalf("the returned signals changed the set: %v", again)
	}
}

// REQ-TRU-016: the packs of one tenant share risk signals: the set's signals are the union of every pack's names, sorted, each once.
func TestPacksShareRiskSignals(t *testing.T) {
	s, err := packset.Resolve(bind(va(), vb()), []packset.Verified{va(), vb()})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"high_amount", "new_payee", "recent_contact_change"}
	if got := s.RiskSignals(); !reflect.DeepEqual(got, want) {
		t.Fatalf("signals %v, want %v", got, want)
	}
	bad := va()
	bad.RiskSignals = []string{"Not A Name"}
	if _, err := packset.Resolve(bind(bad), []packset.Verified{bad}); !errors.Is(err, packset.ErrMalformed) {
		t.Fatalf("a malformed signal: want ErrMalformed, got %v", err)
	}
}

// INV-14, INV-30: the package names no industry, reads no clock, file, environment or network, and holds no database or Temporal client.
func TestThePackageStaysNeutralAndPure(t *testing.T) {
	src, err := os.ReadFile("packset.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, banned := range []string{"pgx", "net/http", "\"os\"", "time.Now", "temporal", "fintech", "bank", "insurance", "telecom"} {
		if strings.Contains(strings.ToLower(string(src)), strings.ToLower(banned)) {
			t.Errorf("packset.go contains %q", banned)
		}
	}
}
