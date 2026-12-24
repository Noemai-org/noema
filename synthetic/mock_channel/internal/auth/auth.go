// Package auth holds the two credential checks of mock_channel: a bearer token and a signed body. SYNTHETIC.
package auth

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// Bearer returns the token of an Authorization header, or "".
func Bearer(r *http.Request) string {
	token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !ok {
		return ""
	}
	return token
}

// Same compares two credentials in constant time. An empty one never matches.
func Same(got, want string) bool {
	return want != "" && subtle.ConstantTimeCompare([]byte(got), []byte(want)) == 1
}

func mac(secret, t string, body []byte) string {
	h := hmac.New(sha256.New, []byte(secret))
	h.Write([]byte(t + "."))
	h.Write(body)
	return hex.EncodeToString(h.Sum(nil))
}

// Sign makes a signature header value: t=<unix seconds>,v1=<hex HMAC-SHA-256(secret, t + "." + body)>.
func Sign(secret string, at time.Time, body []byte) string {
	t := strconv.FormatInt(at.Unix(), 10)
	return fmt.Sprintf("t=%s,v1=%s", t, mac(secret, t, body))
}

// Verify checks a signature header value: the signature first, then that its time is within window of now, in either direction. The reason is a code, never a secret.
func Verify(secret, header string, body []byte, now time.Time, window time.Duration) (reason string, ok bool) {
	t, v1, found := strings.Cut(header, ",v1=")
	t, prefixed := strings.CutPrefix(t, "t=")
	seconds, err := strconv.ParseInt(t, 10, 64)
	if !found || !prefixed || err != nil || strconv.FormatInt(seconds, 10) != t {
		return "malformed_signature", false
	}
	if !Same(v1, mac(secret, t, body)) {
		return "bad_signature", false
	}
	if age := now.Sub(time.Unix(seconds, 0)); age > window || age < -window {
		return "outside_replay_window", false
	}
	return "", true
}
