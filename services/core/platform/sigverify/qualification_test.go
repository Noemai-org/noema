// SEC-21 (qualsig; A2010; REQ-SEC-005, REQ-OPS-006, REQ-AUD-006; INV-03, INV-34; SoT §47.4; SYNTHETIC keys, AGENT-25). Written before the connector qualification record has its Ed25519 kind. The record
// is signed under its OWN label (noema/connector-qualification/v2, the Ed25519 form) by the one identity `qualification`; the old HMAC form (label noema/connector-qualification/v1) is verified read-only,
// for replay and audit, and never to authorise. A qualification signature never verifies as another kind and no other kind's signature verifies as a qualification.
package sigverify_test

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"regexp"
	"testing"

	"github.com/Noemai-org/noema/services/core/platform/crypto"
	"github.com/Noemai-org/noema/services/core/platform/sigverify"
)

const qualCanon = `{"command":"x.cmd","connector_id":"conn-a","tenant_id":"ten_demo","tier":"A"}`

func allKinds(t *testing.T) []sigverify.Kind {
	t.Helper()
	re := regexp.MustCompile(`Kind\s*=\s*"(noema/[^"]+)"`)
	seen := map[sigverify.Kind]bool{}
	var out []sigverify.Kind
	for _, f := range []string{"sigverify.go", "authorise.go"} {
		src, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range re.FindAllStringSubmatch(string(src), -1) {
			k := sigverify.Kind(m[1])
			if !seen[k] {
				seen[k] = true
				out = append(out, k)
			}
		}
	}
	if len(out) < 15 {
		t.Fatalf("found %d kinds in the source: the test is not reading the table", len(out))
	}
	return out
}

func TestTheQualificationKindsHaveTheirOwnLabels(t *testing.T) { // A2010
	canon := []byte(qualCanon)
	v2, err := sigverify.SigningMessage(sigverify.ConnectorQualificationV2, canon)
	if err != nil || string(v2) != "noema/connector-qualification/v2\n"+qualCanon {
		t.Fatalf("v2 message %q (%v)", v2, err)
	}
	v1, err := sigverify.SigningMessage(sigverify.ConnectorQualificationV1, canon)
	if err != nil || string(v1) != string(crypto.SigningMessage("noema/connector-qualification/v1", canon)) {
		t.Fatalf("v1 message %q (%v)", v1, err)
	}
	if sigverify.IdentityQualification != "qualification" {
		t.Fatalf("identity %q", sigverify.IdentityQualification)
	}
}

func qualKey(t *testing.T, id string, st sigverify.Status) (sigverify.Key, ed25519.PrivateKey) {
	return edKey(t, id, st)
}

// An Ed25519 key of the qualification identity authorises a qualification record, and only that identity may sign the kind.
func TestOnlyTheQualificationIdentitySignsAQualification(t *testing.T) { // A2010, A2012-style ownership
	kq, pq := qualKey(t, "qualification.ed25519.1", sigverify.StatusActive)
	kt, pt := qualKey(t, "trust.ed25519.1", sigverify.StatusActive)
	ke, pe := qualKey(t, "core-execution.ed25519.1", sigverify.StatusActive)
	kc, pc := qualKey(t, "core-trust.ed25519.1", sigverify.StatusActive)
	reg, err := sigverify.NewRegistry([]sigverify.Key{kq, kt, ke, kc})
	if err != nil {
		t.Fatal(err)
	}
	canon := []byte(qualCanon)
	if err := reg.Authorise(edSigned(t, sigverify.ConnectorQualificationV2, "qualification.ed25519.1", pq, canon)); err != nil {
		t.Fatalf("the qualification identity did not authorise its own kind: %v", err)
	}
	for id, p := range map[string]ed25519.PrivateKey{"trust.ed25519.1": pt, "core-execution.ed25519.1": pe, "core-trust.ed25519.1": pc} {
		if err := reg.Authorise(edSigned(t, sigverify.ConnectorQualificationV2, id, p, canon)); !errors.Is(err, sigverify.ErrIdentity) {
			t.Errorf("%s signed a qualification record: %v", id, err)
		}
	}
	// the reverse: the qualification identity signs no grant, receipt, verdict or Decision Record
	for _, k := range []sigverify.Kind{sigverify.GrantV2, sigverify.ConfirmationRequestV1, sigverify.DecisionRecordV3, sigverify.ReceiptV1, sigverify.OutcomeVerdictV1} {
		if err := reg.Authorise(edSigned(t, k, "qualification.ed25519.1", pq, canon)); !errors.Is(err, sigverify.ErrIdentity) {
			t.Errorf("the qualification identity signed %s: %v", k, err)
		}
	}
}

