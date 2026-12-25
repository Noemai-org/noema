// Package awskms is the AWS KMS backend of the managed key service (SEC-24; A2015, A2146; REQ-SEC-005, REQ-AUD-006, REQ-SEC-006; SoT §47.4; INV-03, INV-29): its settings, its key-management client
// and the facts it gives the GOVERNED check.
//
// Signing is platform/signer/managed over the shared transport. This package holds the rest: the settings of the backend (every one required, none with a default in code), the key-management
// client that creates a key version, reads its public half and disables or schedules the deletion of a retired one (the rotation principal's calls, which cannot sign), and the creation date of the
// keys in force for the rotation check.
//
// It speaks plain HTTPS from the standard library with the repository's own Signature Version 4, through managed.Transport. There is no provider SDK in the core manifest (SoT §51) and no new
// dependency. It has no state: a key version is one provider key, referred to by its key ID and never by an alias that could be re-pointed (this package creates an alias as a label for the operator and
// never calls UpdateAlias).
//
// May import: platform/clock, platform/signer, platform/signer/managed. Must never: be imported by the model service, the console or a connector; hold a seed, a long-lived key or a default value.
package awskms
