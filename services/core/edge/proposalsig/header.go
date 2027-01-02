package proposalsig

import (
	"encoding/base64"
	"regexp"
	"strconv"
	"strings"
)

// Header is the name of the signature header (a proposal of BEN-39 P2; A1490 D1). Exactly one is accepted.
const Header = "Noema-Agent-Signature"

// Params are the parameters of one signature header.
type Params struct {
	Kid       string
	Created   int64
	Expires   int64
	Nonce     string
	Signature []byte // 64 bytes, r||s
}

// The header is `kid=<agk_…>, created=<unix>, expires=<unix>, nonce=<b64url>, sig=<b64url>`, in this order, each once, separated by ", ", no quoting,
// no other parameter. One spelling per header, so two headers that say the same thing are the same bytes.
var (
	headerRe = regexp.MustCompile(`^kid=(agk_[0-9A-Za-z]{2,32}), created=(0|[1-9][0-9]{0,15}), expires=(0|[1-9][0-9]{0,15}), nonce=([A-Za-z0-9_-]{22,128}), sig=([A-Za-z0-9_-]{86})$`)
	b64      = base64.RawURLEncoding.Strict()
)

// ParseHeader reads the values of the signature header. Anything but exactly one well-formed value is ErrInvalid (D3 step 3).
func ParseHeader(values []string) (Params, error) {
	if len(values) != 1 {
		return Params{}, refuse("exactly one signature header")
	}
	v := values[0]
	if strings.ContainsAny(v, "\r\n\t") {
		return Params{}, refuse("header")
	}
	m := headerRe.FindStringSubmatch(v)
	if m == nil {
		return Params{}, refuse("header")
	}
	created, err1 := strconv.ParseInt(m[2], 10, 64)
	expires, err2 := strconv.ParseInt(m[3], 10, 64)
	sig, err3 := b64.DecodeString(m[5])
	if err1 != nil || err2 != nil || err3 != nil || len(sig) != sigLen {
		return Params{}, refuse("header")
	}
	return Params{Kid: m[1], Created: created, Expires: expires, Nonce: m[4], Signature: sig}, nil
}
