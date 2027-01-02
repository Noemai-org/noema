package principalid_test

// TRU-RELEASE-2c, A2135 (REQ-TRU-017, REQ-SEC-004; INV-12; A761): the principal id check tells a colon from any other form, and the digest that stands for a refused id in the Record is the id's
// SHA-256 as `sha256:` and lower-case hex and holds nothing of the id. SYNTHETIC.

import (
	"errors"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/platform/principalid"
)

func TestCheckTellsAColonFromOtherForms(t *testing.T) {
	for id, want := range map[string]error{
		"usr_1": nil, "a.b-c_9": nil, "A": nil, strings.Repeat("a", 64): nil,
		"a:b": principalid.ErrColon, ":": principalid.ErrColon, "operator:op_1": principalid.ErrColon, "a:": principalid.ErrColon, ":a": principalid.ErrColon,
		"": principalid.ErrForm, "a b": principalid.ErrForm, "a@b": principalid.ErrForm, "_a": principalid.ErrForm, "a\n": principalid.ErrForm, strings.Repeat("a", 65): principalid.ErrForm,
		"a:b c": principalid.ErrColon, // a colon is named first: it is the form A2135 is about
	} {
		if err := principalid.Check(id); !errors.Is(err, want) || (want == nil) != (err == nil) {
			t.Errorf("Check(%q) = %v, want %v", id, err, want)
		}
	}
	if !errors.Is(principalid.ErrColon, principalid.ErrForm) {
		t.Error("a colon is a form error too")
	}
}

func TestDigestIsTheSHA256OfTheIDAndNothingOfIt(t *testing.T) {
	// SHA-256("a:b") worked out apart from the code under test (printf a:b | sha256sum).
	if got, want := principalid.Digest("a:b"), "sha256:6783a31eabf68ccc0660f935c0826282bdd2241f3a80a9f2d10d59aea9ebb5d8"; got != want {
		t.Errorf("Digest = %q, want %s", got, want)
	}
	if principalid.Digest("a:b") == principalid.Digest("a:c") || principalid.Digest("a:b") != principalid.Digest("a:b") {
		t.Error("the digest is not a function of the id")
	}
	if strings.Contains(principalid.Digest("usr:abc"), "usr") {
		t.Error("the digest holds the id")
	}
}
