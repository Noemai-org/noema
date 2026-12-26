// Package keyfiles is the checked reader of the secret files the deploy step mounts (SEC-09; REQ-SEC-005, REQ-SEC-001; INV-03, INV-29): a regular file, not a link, owned by the process's
// user, mode 0400, no larger than a stated limit, opened without blocking on a special file. Every key and DSN file of the core is read through it (the DSN directories, the model client's
// private key, the input-hash key, and the Ed25519 signing seeds of trust/grants/trustkey).
//
// The HMAC grant-key loader that lived here until SEC-20 is gone: grants and confirmations are signed with Ed25519 (SoT §47.4, F-5), and nothing in the live path reads or verifies an HMAC key.
//
// May import: the standard library only.
//
// Must never: print, log or return a secret or any part of one (an error names the file, never its content); follow a symbolic link or block on a special file; fall back to a default key, to
// an environment variable or to a weaker file mode; run on a system where the owner and the mode of a file cannot be checked.
package keyfiles

import "errors"

// ErrUnsupported marks a system on which the owner and mode of a key file cannot be checked. Nothing is read there.
var ErrUnsupported = errors.New("keyfiles: key files cannot be checked on this system")

// ReadFile reads one secret file under the checks above: opened without following a link or blocking on a special file; a regular file owned by the process's user with mode 0400;
// at most maxBytes long. The error never holds the file's content. It is for every secret that is a file: a key seed, a DSN, an input-hash key.
func ReadFile(path string, maxBytes int) ([]byte, error) {
	if maxBytes < 1 {
		return nil, errors.New("the size limit must be positive")
	}
	return readKeyFile(path, maxBytes)
}
