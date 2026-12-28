package webhook

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// The header of our signature and the header of the receiver's.
const (
	signatureHeader = "Noema-Signature"
	receiptHeader   = "Receipt-Signature"
)

func mac(secret, t string, content []byte) []byte {
	h := hmac.New(sha256.New, []byte(secret))
	h.Write([]byte(t + "."))
	h.Write(content)
	return h.Sum(nil)
}

// sign makes t=<unix seconds>,v1=<hex HMAC-SHA-256(secret, t + "." + body)>.
func sign(secret string, at time.Time, content []byte) string {
	t := strconv.FormatInt(at.Unix(), 10)
	return "t=" + t + ",v1=" + hex.EncodeToString(mac(secret, t, content))
}

// signedBy checks the receiver's signature over the exact bytes of an answer. Its time is not judged against our clock: an absence is measured with the as_of inside the signed answer.
func signedBy(secret string, h http.Header, content []byte) bool {
	t, v1, found := strings.Cut(h.Get(receiptHeader), ",v1=")
	t, prefixed := strings.CutPrefix(t, "t=")
	got, err := hex.DecodeString(v1)
	return found && prefixed && wholeSecondsOnly(t) && err == nil && hmac.Equal(got, mac(secret, t, content))
}

// wholeSecondsOnly is true for a time written as unsigned digits that fit an int64: the only form the receiver writes. Anything else is not its statement, even with a MAC that checks.
func wholeSecondsOnly(t string) bool {
	if t == "" || strings.Trim(t, "0123456789") != "" {
		return false
	}
	_, err := strconv.ParseInt(t, 10, 64)
	return err == nil
}

func digestOf(content []byte) string {
	sum := sha256.Sum256(content)
	return digestPrefix + hex.EncodeToString(sum[:])
}
