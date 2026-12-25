//go:build !unix

package keydir

import "errors"

// readPublic refuses on a system where the owner and mode of a file cannot be checked: nothing is loaded there, so no weaker check ever stands in (the core runs on Linux in Compose).
func readPublic(string, int) ([]byte, error) {
	return nil, errors.New("the owner and mode of a file cannot be checked on this system")
}
