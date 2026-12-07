package controller

import (
	"bytes"
	"encoding/json"
	"fmt"
)

// DecodeGrant reads a stored grant document (the signed members, without `sig`) and its stored signature into a SignedGrant (E1). A document with a member Execution does not know is
// refused: the signature covers the members, so an unknown member could never have been verified.
func DecodeGrant(raw []byte, keyID, sig string) (SignedGrant, error) {
	var g Grant
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&g); err != nil {
		return SignedGrant{}, fmt.Errorf("%sdecode grant: %w", errPrefix, err)
	}
	return SignedGrant{Grant: g, Sig: Sig{KeyID: keyID, Value: sig}}, nil
}
