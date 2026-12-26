package verify

// REC-07 / REQ-AUD-007 (A2241, approved as A2243; INV-11, INV-21): the verifier's rule for the correction anchor. The anchor store is write-once, so a well-formed but wrong anchor can never be
// deleted. A correction names it by key and version ID; the verifier treats the named anchor as void, and only once the correction itself verifies. Nothing here deletes, edits or clears anything:
// the kill switch a wrong anchor set stays set until the audited clearing action (REQ-OPS-002), and a correction that does not verify changes nothing.

import (
	"context"
	"crypto/ed25519"
	"fmt"
	"time"

	"github.com/Noemai-org/noema/services/core/execution/signing"
	"github.com/Noemai-org/noema/services/core/record/anchor"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

// recordKeyIdentity is the identity whose key signs a correction: the Record key (PERD 41.1, the identity core-record).
const recordKeyIdentity = "core-record"

// CorrectionEvidence says whether the Record holds the event that records a correction (REC-07, PERD 32.4: the Record comes first). It is the verifier's only way to learn that, and it answers for
// the tenant under verification (INV-12). The Record event is not built yet (A2241 Q1, Q4 are open), so no adapter exists: with none wired corrections are not honoured.
type CorrectionEvidence interface {
	Holds(ctx context.Context, tenantID string, c anchor.FoundCorrection) (bool, error)
}

// applyCorrections removes from the result the findings that a verified correction names, by key and version ID, and nothing else. A correction that does not verify is a malformed object (a
// finding, so a forged document is alerted, and it voids nothing). A key table that cannot be read is an error, never a pass. The voided anchor stays counted as an object that was read.
func applyCorrections(ctx context.Context, q chain.Queryer, tenantID string, res anchor.Result) (anchor.Result, error) {
	if len(res.Corrections) == 0 {
		return res, nil
	}
	type target struct{ key, version string }
	voided := map[target]bool{}
	var forged []anchor.Finding
	for _, fc := range res.Corrections {
		ok, err := correctionVerifies(ctx, q, fc.Doc)
		if err != nil {
			return res, err
		}
		if !ok {
			forged = append(forged, anchor.Finding{Kind: anchor.FindingMalformed, TenantID: tenantID, Key: fc.Key, VersionID: fc.VersionID})
			continue
		}
		voided[target{fc.Doc.WrongKey, fc.Doc.WrongVersionID}] = true
	}
	kept := make([]anchor.Finding, 0, len(res.Findings)+len(forged))
	for _, f := range res.Findings {
		if !voided[target{f.Key, f.VersionID}] {
			kept = append(kept, f)
		}
	}
	res.Findings = append(kept, forged...)
	res.Anchors += len(forged)
	return res, nil
}

// correctionVerifies reports whether a correction that is well formed is also signed by the Record key: the key ID is registered, belongs to the identity core-record, is not a key revoked at or
// before the correction (the rule that makes an event UNTRUSTED_KEY), and the signature verifies over the correction's own domain tag and its canonical bytes without the signature.
func correctionVerifies(ctx context.Context, q chain.Queryer, c anchor.Correction) (bool, error) {
	signed, err := c.SigningBytes()
	if err != nil {
		return false, nil
	}
	at, err := time.Parse("2006-01-02T15:04:05Z", c.CorrectedAt)
	if err != nil {
		return false, nil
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
	case identity != recordKeyIdentity || len(pub) != ed25519.PublicKeySize:
		return false, nil
	case status == "REVOKED" && (compromised == nil || !at.Before(*compromised)):
		return false, nil
	}
	return signing.Verify(ed25519.PublicKey(pub), signing.AnchorCorrectionTag, signed, c.Sig), nil
}
