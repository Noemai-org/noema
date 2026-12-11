package packset_test

// REQ-TRU-016, REQ-CTX (TRU-19, A1174): a tenant's binding carries the tenant's locale, and the locale is checked against the locales the bound pack declares (its understanding.locales) when the
// set is resolved. INV-14 (the test packs are SYNTHETIC verticals `va` and `vb`), INV-16 (a binding that does not fit its pack fails the whole load), AGENT-25 (synthetic).

import (
	"errors"
	"reflect"
	"testing"

	"github.com/Noemai-org/noema/services/core/trust/packset"
)

func withLocale(bs []packset.Binding, locale string) []packset.Binding {
	out := append([]packset.Binding(nil), bs...)
	for i := range out {
		out[i].Locale = locale
	}
	return out
}

func declaring(v packset.Verified, codes ...string) packset.Verified {
	v.Locales = codes
	return v
}

// REQ-TRU-016: a locale the pack declares resolves, and the set names the tenant's locale.
func TestABoundLocaleThatThePackDeclaresResolvesAndTheSetNamesIt(t *testing.T) {
	s, err := packset.Resolve(withLocale(bind(va()), "yo"), []packset.Verified{declaring(va(), "en-NG", "yo")})
	if err != nil {
		t.Fatal(err)
	}
	if got := s.Locale(); got != "yo" {
		t.Fatalf("locale %q", got)
	}
}

// INV-16: a bound locale the pack does not declare fails the whole load, and the other pack of the tenant does not rescue it.
func TestABoundLocaleThatThePackDoesNotDeclareFailsTheLoad(t *testing.T) {
	_, err := packset.Resolve(withLocale(bind(va(), vb()), "ig"), []packset.Verified{declaring(va(), "en-NG", "yo"), declaring(vb(), "ig")})
	if !errors.Is(err, packset.ErrLocale) {
		t.Fatalf("got %v, want ErrLocale", err)
	}
}

// A1174: a pack that declares no locales carries no constraint, so a tenant's locale binds beside it and beside a pack that declares it.
func TestAPackThatDeclaresNoLocalesCarriesNoConstraint(t *testing.T) {
	s, err := packset.Resolve(withLocale(bind(va(), vb()), "yo"), []packset.Verified{declaring(va(), "yo"), vb()})
	if err != nil {
		t.Fatal(err)
	}
	if got := s.Locale(); got != "yo" {
		t.Fatalf("locale %q", got)
	}
}

// REQ-TRU-016: one tenant has one locale; two bindings with two locales are ambiguous, and a locale on one binding and none on the other is too.
func TestOneTenantOneLocale(t *testing.T) {
	two := bind(va(), vb())
	two[0].Locale, two[1].Locale = "yo", "ha"
	if _, err := packset.Resolve(two, []packset.Verified{va(), vb()}); !errors.Is(err, packset.ErrAmbiguous) {
		t.Fatalf("two locales: got %v, want ErrAmbiguous", err)
	}
	mixed := bind(va(), vb())
	mixed[0].Locale = "yo"
	if _, err := packset.Resolve(mixed, []packset.Verified{va(), vb()}); !errors.Is(err, packset.ErrAmbiguous) {
		t.Fatalf("one locale of two: got %v, want ErrAmbiguous", err)
	}
}

// A binding made with no locale (the form before the locale) carries none: the set has no locale and nothing is checked.
func TestABindingWithNoLocaleGivesASetWithNoLocale(t *testing.T) {
	s, err := packset.Resolve(bind(va()), []packset.Verified{declaring(va(), "yo")})
	if err != nil {
		t.Fatal(err)
	}
	if got := s.Locale(); got != "" {
		t.Fatalf("locale %q", got)
	}
}

// ErrMalformed: a locale outside the form of a language code (two or three letters, an optional region) is refused.
func TestAMalformedLocaleIsRefused(t *testing.T) {
	for _, bad := range []string{"EN", "en_NG", "english", "en-ng", "yo ", "y"} {
		if _, err := packset.Resolve(withLocale(bind(va()), bad), []packset.Verified{va()}); !errors.Is(err, packset.ErrMalformed) {
			t.Errorf("%q: got %v, want ErrMalformed", bad, err)
		}
	}
	if !reflect.DeepEqual(packset.Binding{}.Locale, "") {
		t.Fatal("the zero binding has a locale")
	}
}
