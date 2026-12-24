package auth

// CON-14 (AGENTS section 10): an empty credential never matches, and a signature is bound to its time and its body. SYNTHETIC.

import (
	"net/http"
	"testing"
	"time"
)

func TestAnEmptyCredentialNeverMatches(t *testing.T) {
	if Same("", "") || Same("x", "") || Same("", "x") || !Same("x", "x") {
		t.Error("the comparison admits an empty or another credential")
	}
	for header, want := range map[string]string{"": "", "Bearer ": "", "Basic x": "", "Bearer x": "x"} {
		r := &http.Request{Header: http.Header{"Authorization": {header}}}
		if got := Bearer(r); got != want {
			t.Errorf("%q gives %q", header, got)
		}
	}
}

func TestASignatureVerifiesOnlyForItsOwnBodyAndSecret(t *testing.T) {
	at := time.Unix(1800000000, 0)
	h := Sign("SYNTHETIC-a", at, []byte("body"))
	if _, ok := Verify("SYNTHETIC-a", h, []byte("body"), at, 0); !ok {
		t.Error("a good signature does not verify")
	}
	for name, ok := range map[string]bool{"another body": second(Verify("SYNTHETIC-a", h, []byte("bodY"), at, 0)), "another secret": second(Verify("SYNTHETIC-b", h, []byte("body"), at, 0)),
		"cut short": second(Verify("SYNTHETIC-a", h[:len(h)-1], []byte("body"), at, 0)), "a second late": second(Verify("SYNTHETIC-a", h, []byte("body"), at.Add(time.Second), 0))} {
		if ok {
			t.Errorf("%s verifies", name)
		}
	}
}

func second(_ string, ok bool) bool { return ok }
