package grants

import (
	"regexp"

	"github.com/Noemai-org/noema/services/core/platform/signer"
)

// AlgorithmEd25519 is how Trust signs grants, confirmation requests and Decision Records (SoT §47.4, F-5). The HMAC ring of slice 1 is gone (SEC-20): nothing in the live path signs or
// verifies with a shared secret.
const AlgorithmEd25519 = "ed25519"

// Signer is platform/signer.Signer: the one interface every power signs through (SEC-21-2). A key ID names its algorithm and its identity: Trust's are trust.ed25519.<N>. A Signer holds its key and
// hands out nothing but signatures: the file backend is trust/grants/trustkey, and a managed key service is another implementation of this interface (the interface is KMS-shaped).
type Signer = signer.Signer

var trustKeyIDRe = regexp.MustCompile(`^trust\.ed25519\.[1-9][0-9]{0,5}$`)

// IsTrustKeyID reports whether id is a key ID of Trust's signing identity: trust.ed25519.<N> with no leading zero and at most six digits (the form of platform/sigverify).
func IsTrustKeyID(id string) bool { return trustKeyIDRe.MatchString(id) }
