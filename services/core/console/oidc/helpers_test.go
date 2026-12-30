package oidc_test

import (
	"encoding/base64"
	"encoding/json"
)

func rawb64(b []byte) string { return base64.RawURLEncoding.EncodeToString(b) }
func b64raw(b []byte) string { return rawb64(b) }
func b64(v map[string]any) string {
	j, _ := json.Marshal(v)
	return rawb64(j)
}
