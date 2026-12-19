package layer

import (
	"context"
	"errors"
	"net"
	"strings"

	"github.com/Noemai-org/noema/services/core/adapters"
)

// ClassifyError maps the error of an adapter read to the ReadClass the status function understands (PERD §21.1, REQ-CTX-002). A nil error
// is an OK read. An unavailable source is UNAVAILABLE whatever the cause; a refused credential is read as out of scope; a failure that is
// not one of the adapter's own is MALFORMED, which is UNKNOWN: nothing here can make a read KNOWN.
func ClassifyError(err error) ReadClass {
	if err == nil {
		return ReadOK
	}
	if errors.Is(err, ErrCircuitOpen) {
		return ReadCircuitOpen // never made: no bytes, no source failure (CAP-01, A1548)
	}
	var re *adapters.ReadError
	if !errors.As(err, &re) || re == nil {
		// errors.As is true for a typed nil *ReadError, which carries no failure to read: it is an error nobody foresaw, MALFORMED, never a panic.
		// A deadline that expires inside a call, or a network timeout the adapter did not wrap, means the source could not be read in time:
		// UNAVAILABLE, not an unreadable answer.
		var ne net.Error
		if errors.Is(err, context.DeadlineExceeded) || (errors.As(err, &ne) && ne.Timeout()) {
			return ReadTimeout
		}
		return ReadMalformed
	}
	switch re.Failure {
	case adapters.ReadUnavailable:
		switch {
		case strings.HasPrefix(re.RawCode, "TIMEOUT"):
			return ReadTimeout
		case strings.HasPrefix(re.RawCode, "429"), re.RetryAfter > 0:
			return ReadRateLimited
		default:
			return ReadServerError
		}
	case adapters.ReadNotFound:
		return ReadNotFound
	case adapters.ReadUnauthorized:
		return ReadOutOfScope
	default: // INVALID, MALFORMED and any failure added later
		return ReadMalformed
	}
}

// BodyOf says what the response bytes of a failed read were: the hash the adapter recorded for the bytes it received (adapters.ReadError.RawHash), or noBytes when none
// arrived (a timeout, a reset, a deadline that expired inside a call, an error the adapter did not produce). A nil error has neither. It is the pair the Builder needs for
// a failed read: exactly one of a body hash and an explicit no-bytes.
func BodyOf(err error) (rawHash string, noBytes bool) {
	if err == nil {
		return "", false
	}
	var re *adapters.ReadError
	if errors.As(err, &re) && re != nil && re.RawHash != "" {
		return re.RawHash, false
	}
	return "", true
}

// HealthOf says what one read's result says about the source, for the circuit of its read capability (CAP-01, A1548). It is decided here, with ClassifyError, and nowhere else.
// An answer counts as healthy unless it says the source is unavailable. A read that failed counts against the source when the source could not answer in time or at all (a timeout counts,
// A1548), or answered what could not be read; a refusal (not found, a refused credential) is an answer. A read never made, or one our own request made invalid, says nothing about the source
// and is not counted.
func HealthOf(err error, unavailable bool) Health {
	if err == nil {
		if unavailable {
			return Unhealthy
		}
		return Healthy
	}
	if errors.Is(err, ErrCircuitOpen) {
		return HealthNotCounted
	}
	var re *adapters.ReadError
	if errors.As(err, &re) && re != nil && re.Failure == adapters.ReadInvalid {
		return HealthNotCounted
	}
	switch ClassifyError(err) {
	case ReadNotFound, ReadOutOfScope:
		return Healthy
	default: // TIMEOUT, SERVER_ERROR, RATE_LIMITED, MALFORMED
		return Unhealthy
	}
}
