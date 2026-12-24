//go:build !unix

package ring

import "errors"

// readKeyFile refuses on a system where the owner and mode of a file cannot be checked: nothing is loaded there, so no weaker check ever stands in.
func readKeyFile(string, int) ([]byte, error) {
	return nil, errors.New("key files cannot be checked on this system")
}
