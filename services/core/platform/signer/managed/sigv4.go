package managed

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sort"
	"strings"
)

// v4Request is what Signature Version 4 covers.
type v4Request struct {
	Method, Path string
	Query        map[string]string
	// Headers are the headers to sign, names in lower case.
	Headers                map[string]string
	PayloadHash            string
	KeyID, Secret, AmzDate string
	Region, Service        string
}

// signV4 returns the Authorization header value of an AWS Signature Version 4 request. It is the algorithm of the published specification, from the standard library, and it is pinned to the specification's
// own test vector (sigv4_test.go).
func signV4(r v4Request) string {
	date := r.AmzDate[:8]
	names := make([]string, 0, len(r.Headers))
	for n := range r.Headers {
		names = append(names, n)
	}
	sort.Strings(names)
	var canonHeaders strings.Builder
	for _, n := range names {
		canonHeaders.WriteString(n + ":" + strings.Join(strings.Fields(r.Headers[n]), " ") + "\n")
	}
	signed := strings.Join(names, ";")
	canonical := strings.Join([]string{r.Method, uriEncode(r.Path, true), canonicalQuery(r.Query), canonHeaders.String(), signed, r.PayloadHash}, "\n")
	scope := date + "/" + r.Region + "/" + r.Service + "/aws4_request"
	canonSum := sha256.Sum256([]byte(canonical))
	toSign := strings.Join([]string{"AWS4-HMAC-SHA256", r.AmzDate, scope, hex.EncodeToString(canonSum[:])}, "\n")
	k := hmacSHA256(hmacSHA256(hmacSHA256(hmacSHA256([]byte("AWS4"+r.Secret), date), r.Region), r.Service), "aws4_request")
	sig := hex.EncodeToString(hmacSHA256(k, toSign))
	return "AWS4-HMAC-SHA256 Credential=" + r.KeyID + "/" + scope + ", SignedHeaders=" + signed + ", Signature=" + sig
}

func hmacSHA256(key []byte, msg string) []byte {
	m := hmac.New(sha256.New, key)
	m.Write([]byte(msg))
	return m.Sum(nil)
}

// uriEncode percent-encodes s as SigV4 requires: every byte except the unreserved set, and "/" when keepSlash.
func uriEncode(s string, keepSlash bool) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c >= 'A' && c <= 'Z', c >= 'a' && c <= 'z', c >= '0' && c <= '9', c == '-', c == '_', c == '.', c == '~', c == '/' && keepSlash:
			b.WriteByte(c)
		default:
			fmt.Fprintf(&b, "%%%02X", c)
		}
	}
	return b.String()
}

func canonicalQuery(query map[string]string) string {
	keys := make([]string, 0, len(query))
	for k := range query {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, uriEncode(k, false)+"="+uriEncode(query[k], false))
	}
	return strings.Join(parts, "&")
}
