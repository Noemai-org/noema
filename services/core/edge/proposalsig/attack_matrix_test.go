package proposalsig_test

// The parts of Codex's negative matrix on noema#1858 that the profile tests did not hold yet (26 Dec 2026): a component list reordered after signing,
// and a signature made by another agent's key. ING-01, A2068, A2213, design v4.3 §5.3. SYNTHETIC keys and requests only.

import (
	"context"
	"net/http"
	"strings"
	"testing"
)

// "Covered (a closed list, any order, each once)": the signer's own order is the base. A request signed in another order of the same list verifies, and the
// same signature under a reordered list is refused, because the base the verifier builds then is not the one that was signed (RFC 9421 §2.5).
func TestProfileTheSignersOrderIsTheBase(t *testing.T) {
	k := key(t)
	body := []byte(synthBody)
	own := baseComponents(true)
	swapped := append([]string{}, own...)
	swapped[0], swapped[1] = swapped[1], swapped[0]

	r := signAgentRequest(t, k, http.MethodPost, proposalTarget, body, sigOpts{components: swapped})
	if _, err := verifier(t, nil).Verify(context.Background(), r, body, registered(k)); err != nil {
		t.Fatalf("a request signed in another order of the profile's list: %v; the profile accepts any order", err)
	}

	r = signAgentRequest(t, k, http.MethodPost, proposalTarget, body, sigOpts{})
	in := r.Header.Get("Signature-Input")
	reordered := strings.Replace(in, `("@method" "@target-uri"`, `("@target-uri" "@method"`, 1)
	if reordered == in {
		t.Fatalf("the test did not reorder the list: %q", in)
	}
	r.Header.Set("Signature-Input", reordered)
	_, err := verifier(t, nil).Verify(context.Background(), r, body, registered(k))
	mustRefuse(t, "the component list reordered after signing", err)
}

// A request signed with one agent's key is refused when the key the edge looked up for its keyid is another's (another agent, or another tenant's agent with
// the same keyid): the verifier checks the signature against the registered key it is given, never one the request carries.
func TestProfileASignatureByAnotherKeyIsRefused(t *testing.T) {
	signer, registeredKey := key(t), key(t)
	body := []byte(synthBody)
	r := signAgentRequest(t, signer, http.MethodPost, proposalTarget, body, sigOpts{})
	_, err := verifier(t, nil).Verify(context.Background(), r, body, registered(registeredKey))
	mustRefuse(t, "a signature by a key other than the registered one", err)
}
