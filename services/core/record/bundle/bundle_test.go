package bundle_test

// REC-12 (N8, A830) / REQ-AUD-007, REQ-AUD-001, REQ-AUD-006; INV-11, INV-10. An auditor verifies an exported Record bundle offline, from the
// bundle and a separately published set of public keys alone, and a tampered bundle fails. Everything here is built in memory with SYNTHETIC
// keys and events (AGENT-25): no database, no network, no private key of ours.

import (
	"bytes"
	"crypto/ed25519"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/execution/signing"
	"github.com/Noemai-org/noema/services/core/platform/crypto"
	"github.com/Noemai-org/noema/services/core/record/bundle"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

const tenant = "ten_aa"

type fixture struct {
	b    bundle.Bundle
	ks   bundle.KeySet
	priv map[string]ed25519.PrivateKey // key id -> synthetic private key
	at   []time.Time
}

func keyFor(id string) (ed25519.PrivateKey, ed25519.PublicKey) {
	seed := make([]byte, ed25519.SeedSize)
	copy(seed, "rec12-synthetic-"+id)
	p := ed25519.NewKeyFromSeed(seed)
	return p, p.Public().(ed25519.PublicKey)
}

// build makes a valid chain of n events written by core-execution, each signed as the Record signs: the RFC 8785 bytes of the body under the
// record-event domain tag.
func build(t *testing.T, n int) *fixture {
	t.Helper()
	f := &fixture{priv: map[string]ed25519.PrivateKey{}}
	const kid = "core-execution.ed25519.1"
	priv, pub := keyFor(kid)
	f.priv[kid] = priv
	f.ks = bundle.KeySet{Format: bundle.KeysFormat, Keys: []bundle.Key{{KeyID: kid, Identity: "core-execution", PublicKey: hex.EncodeToString(pub), Status: "ACTIVE"}}}
	prev := chain.GenesisHash(tenant)
	f.b = bundle.Bundle{Format: bundle.Format, TenantID: tenant}
	start := time.Date(2026, 12, 5, 6, 0, 0, 0, time.UTC)
	for i := 1; i <= n; i++ {
		f.at = append(f.at, start.Add(time.Duration(i)*time.Minute))
		pl := map[string]any{"n": i}
		ph, _, err := chain.PayloadHash(pl)
		if err != nil {
			t.Fatal(err)
		}
		ev := chain.Event{TenantID: tenant, CorrelationID: "corr_abc123", WrittenBy: "core-execution", Actor: "core-execution", EventType: "GRANT_SPENT", ObjectRef: fmt.Sprintf("grt_%04d", i)}
		body := chain.Body(ev, fmt.Sprintf("recev_%026d", i), int64(i), prev, ph, f.at[i-1])
		h, err := chain.Hash(prev, body)
		if err != nil {
			t.Fatal(err)
		}
		bj, _ := json.Marshal(body)
		pj, _ := json.Marshal(pl)
		canon, err := crypto.CanonicalJSON(body)
		if err != nil {
			t.Fatal(err)
		}
		sig := ed25519.Sign(priv, append([]byte(signing.RecordEventTag), canon...))
		ps := string(pj)
		f.b.Events = append(f.b.Events, bundle.Event{Seq: int64(i), EventID: body["event_id"].(string), PrevHash: prev, Hash: h, WrittenBy: "core-execution", Actor: "core-execution",
			EventType: "GRANT_SPENT", ObjectRef: ev.ObjectRef, PayloadHash: ph, CorrelationID: "corr_abc123", SchemaVersion: chain.SchemaVersion, Body: string(bj), Payload: &ps,
			SigKeyID: kid, SigValue: hex.EncodeToString(sig)})
		prev = h
	}
	f.b.Head = bundle.Head{Seq: int64(n), Hash: prev}
	return f
}

func (f *fixture) verify(t *testing.T) (bundle.Result, error) {
	t.Helper()
	bj, err := json.Marshal(f.b)
	if err != nil {
		t.Fatal(err)
	}
	kj, err := json.Marshal(f.ks)
	if err != nil {
		t.Fatal(err)
	}
	return bundle.Verify(bj, kj)
}

func want(t *testing.T, err error, kind bundle.Kind, seq int64) {
	t.Helper()
	var e *bundle.Error
	if !errors.As(err, &e) {
		t.Fatalf("err = %v, want a *bundle.Error of kind %s at seq %d", err, kind, seq)
	}
	if e.Kind != kind || e.Seq != seq {
		t.Fatalf("finding = %s at seq %d (%s), want %s at seq %d", e.Kind, e.Seq, e.Detail, kind, seq)
	}
}

// REQ-AUD-007: an auditor verifies a bundle from the public keys alone.
func TestACleanBundleVerifiesFromPublicKeysAlone(t *testing.T) {
	f := build(t, 4)
	res, err := f.verify(t)
	if err != nil {
		t.Fatalf("Verify: %v", err)
	}
	if res.TenantID != tenant || res.Events != 4 || res.HeadHash != f.b.Head.Hash {
		t.Fatalf("result = %+v, want tenant %s, 4 events, head %s", res, tenant, f.b.Head.Hash)
	}
}

// The result says what was not checked: the anchor check lands with REC-07 (A830), and until then the verifier must not look as if it had made it.
func TestTheResultSaysTheAnchorsWereNotChecked(t *testing.T) {
	res, err := build(t, 2).verify(t)
	if err != nil {
		t.Fatal(err)
	}
	if res.Anchors != bundle.AnchorsNotChecked {
		t.Fatalf("Anchors = %q, want %q", res.Anchors, bundle.AnchorsNotChecked)
	}
}

func TestAnEmptyChainVerifiesAtItsGenesisHead(t *testing.T) {
	f := build(t, 0)
	f.b.Head = bundle.Head{Seq: 0, Hash: chain.GenesisHash(tenant)}
	if res, err := f.verify(t); err != nil || res.Events != 0 {
		t.Fatalf("Verify = %+v, %v; want OK over 0 events", res, err)
	}
	f.b.Head.Hash = "sha256:" + strings.Repeat("0", 64)
	_, err := f.verify(t)
	want(t, err, bundle.KindHead, 0)
}

// INV-11: every kind of tampering is found, at the event, before any later finding.
func TestEveryTamperingIsAFindingAtTheEvent(t *testing.T) {
	zero := "sha256:" + strings.Repeat("0", 64)
	cases := []struct {
		name string
		do   func(f *fixture)
		kind bundle.Kind
		seq  int64
	}{
		{"a stored hash changed", func(f *fixture) { f.b.Events[1].Hash = zero }, chain.BreakHash, 2},
		{"a prev_hash changed", func(f *fixture) { f.b.Events[1].PrevHash = zero }, chain.BreakPrevHash, 2},
		{"the body edited, the column kept", func(f *fixture) {
			f.b.Events[1].Body = strings.Replace(f.b.Events[1].Body, "grt_0002", "grt_9999", 1)
		}, chain.BreakColumns, 2},
		{"an event removed from the middle", func(f *fixture) { f.b.Events = append(f.b.Events[:1:1], f.b.Events[2:]...) }, chain.BreakSeqGap, 3},
		{"two events swapped", func(f *fixture) { f.b.Events[1], f.b.Events[2] = f.b.Events[2], f.b.Events[1] }, chain.BreakSeqGap, 3},
		{"the stored payload edited", func(f *fixture) { p := `{"n":99}`; f.b.Events[1].Payload = &p }, chain.BreakPayloadHash, 2},
		{"newest events dropped, the head kept", func(f *fixture) { f.b.Events = f.b.Events[:3] }, bundle.KindHead, 4},
		{"the head moved back", func(f *fixture) { f.b.Head = bundle.Head{Seq: 3, Hash: f.b.Events[2].Hash} }, bundle.KindHead, 3},
		{"a signature value changed", func(f *fixture) { f.b.Events[1].SigValue = strings.Repeat("0", 128) }, bundle.KindSignature, 2},
		{"a signature of another length", func(f *fixture) { f.b.Events[1].SigValue = strings.Repeat("a", 127) }, bundle.KindSignature, 2},
		{"the signature of another event", func(f *fixture) { f.b.Events[1].SigValue = f.b.Events[2].SigValue }, bundle.KindSignature, 2},
		{"a key that is not in the key set", func(f *fixture) { f.b.Events[1].SigKeyID = "core-execution.ed25519.9" }, bundle.KindSignature, 2},
		{"another identity's key named", func(f *fixture) {
			f.ks.Keys = append(f.ks.Keys, bundle.Key{KeyID: "core-outcome.ed25519.1", Identity: "core-outcome", PublicKey: f.ks.Keys[0].PublicKey, Status: "ACTIVE"})
			f.b.Events[1].SigKeyID = "core-outcome.ed25519.1"
		}, bundle.KindSignature, 2},
		{"the chain of another tenant", func(f *fixture) { f.b.TenantID = "ten_bb" }, chain.BreakPrevHash, 1},
		{"a hash break before a later signature break", func(f *fixture) {
			f.b.Events[3].SigValue = strings.Repeat("0", 128)
			f.b.Events[1].Hash = zero
		}, chain.BreakHash, 2},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := build(t, 4)
			c.do(f)
			_, err := f.verify(t)
			want(t, err, c.kind, c.seq)
		})
	}
}

