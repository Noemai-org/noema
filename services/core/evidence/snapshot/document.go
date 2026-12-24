package snapshot

import "errors"

// ErrDocument is returned for a sealed document this core cannot read: a version it does not know, or a document that breaks the contract of the version it names.
var ErrDocument = errors.New("snapshot: not a sealed snapshot document this core reads")

// ParseSealed reads a sealed snapshot document under the contract version the document names.
func ParseSealed([]byte) (Sealed, error) { return Sealed{}, ErrDocument }
