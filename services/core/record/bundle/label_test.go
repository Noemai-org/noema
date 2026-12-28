package bundle_test

// A1680 (BEN-39 P1d; REQ-AUD-007, REQ-AUD-006; INV-10, INV-11; DEC-2026-11-01 D6): the offline verifier checks a record-event.v6 event's signature under the v6
// label, "noema/record-event/v6\n", and every v3 and v4 event under the existing tag, unchanged. A v6 event signed under the existing tag, and a v3 or v4 event
// signed under the v6 label, do not verify. Synthetic keys and events only (AGENT-25).

import (
	"crypto/ed25519"
	"encoding/hex"
	"testing"

	"github.com/Noemai-org/noema/services/core/platform/crypto"
	"github.com/Noemai-org/noema/services/core/record/bundle"
)

const (
	existingLabel = "noema/record-event/v1\n"
	v6Label       = "noema/record-event/v6\n"
)

// resignUnder signs event i again, over its current body, under label.
func resignUnder(t *testing.T, f *fixture, i int, label string) {
	t.Helper()
	canon, err := crypto.CanonicalJSON(decodeBody(t, f.b.Events[i].Body))
	if err != nil {
		t.Fatal(err)
	}
	f.b.Events[i].SigValue = hex.EncodeToString(ed25519.Sign(f.priv["core-execution.ed25519.1"], append([]byte(label), canon...)))
}

func TestAV6EventVerifiesOfflineUnderTheV6LabelOnly(t *testing.T) {
	for _, v := range []string{"6.0", "6.1"} {
		f := build(t, 3)
		relabel(t, f, 1, v, true) // every later event is signed again over its re-hashed body
		resignUnder(t, f, 1, v6Label)
		if res, err := f.verify(t); err != nil || res.Events != 3 {
			t.Fatalf("%s signed under the v6 label: Verify = %+v, %v; want OK over 3 events", v, res, err)
		}
		resignUnder(t, f, 1, existingLabel)
		_, err := f.verify(t)
		want(t, err, bundle.KindSignature, 2)
	}
}

func TestAV3OrV4EventSignedUnderTheV6LabelDoesNotVerify(t *testing.T) {
	for _, v := range []string{"3.0", "4.0", "4.6"} {
		f := build(t, 3)
		relabel(t, f, 1, v, true) // every later event is signed again over its re-hashed body
		resignUnder(t, f, 1, existingLabel)
		if _, err := f.verify(t); err != nil {
			t.Fatalf("control: %s under the existing tag must verify unchanged: %v", v, err)
		}
		resignUnder(t, f, 1, v6Label)
		_, err := f.verify(t)
		want(t, err, bundle.KindSignature, 2)
	}
}
