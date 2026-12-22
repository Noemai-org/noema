package keydir

import (
	"errors"

	"github.com/Noemai-org/noema/services/core/platform/sigverify"
)

// Options says how many active public keys may be mounted at once: the rotation overlap (REQ-SEC-005). There is no default.
type Options struct{ MaxActive int }

// Load builds the verifying registry of one identity from dir.
func Load(identity, dir string, opt Options) (*sigverify.Registry, error) {
	return nil, errors.New("keydir: not built")
}
