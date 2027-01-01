package signing_test

// SEC-21 (qualsig; A2010; REQ-SEC-005, REQ-OPS-006; INV-03, INV-34; SYNTHETIC keys, AGENT-25). The connector qualification record has its own domain tag and its own owner: only the identity
// `qualification` signs it, and no other kind's signature is a qualification's. The verifier's pin to this tag is the last test.

import (
	"context"
	"testing"

	"github.com/Noemai-org/noema/services/core/execution/signing"
	"github.com/Noemai-org/noema/services/core/platform/sigverify"
)

func TestTheQualificationTagIsItsOwn(t *testing.T) {
	if signing.QualificationTag != "noema/connector-qualification/v2\n" {
		t.Fatalf("tag %q", signing.QualificationTag)
	}
	for _, other := range []signing.Tag{signing.ReceiptTag, signing.RecordEventTag, signing.RecordEventV6Tag, signing.OutcomeVerdictTag} {
		if other == signing.QualificationTag {
			t.Fatalf("the qualification tag equals %q", other)
		}
	}
	got, err := sigverify.SigningMessage(sigverify.ConnectorQualificationV2, []byte(`{"a":1}`))
	if err != nil || string(got) != string(signing.QualificationTag)+`{"a":1}` {
		t.Fatalf("the verifier's message %q (%v) is not the signer's tag and bytes", got, err)
	}
}

func TestOnlyTheQualificationIdentitySignsTheQualificationTag(t *testing.T) { // A2010: per-identity ownership
	doc := map[string]any{"schema_version": "1.0", "tenant_id": "ten_aa", "connector_id": "conn-a"}
	qs, err := ringOf(t, "qualification", 1).SignerFor(signing.QualificationTag)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := signing.SignWith(context.Background(), qs, signing.QualificationTag, doc); err != nil {
		t.Errorf("qualification: %v", err)
	}
	for _, id := range []string{"core-execution", "core-outcome", "core-trust", "admin", "trust"} {
		if s, err := ringOf(t, id, 1).SignerFor(signing.QualificationTag); err == nil {
			if _, err := signing.SignWith(context.Background(), s, signing.QualificationTag, doc); err == nil {
				t.Errorf("%s signed a qualification record", id)
			}
			t.Errorf("%s was given a signer for the qualification tag", id)
		}
	}
	// and the qualification identity signs nothing of the others': a bound signer is refused for their tags, and the qualification-bound signer refuses their messages
	for _, tag := range []signing.Tag{signing.ReceiptTag, signing.OutcomeVerdictTag, signing.ReceiptDigestTag, signing.OutcomeVerdictDigestTag} {
		if _, err := signing.SignWith(context.Background(), qs, tag, doc); err == nil {
			t.Errorf("the qualification identity signed under %q", tag)
		}
	}
}