// A key set that is not ours: an attacker who re-signs the chain with keys of its own must also replace the published key set, and the auditor
// holds the published one. Here the key set is the attacker's, so the original signatures fail.
func TestASubstitutedKeySetFailsTheSignatures(t *testing.T) {
	f := build(t, 3)
	_, otherPub := keyFor("an-attacker")
	f.ks.Keys[0].PublicKey = hex.EncodeToString(otherPub)
	_, err := f.verify(t)
	want(t, err, bundle.KindSignature, 1)
}

// The bundle cannot carry its own keys: a member the format does not define is refused, so a key cannot be smuggled in beside the events.
func TestABundleCannotCarryItsOwnKeys(t *testing.T) {
	f := build(t, 2)
	bj, _ := json.Marshal(f.b)
	bj = bytes.Replace(bj, []byte(`"events"`), []byte(`"keys":[{"key_id":"x"}],"events"`), 1)
	kj, _ := json.Marshal(f.ks)
	_, err := bundle.Verify(bj, kj)
	want(t, err, bundle.KindFormat, 0)
}

// D5: a retired key still verifies what it signed; a revoked key's events at or after compromised_since are reported, those before it are trusted.
func TestKeyStates(t *testing.T) {
	t.Run("a retired key still verifies what it signed", func(t *testing.T) {
		f := build(t, 3)
		f.ks.Keys[0].Status = "RETIRED"
		if _, err := f.verify(t); err != nil {
			t.Fatalf("Verify: %v", err)
		}
	})
	t.Run("a revoked key's later events are untrusted, the earlier ones trusted", func(t *testing.T) {
		f := build(t, 4)
		f.ks.Keys[0].Status = "REVOKED"
		since := f.at[2].Format(time.RFC3339Nano) // the third event's time
		f.ks.Keys[0].CompromisedSince = &since
		_, err := f.verify(t)
		want(t, err, bundle.KindUntrustedKey, 3)
	})
	t.Run("a revoked key with no later events leaves the bundle trusted", func(t *testing.T) {
		f := build(t, 3)
		f.ks.Keys[0].Status = "REVOKED"
		since := f.at[2].Add(time.Hour).Format(time.RFC3339Nano)
		f.ks.Keys[0].CompromisedSince = &since
		if _, err := f.verify(t); err != nil {
			t.Fatalf("Verify: %v", err)
		}
	})
}

