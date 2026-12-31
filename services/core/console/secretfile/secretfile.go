// Package secretfile reads the files the console process is given: a secret (the database login's address, the identity provider's client secret, the TLS private key) and a public file (the
// identity provider's keys, the group map, the certificate) (UI-08; REQ-SEC-001; INV-29). The checks are the ones of cmd/ops and of trust/grants/keyfiles, written again here because the
// console must not link the grant code (the boundary test of cmd/console).
//
// A secret file is opened without following a link and without blocking on a special file, and the OPEN descriptor is checked: a regular file, owned by the process's user, mode 0400, not
// empty and no larger than the limit. A public file is a regular file that no group or other user may write. An error says what was wrong with the file and never holds its path or its content.
//
// May import: the standard library.
//
// Must never: log or return a secret or its path; fall back to another file, to an environment variable or to a weaker mode; run where the owner and the mode cannot be checked.
package secretfile

import "errors"

// ErrUnsupported marks a system on which the owner and mode of a file cannot be checked. Nothing is read there.
var ErrUnsupported = errors.New("secretfile: files cannot be checked on this system")

// ReadSecret reads a secret file of 1 to maxBytes bytes under the rules above.
func ReadSecret(path string, maxBytes int) ([]byte, error) {
	if maxBytes < 1 {
		return nil, errors.New("secretfile: the size limit must be positive")
	}
	b, err := read(path, maxBytes, true)
	if err != nil {
		return nil, err
	}
	if len(b) == 0 {
		return nil, errors.New("secretfile: the file is empty")
	}
	return b, nil
}

// ReadPublic reads a public file of at most maxBytes bytes under the rules above.
func ReadPublic(path string, maxBytes int) ([]byte, error) {
	if maxBytes < 1 {
		return nil, errors.New("secretfile: the size limit must be positive")
	}
	return read(path, maxBytes, false)
}
