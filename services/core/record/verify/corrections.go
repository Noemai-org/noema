package verify

// REC-07 / REQ-AUD-007 (A2241, approved as A2243; INV-11, INV-21): the verifier's rule for the correction anchor. The anchor store is write-once, so a well-formed but wrong anchor can never be
// deleted. A correction names it by key and version ID; the verifier treats the named anchor as void, and only once the correction itself verifies. Nothing here deletes, edits or clears anything:
// the kill switch a wrong anchor set stays set until the audited clearing action (REQ-OPS-002), and a correction that does not verify changes nothing.

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"fmt"
	"time"

	"github.com/Noemai-org/noema/services/core/execution/signing"
	"github.com/Noemai-org/noema/services/core/record/anchor"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

// PinnedKey is a correction key pinned outside the database (REC-07; SR on #1882): the key ID, the identity it belongs to and its public half, supplied by the verifier's own configuration. The Record the
// anchor defends lives in the database, so a key that only a signing_key row vouches for is no root of trust: a correction is honoured only when its key is one of these, byte for byte. With none pinned no
// correction is ever honoured (AGENT-16: no default).
type PinnedKey struct {
	KeyID    string
	Identity string
	Public   ed25519.PublicKey
}

// recordKeyIdentity is the identity whose key signs a correction: the Record key (PERD 41.1, the identity core-record).
const recordKeyIdentity = "core-record"

// CorrectionEvidence says whether the Record holds the event that records a correction (REC-07, PERD 32.4: the Record comes first). It is the verifier's only way to learn that, and it answers for
// the tenant under verification (INV-12). RecordEvidence is the production adapter (SECURITY_EVENT kind ANCHOR_CORRECTED, A2301 to A2306): with no port wired corrections are not honoured.
type CorrectionEvidence interface {
	Holds(ctx context.Context, tenantID string, c anchor.FoundCorrection) (bool, error)
}

// applyCorrections removes from the result the findings that a verified correction names, by key and version ID, and nothing else. A correction that does not verify is a malformed object (a
// finding, so a forged document is alerted, and it voids nothing). A key table that cannot be read is an error, never a pass. The voided anchor stays counted as an object that was read, and the
// finding it produced is kept in res.Voided as a void marker: a voided finding is never deleted or hidden (Founder ruling of 28 Dec 2026).
func applyCorrections(ctx context.Context, q chain.Queryer, tenantID string, res anchor.Result, evidence CorrectionEvidence, pinned []PinnedKey, readAt time.Time) (anchor.Result, error) {
	if len(res.Corrections) == 0 {
		return res, nil
	}
	type target struct{ key, version string }
	voided := map[target]bool{}
	var forged []anchor.Finding
	for _, fc := range res.Corrections {
		ok, err := correctionVerifies(ctx, q, fc.Doc, pinned, readAt)
		if err != nil {
			return res, err
		}
		if !ok {
			forged = append(forged, anchor.Finding{Kind: anchor.FindingMalformed, TenantID: tenantID, Key: fc.Key, VersionID: fc.VersionID})
			continue
		}
		// A correction that verifies is still honoured only when the Record holds its event (PERD 32.4: the Record comes first). With no evidence port, or when the Record does not hold it, it
		// voids nothing and is no finding: the wrong anchor stays a finding. A port that cannot answer is an error, never a pass.
		if evidence == nil {
			continue
		}
		held, err := evidence.Holds(ctx, tenantID, fc)
		if err != nil {
			return res, fmt.Errorf("%sread the Record's evidence of a correction: %w", errPrefix, err)
		}
		if !held {
			continue
		}
		voided[target{fc.Doc.WrongKey, fc.Doc.WrongVersionID}] = true
	}
	kept := make([]anchor.Finding, 0, len(res.Findings)+len(forged))
	for _, f := range res.Findings {
		if voided[target{f.Key, f.VersionID}] {
			res.Voided = append(res.Voided, f) // never deleted: it leaves the findings that halt, and stays as a void marker
			continue
		}
		kept = append(kept, f)
	}
	res.Findings = append(kept, forged...)
	res.Anchors += len(forged)
	return res, nil
}

// correctionVerifies reports whether a correction that is well formed is also signed by the Record key: the key ID is registered, belongs to the identity core-record, is not a key revoked at or
// before readAt, the time the verifier reads the correction (its own clock: the store's Reader gives no object time, and the correction's corrected_at is written by the signer, so a compromised key
// could date a correction before its compromise; no time inside the signed document is ever used for this rule) (the rule that makes an event UNTRUSTED_KEY), and the signature verifies over the correction's own domain tag and its canonical bytes without the signature.
func correctionVerifies(ctx context.Context, q chain.Queryer, c anchor.Correction, pinned []PinnedKey, readAt time.Time) (bool, error) {
	signed, err := c.SigningBytes()
	if err != nil {
		return false, nil
	}
	pin, ok := pinnedKey(pinned, c.KeyID)
	if !ok {
		return false, nil // not pinned outside the database: the database alone never makes a key a root of trust
	}
	rows, err := q.Query(ctx, `SELECT identity, public_key, status, compromised_since FROM signing_key WHERE key_id = $1`, c.KeyID)
	if err != nil {
		return false, fmt.Errorf("%sread the correction's key: %w", errPrefix, err)
	}
	defer rows.Close()
	if !rows.Next() {
		return false, rows.Err()
	}
	var (
		identity, status string
		pub              []byte
		compromised      *time.Time
	)
	if err := rows.Scan(&identity, &pub, &status, &compromised); err != nil {
		return false, fmt.Errorf("%sread the correction's key: %w", errPrefix, err)
	}
	switch {
	case identity != recordKeyIdentity || len(pub) != ed25519.PublicKeySize || !bytes.Equal(pub, pin):
		return false, nil // the row must hold exactly the pinned key: a rewritten row is refused
	case status == "REVOKED" && (compromised == nil || !readAt.Before(*compromised)):
		return false, nil
	}
	return signing.Verify(ed25519.PublicKey(pin), signing.AnchorCorrectionTag, signed, c.Sig), nil
}

// pinnedKey finds the pinned public key of a key ID: only a pin of the identity core-record with a whole Ed25519 key counts. No pin, or none for this ID, is not found.
func pinnedKey(pinned []PinnedKey, keyID string) (ed25519.PublicKey, bool) {
	for _, p := range pinned {
		if p.KeyID == keyID && p.Identity == recordKeyIdentity && len(p.Public) == ed25519.PublicKeySize {
			return p.Public, true
		}
	}
	return nil, false
}