// A bundle or a key set that does not match the format is a FORMAT or KEYS finding, never a panic and never a partial pass.
func TestMalformedInputsAreRefused(t *testing.T) {
	f := build(t, 2)
	goodB, _ := json.Marshal(f.b)
	goodK, _ := json.Marshal(f.ks)
	mut := func(src []byte, from, to string) []byte {
		if !bytes.Contains(src, []byte(from)) {
			t.Fatalf("fixture does not contain %q", from)
		}
		return bytes.Replace(src, []byte(from), []byte(to), 1)
	}
	cases := []struct {
		name string
		b, k []byte
		kind bundle.Kind
	}{
		{"a bundle that is not JSON", []byte("not json"), goodK, bundle.KindFormat},
		{"a bundle with data after the document", append(append([]byte{}, goodB...), []byte(`{}`)...), goodK, bundle.KindFormat},
		{"another bundle format", mut(goodB, bundle.Format, "noema/record-bundle/v0"), goodK, bundle.KindFormat},
		{"an unknown member", mut(goodB, `"events"`, `"extra":1,"events"`), goodK, bundle.KindFormat},
		{"a tenant id of the wrong shape", mut(goodB, `"tenant_id":"ten_aa"`, `"tenant_id":"TEN"`), goodK, bundle.KindFormat},
		{"a key set that is not JSON", goodB, []byte("{"), bundle.KindKeys},
		{"another key set format", goodB, mut(goodK, bundle.KeysFormat, "noema/record-keys/v0"), bundle.KindKeys},
		{"an unknown key member", goodB, mut(goodK, `"status"`, `"extra":1,"status"`), bundle.KindKeys},
		{"a public key of the wrong length", goodB, mut(goodK, f.ks.Keys[0].PublicKey, "abcd"), bundle.KindKeys},
		{"a status that is not a status", goodB, mut(goodK, `"ACTIVE"`, `"SOMETIMES"`), bundle.KindKeys},
		{"a revoked key with no compromised_since", goodB, mut(goodK, `"ACTIVE"`, `"REVOKED"`), bundle.KindKeys},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := bundle.Verify(c.b, c.k)
			want(t, err, c.kind, 0)
		})
	}
	t.Run("a key id listed twice", func(t *testing.T) {
		g := build(t, 2)
		g.ks.Keys = append(g.ks.Keys, g.ks.Keys[0])
		_, err := g.verify(t)
		want(t, err, bundle.KindKeys, 0)
	})
}

