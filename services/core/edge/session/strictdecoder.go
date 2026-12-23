package session

import (
	"encoding/base64"
	"strings"
)

// strictDecoder is the one base64 decoder of a token's segments. It is RawURLEncoding in strict mode (the unused trailing bits must be zero) and it refuses a carriage return
// or a line feed anywhere in the input: Go's decoder skips both, so a segment with one added would decode to the same bytes and one token would have two spellings (SEC-22,
// found by the Authenticator conformance suite). Every kind of token the package verifies decodes through it.
type strictDecoder struct{}

// DecodeString decodes s or returns an error; it never skips a character.
func (strictDecoder) DecodeString(s string) ([]byte, error) {
	if i := strings.IndexAny(s, "\r\n"); i >= 0 {
		return nil, base64.CorruptInputError(i)
	}
	return base64.RawURLEncoding.Strict().DecodeString(s)
}
