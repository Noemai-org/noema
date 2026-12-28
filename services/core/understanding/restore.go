package understanding

import (
	"encoding/json"
	"errors"
	"regexp"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
)

// ErrRestore is returned by Restore for a stored intent that cannot be reconstituted: it is not exactly one closed intent-object.v3, its status or schema version is not an admitted one, or
// its canonical form does not hash to the stored hash.
var hashRestoreRe = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)

var ErrRestore = errors.New(prefix + "the stored intent cannot be restored")

// Restore reconstitutes a stored, previously admitted Intent Object verbatim (A827). It takes the stored document and the hash that was stored with it, and nothing else: no session, no
// principal and no tenant, so an identity can never be supplied by a caller (INV-12). Unlike Admit it overwrites nothing and runs no gate rule over the content; the stored hash is the
// check. It decodes the document closed, recomputes the canonical form and its hash, and fails closed (ErrRestore) when they differ from what was stored, so a document that was altered after
// it was admitted, or paired with another document's hash, is never restored.
func (g *Gate) Restore(stored []byte, wantHash string) (AdmittedIntent, error) {
	if g == nil || !hashRestoreRe.MatchString(wantHash) || wholeDocument(stored) != nil {
		return AdmittedIntent{}, ErrRestore
	}
	var o contracts.IntentObjectV3
	if err := json.Unmarshal(stored, &o); err != nil { // a closed decode: an unknown, repeated, missing or null member is refused
		return AdmittedIntent{}, ErrRestore
	}
	if string(o.SchemaVersion) != schemaVersion || o.Status != contracts.EnumsV1IntentStatusVALIDATED {
		return AdmittedIntent{}, ErrRestore
	}
	canon, err := canonical(o)
	if err != nil || hashOf(canon) != wantHash {
		return AdmittedIntent{}, ErrRestore
	}
	return AdmittedIntent{obj: o, hash: wantHash, raw: canon}, nil
}