// AGENT-13: a finding names identifiers and a fixed description; it never carries a signature, a payload or a key.
func TestAFindingCarriesNoSignatureOrPayload(t *testing.T) {
	f := build(t, 3)
	sig := f.b.Events[1].SigValue
	f.b.Events[1].SigValue = strings.Repeat("0", 128)
	_, err := f.verify(t)
	if err == nil {
		t.Fatal("want a finding")
	}
	for _, s := range []string{sig, strings.Repeat("0", 64), f.ks.Keys[0].PublicKey, *f.b.Events[1].Payload} {
		if strings.Contains(err.Error(), s) {
			t.Fatalf("the finding %q carries %q", err.Error(), s)
		}
	}
}

// INV-21: the same two inputs give the same result.
func TestVerifyIsDeterministic(t *testing.T) {
	f := build(t, 3)
	a, errA := f.verify(t)
	b, errB := f.verify(t)
	if errA != nil || errB != nil || a != b {
		t.Fatalf("results differ: %+v %v / %+v %v", a, errA, b, errB)
	}
}

// What the bundle does not prove, said as a test: a chain cut at the tail, with the head rewritten to match, is a shorter chain that verifies. Only an
// anchor outside Postgres closes it (REC-07; REQ-AUD-007), so the result must say the anchors were not checked, and the wording stays "tamper-evident".
func TestACutChainWithItsHeadRewrittenVerifiesUntilTheAnchorCheck(t *testing.T) {
	f := build(t, 4)
	f.b.Events = f.b.Events[:2]
	f.b.Head = bundle.Head{Seq: 2, Hash: f.b.Events[1].Hash}
	res, err := f.verify(t)
	if err != nil {
		t.Fatalf("Verify: %v", err)
	}
	if res.Events != 2 || res.Anchors != bundle.AnchorsNotChecked {
		t.Fatalf("result = %+v; want 2 events and anchors not checked", res)
	}
}

// The offline verifier needs no database, no network and no private key: its files import none of them (REQ-AUD-007, A830, OD-P-155).
func TestTheOfflineVerifierImportsNoDatabaseNetworkOrFileAccess(t *testing.T) {
	banned := map[string]bool{"github.com/jackc/pgx/v5": true, "github.com/jackc/pgx/v5/pgxpool": true, "database/sql": true, "net": true, "net/http": true,
		"os": true, "os/exec": true, "crypto/rand": true}
	for _, name := range []string{"format.go", "verify.go", "anchors.go"} {
		path := filepath.Join(".", name)
		if _, err := os.Stat(path); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
		if err != nil {
			t.Fatal(err)
		}
		for _, im := range file.Imports {
			p := strings.Trim(im.Path.Value, `"`)
			if banned[p] || strings.HasPrefix(p, "github.com/jackc/") {
				t.Errorf("%s imports %s", name, p)
			}
		}
	}
}
