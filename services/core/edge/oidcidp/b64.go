package oidcidp

import (
	"encoding/base64"
	"strings"
)

// rawURL is the one decoder of a token's segments and of a key's coordinates: strict (the unused trailing bits must be zero) and one that refuses a carriage return or a line feed anywhere, which Go's
// decoder would skip: otherwise one token would have two spellings (the finding of SEC-22, the same as edge/session's).
var rawURL strictDecoder

type strictDecoder struct{}

func (strictDecoder) DecodeString(s string) ([]byte, error) {
	if i := strings.IndexAny(s, "\r\n"); i >= 0 {
		return nil, base64.CorruptInputError(i)
	}
	return base64.RawURLEncoding.Strict().DecodeString(s)
}
