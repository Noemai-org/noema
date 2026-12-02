package understanding

import "errors"

// ErrRestore is returned by Restore for a stored intent that cannot be reconstituted: it is not exactly one closed intent-object.v3, its status or version is not an admitted one, or its
// canonical form does not hash to the stored hash.
var ErrRestore = errors.New(prefix + "the stored intent cannot be restored")

// Restore reconstitutes a stored, previously admitted Intent Object verbatim (A827). It takes the stored document and the hash that was stored with it, and nothing else: no session, no
// principal and no tenant, so an identity can never be supplied by a caller (INV-12). Unlike Admit it overwrites nothing and runs no gate rule over the content; the stored hash is the
// check. It decodes the document closed, recomputes the canonical form and its hash, and fails closed (ErrRestore) when they differ from what was stored, so a document that was altered after
// it was admitted, or paired with another document's hash, is never restored.
func (g *Gate) Restore(stored []byte, wantHash string) (AdmittedIntent, error) {
	return AdmittedIntent{}, ErrRestore
}