// Every pair of kinds: a signature made for one never verifies as another (the labels differ), in both directions, under the key of the identity that owns the signing kind.
func TestAQualificationSignatureNeverVerifiesAsAnotherKindAndTheReverse(t *testing.T) { // A2010: every cross-kind pair
	kq, pq := qualKey(t, "qualification.ed25519.1", sigverify.StatusActive)
	kt, pt := qualKey(t, "trust.ed25519.1", sigverify.StatusActive)
	ke, pe := qualKey(t, "core-execution.ed25519.1", sigverify.StatusActive)
	ko, po := qualKey(t, "core-outcome.ed25519.1", sigverify.StatusActive)
	kr, pr := qualKey(t, "core-trust.ed25519.1", sigverify.StatusActive)
	reg, err := sigverify.NewRegistry([]sigverify.Key{kq, kt, ke, ko, kr})
	if err != nil {
		t.Fatal(err)
	}
	keys := map[string]ed25519.PrivateKey{"qualification.ed25519.1": pq, "trust.ed25519.1": pt, "core-execution.ed25519.1": pe, "core-outcome.ed25519.1": po, "core-trust.ed25519.1": pr}
	canon := []byte(qualCanon)
	qual := edSigned(t, sigverify.ConnectorQualificationV2, "qualification.ed25519.1", pq, canon)
	pairs := 0
	for _, k := range allKinds(t) {
		if k == sigverify.ConnectorQualificationV2 {
			continue
		}
		// qualification signature presented as kind k
		as := qual
		as.Kind = k
		if err := reg.Verify(sigverify.PurposeReplay, as); err == nil {
			t.Errorf("a qualification signature verified as %s", k)
		}
		pairs++
		// kind k's signature (by every key, so the identity rule is not what refuses it) presented as a qualification
		for id, p := range keys {
			msg, err := sigverify.SigningMessage(k, canon)
			if err != nil {
				t.Fatal(err)
			}
			s := sigverify.Signed{Kind: sigverify.ConnectorQualificationV2, Tenant: "ten_demo", KeyID: id, Value: hex.EncodeToString(ed25519.Sign(p, msg)), Canon: canon}
			if err := reg.Verify(sigverify.PurposeReplay, s); err == nil {
				t.Errorf("a %s signature by %s verified as a qualification", k, id)
			}
			pairs++
		}
	}
	if pairs < 40 {
		t.Fatalf("only %d cross-kind pairs were tried", pairs)
	}
}

