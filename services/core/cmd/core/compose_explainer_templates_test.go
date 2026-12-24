package main

// A1046, A1047 (REQ-EXP-001; INV-14, INV-16; AGENT-16): the explainer's templates come from the manifest-verified bytes of the pack: each locale's template file and forbidden-claim list, with the
// pack's masking limit. Nothing is read a second time, and a pack that pins none gives no templates. SYNTHETIC.

import (
	"errors"
	"testing"

	"github.com/Noemai-org/noema/services/core/platform/packload"
)

func tplVerified(t *testing.T) VerifiedSource {
	t.Helper()
	v := tiVerified(t)
	return func(Env) (packload.Pack, error) { return v, nil }
}

func TestTheTemplatesAreReadFromTheVerifiedPackWithTheForbiddenListsAndTheMaskingLimit(t *testing.T) {
	tpl, forbidden, err := templatesFromVerified(tplVerified(t))(Env{})
	if err != nil {
		t.Fatal(err)
	}
	if keys := tpl.Keys("en-NG"); len(keys) == 0 {
		t.Fatalf("no template of en-NG; keys %v", keys)
	}
	if len(forbidden["en-NG"]) == 0 {
		t.Fatalf("no forbidden-claim list of en-NG: %v", forbidden)
	}
}

func TestAPackThatPinsNoTemplatesAndAPackWithoutTheMaskingLimitGiveNoTemplates(t *testing.T) {
	v := tiVerified(t)
	none := v
	none.ExplanationTemplates = nil
	if _, _, err := templatesFromVerified(func(Env) (packload.Pack, error) { return none, nil })(Env{}); err == nil {
		t.Error("templates were given from a pack that pins none")
	}
	noLimit := v
	noLimit.Limits = map[string][]byte{}
	if _, _, err := templatesFromVerified(func(Env) (packload.Pack, error) { return noLimit, nil })(Env{}); err == nil {
		t.Error("templates were given with no masking limit")
	}
	if _, _, err := templatesFromVerified(func(Env) (packload.Pack, error) { return packload.Pack{}, errors.New("x") })(Env{}); err == nil {
		t.Error("a pack that did not load gave templates")
	}
	if _, _, err := templatesFromVerified(nil)(Env{}); err == nil {
		t.Error("no pack source gave templates")
	}
}

// With a verified pack source the production dependencies carry the Templates seam; the candidate reader and the locale source stay named gaps until they are built.
func TestTheProductionDependenciesCarryTheTemplatesSeam(t *testing.T) {
	if d := productionDeps(); d.Explainer.Templates == nil {
		t.Error("the production dependencies carry no Templates seam")
	}
}
