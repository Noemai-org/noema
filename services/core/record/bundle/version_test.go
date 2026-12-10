package bundle_test

// REC-17 (A1089, A1090; REQ-AUD-007, REQ-AUD-006; INV-10, INV-11). The offline verifier accepts record-event.v3 and v4, every minor, and takes the rules of an
// event from the schema_version inside the signed bytes. An event signed as v3 cannot verify as v4 or v5, and the reverse: the signature covers the version.
// Synthetic keys and events only (AGENT-25).

import (
	"crypto/ed25519"
	"encoding/hex"
	"encoding/json"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/execution/signing"
	"github.com/Noemai-org/noema/services/core/platform/crypto"
	"github.com/Noemai-org/noema/services/core/record/bundle"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

func decodeBody(t *testing.T, raw string) map[string]any {
	t.Helper()
	var body map[string]any
	dec := json.NewDecoder(strings.NewReader(raw))
	dec.UseNumber()
	if err := dec.Decode(&body); err != nil {
		t.Fatal(err)
	}
	return body
}

// relabel rewrites event i of the fixture to carry version v in its body and column, re-hashes the chain from there on (so the hash chain is consistent and
// only the signature can object), and leaves the signature as it was (signed over the old bytes) unless resign is true.
func relabel(t *testing.T, f *fixture, i int, v string, resign bool) {
	t.Helper()
	var prev string
	for j := i; j < len(f.b.Events); j++ {
		e := &f.b.Events[j]
		if j == 0 {
			prev = chain.GenesisHash(tenant)
		} else {
			prev = f.b.Events[j-1].Hash
		}
		body := decodeBody(t, e.Body)
		body["prev_hash"] = prev
		if j == i {
			body["schema_version"] = v
			e.SchemaVersion = v
		}
		h, err := chain.Hash(prev, body)
		if err != nil {
			t.Fatal(err)
		}
		bj, _ := json.Marshal(body)
		e.Body, e.PrevHash, e.Hash = string(bj), prev, h
		if resign {
			canon, err := crypto.CanonicalJSON(body)
			if err != nil {
				t.Fatal(err)
			}
			e.SigValue = hex.EncodeToString(ed25519.Sign(f.priv["core-execution.ed25519.1"], append([]byte(signing.RecordEventTag), canon...)))
		}
	}
	f.b.Head = bundle.Head{Seq: int64(len(f.b.Events)), Hash: f.b.Events[len(f.b.Events)-1].Hash}
}

// A v4 event signed as v4 verifies offline, for any minor, beside v3 events (A1090).
func TestAV4EventSignedAsV4VerifiesOffline(t *testing.T) {
	for _, v := range []string{"4.0", "4.2", "4.3"} {
		f := build(t, 3)
		relabel(t, f, 1, v, true)
		if res, err := f.verify(t); err != nil || res.Events != 3 {
			t.Fatalf("%s: Verify = %+v, %v; want OK over 3 events", v, res, err)
		}
	}
}

// A1089: an event signed as v3 cannot verify as v4, and an event signed as v4 cannot verify as v3. The hash chain is made consistent, so only the signature, which
// covers schema_version, objects.
func TestAnEventSignedAsOneVersionDoesNotVerifyAsAnother(t *testing.T) {
	cases := []struct{ name, signedAs, claimedAs string }{
		{"v3 claimed as v4", "3.0", "4.0"},
		{"v4 claimed as v3", "4.0", "3.0"},
		{"4.1 claimed as 4.2", "4.1", "4.2"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := build(t, 3)
			relabel(t, f, 1, c.signedAs, true)
			if _, err := f.verify(t); err != nil {
				t.Fatalf("control: the event signed as %s must verify: %v", c.signedAs, err)
			}
			relabel(t, f, 1, c.claimedAs, false)
			_, err := f.verify(t)
			want(t, err, bundle.KindSignature, 2)
		})
	}
}

// A1089: v5 is not a version this verifier accepts yet; an event relabelled v5 is a schema break, never a verified event, whichever way it was signed.
func TestAnEventClaimedAsV5IsRefused(t *testing.T) {
	for _, resign := range []bool{false, true} {
		f := build(t, 3)
		relabel(t, f, 1, "5.0", resign)
		_, err := f.verify(t)
		want(t, err, chain.BreakSchema, 2)
	}
}

// The signed bytes carry the version: the canonical bytes of a v3 body and of the same body as v5 differ, so one signature cannot cover both.
func TestTheSignedBytesCarryTheVersion(t *testing.T) {
	f := build(t, 1)
	body := decodeBody(t, f.b.Events[0].Body)
	canon3, err := crypto.CanonicalJSON(body)
	if err != nil {
		t.Fatal(err)
	}
	body["schema_version"] = "5.0"
	canon5, err := crypto.CanonicalJSON(body)
	if err != nil {
		t.Fatal(err)
	}
	pub := f.priv["core-execution.ed25519.1"].Public().(ed25519.PublicKey)
	sig3 := ed25519.Sign(f.priv["core-execution.ed25519.1"], append([]byte(signing.RecordEventTag), canon3...))
	if !signing.Verify(pub, signing.RecordEventTag, canon3, hex.EncodeToString(sig3)) {
		t.Fatal("control: the v3 signature must verify over the v3 bytes")
	}
	if signing.Verify(pub, signing.RecordEventTag, canon5, hex.EncodeToString(sig3)) {
		t.Fatal("a v3 signature verified over the same body labelled v5")
	}
	sig5 := ed25519.Sign(f.priv["core-execution.ed25519.1"], append([]byte(signing.RecordEventTag), canon5...))
	if signing.Verify(pub, signing.RecordEventTag, canon3, hex.EncodeToString(sig5)) {
		t.Fatal("a v5 signature verified over the same body labelled v3")
	}
}
