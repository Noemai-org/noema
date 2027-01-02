package signing

import (
	"context"

	"github.com/Noemai-org/noema/services/core/platform/signer"
)

// ServiceSigner makes any signer.Signer (a managed key service's, SEC-24) the signer of the three ports that are not interfaces of their own: record/chain.Signer (a Record event), the Controller's
// receipt signer and Outcome's verdict signer. It does what Ring does for a key file, through SignWith, so the message, the identity rule, the shape check and the context are the same for both backends, and a
// Signer that gives no signature gives no receipt, no verdict and no Record event. It holds no key.
type ServiceSigner struct{ S signer.Signer }

// SignRecordEvent signs a Record event body under the label of its schema_version (RecordEventTagFor).
func (a ServiceSigner) SignRecordEvent(ctx context.Context, doc map[string]any) (keyID, sigHex string, signedJCS []byte, err error) {
	version, _ := doc["schema_version"].(string)
	s, err := SignWith(ctx, a.S, RecordEventTagFor(version), doc)
	if err != nil {
		return "", "", nil, err
	}
	return s.KeyID, s.Value, s.SignedJCS, nil
}

// SignReceipt signs an Execution Receipt document under the tag of its schema_version (ReceiptTagFor).
func (a ServiceSigner) SignReceipt(ctx context.Context, doc map[string]any) (keyID, sigHex string, signedJCS []byte, err error) {
	version, _ := doc["schema_version"].(string)
	s, err := SignWith(ctx, a.S, ReceiptTagFor(version), doc)
	if err != nil {
		return "", "", nil, err
	}
	return s.KeyID, s.Value, s.SignedJCS, nil
}

// SignJCS signs bytes that are already a canonical document under tag (an Outcome verdict).
func (a ServiceSigner) SignJCS(ctx context.Context, tag Tag, jcs []byte) (Signed, error) {
	return SignJCSWith(ctx, a.S, tag, jcs)
}

// Backend says where the wrapped signer's keys live, so the composition reads the form (a managed signer signs the digest form, A2130) from the signer it composed: "managed" when the wrapped signer is a
// managed key service's, and "" when it is not or says nothing.
func (a ServiceSigner) Backend() string {
	if b, ok := a.S.(signer.Backended); ok {
		return b.Backend()
	}
	return ""
}