// The old form: HMAC, replay only, never to authorise. It needs no tenant in the signed bytes (the old record had none).
func TestTheOldHMACQualificationReplaysAndNeverAuthorises(t *testing.T) { // A2010, SoT §47.4
	secret := sha256.Sum256([]byte("SYNTHETIC qualification hmac (AGENT-25)"))
	reg, err := sigverify.NewRegistry([]sigverify.Key{{ID: "qualification.hmac.1", Algorithm: sigverify.HMACSHA256, Secret: secret[:], Status: sigverify.StatusRetired}})
	if err != nil {
		t.Fatal(err)
	}
	canon := []byte(`{"command":"x.cmd","connector_id":"conn-a","tier":"A"}`)
	sig := crypto.Sign(secret[:], crypto.SigningMessage("noema/connector-qualification/v1", canon))
	s := sigverify.Signed{Kind: sigverify.ConnectorQualificationV1, Tenant: "ten_demo", KeyID: "qualification.hmac.1", Value: sig, Canon: canon}
	if err := reg.Verify(sigverify.PurposeReplay, s); err != nil {
		t.Fatalf("an old HMAC qualification did not replay: %v", err)
	}
	if err := reg.Authorise(s); !errors.Is(err, sigverify.ErrPurpose) {
		t.Fatalf("an HMAC qualification authorised: %v", err)
	}
	// the HMAC form is not a v2 record and the Ed25519 form is not a v1 record
	s2 := s
	s2.Kind = sigverify.ConnectorQualificationV2
	if err := reg.Verify(sigverify.PurposeReplay, s2); !errors.Is(err, sigverify.ErrAlgorithm) {
		t.Fatalf("an HMAC key under the Ed25519 kind: %v", err)
	}
	kq, pq := qualKey(t, "qualification.ed25519.1", sigverify.StatusActive)
	reg2, err := sigverify.NewRegistry([]sigverify.Key{kq})
	if err != nil {
		t.Fatal(err)
	}
	e := edSigned(t, sigverify.ConnectorQualificationV1, "qualification.ed25519.1", pq, canon)
	if err := reg2.Verify(sigverify.PurposeReplay, e); !errors.Is(err, sigverify.ErrAlgorithm) {
		t.Fatalf("an Ed25519 key under the HMAC kind: %v", err)
	}
	// a tampered HMAC record does not replay
	s3 := s
	s3.Canon = []byte(`{"command":"x.cmd","connector_id":"conn-a","tier":"C"}`)
	if err := reg.Verify(sigverify.PurposeReplay, s3); !errors.Is(err, sigverify.ErrSignature) {
		t.Fatalf("a tampered HMAC qualification replayed: %v", err)
	}
}

// The tenant is bound: a qualification signed for one tenant does not verify for another (the signed bytes carry tenant_id).
func TestAQualificationIsBoundToItsTenant(t *testing.T) { // A2010 wrong tenant
	kq, pq := qualKey(t, "qualification.ed25519.1", sigverify.StatusActive)
	reg, err := sigverify.NewRegistry([]sigverify.Key{kq})
	if err != nil {
		t.Fatal(err)
	}
	s := edSigned(t, sigverify.ConnectorQualificationV2, "qualification.ed25519.1", pq, []byte(qualCanon))
	if err := reg.Authorise(s); err != nil {
		t.Fatal(err)
	}
	s.Tenant = "ten_other"
	if err := reg.Authorise(s); !errors.Is(err, sigverify.ErrTenant) {
		t.Fatalf("another tenant: %v", err)
	}
	s.Tenant = ""
	if err := reg.Authorise(s); !errors.Is(err, sigverify.ErrTenant) {
		t.Fatalf("no tenant: %v", err)
	}
}

// A retired qualification key authorises nothing new and replays; a revoked one authorises nothing.
func TestARetiredOrRevokedQualificationKeyAuthorisesNothing(t *testing.T) { // A2010 rotation and revocation
	k1, p1 := qualKey(t, "qualification.ed25519.1", sigverify.StatusRetired)
	k2, p2 := qualKey(t, "qualification.ed25519.2", sigverify.StatusRevoked)
	reg, err := sigverify.NewRegistry([]sigverify.Key{k1, k2})
	if err != nil {
		t.Fatal(err)
	}
	canon := []byte(qualCanon)
	old := edSigned(t, sigverify.ConnectorQualificationV2, "qualification.ed25519.1", p1, canon)
	if err := reg.Authorise(old); !errors.Is(err, sigverify.ErrKeyStatus) {
		t.Fatalf("retired authorised: %v", err)
	}
	if err := reg.Verify(sigverify.PurposeReplay, old); err != nil {
		t.Fatalf("retired did not replay: %v", err)
	}
	rev := edSigned(t, sigverify.ConnectorQualificationV2, "qualification.ed25519.2", p2, canon)
	if err := reg.Authorise(rev); !errors.Is(err, sigverify.ErrKeyStatus) {
		t.Fatalf("revoked authorised: %v", err)
	}
}
