package layer

import (
	"context"
	"errors"
	"net"

	"github.com/Noemai-org/noema/services/core/platform/sourceread"
)

// ClassifyError maps the error of a source read to the ReadClass the status function understands (PERD §21.1, REQ-CTX-002). A nil error is an OK read. It classifies on the generic port's
// closed failure set (platform/sourceread, EVD-07 slice 1; A1766, A1800), never on a string prefix of the raw code: a connector's own error crosses as the port's ReadError it stands for
// (sourceread.Carrier). An unavailable source is a timeout, rate-limited or a server error; a refused credential is read as out of scope; a failure that is not one of the port's own is
// MALFORMED, which is UNKNOWN: nothing here can make a read KNOWN.
func ClassifyError(err error) ReadClass {
	if err == nil {
		return ReadOK
	}
	if errors.Is(err, ErrCircuitOpen) {
		return ReadCircuitOpen // never made: no bytes, no source failure (CAP-01, A1548)
	}
	re := sourceread.ErrorOf(err)
	if re == nil {
		// A typed nil carries no failure to read: it is an error nobody foresaw, MALFORMED, never a panic. A deadline that expires inside a call, or a network timeout the connector did
		// not wrap, means the source could not be read in time: UNAVAILABLE, not an unreadable answer.
		var ne net.Error
		if errors.Is(err, context.DeadlineExceeded) || (errors.As(err, &ne) && ne.Timeout()) {
			return ReadTimeout
		}
		return ReadMalformed
	}
	switch re.Failure {
	case sourceread.FailureTimeout:
		return ReadTimeout
	case sourceread.FailureRateLimited:
		return ReadRateLimited
	case sourceread.FailureUnavailable:
		return ReadServerError
	case sourceread.FailureNotFound:
		return ReadNotFound
	case sourceread.FailureUnauthorized:
		return ReadOutOfScope
	default: // INVALID, MALFORMED and any failure outside the closed set
		return ReadMalformed
	}
}

// BodyOf says what the response bytes of a failed read were: the hash the connector recorded for the bytes it received (sourceread.ReadError.RawHash), or noBytes when none arrived (a
// timeout, a reset, a deadline that expired inside a call, an error the connector did not produce). A nil error has neither. It is the pair the Builder needs for a failed read: exactly
// one of a body hash and an explicit no-bytes.
func BodyOf(err error) (rawHash string, noBytes bool) {
	if err == nil {
		return "", false
	}
	if re := sourceread.ErrorOf(err); re != nil && re.RawHash != "" {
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
	if re := sourceread.ErrorOf(err); re != nil && re.Failure == sourceread.FailureInvalid {
		return HealthNotCounted
	}
	switch ClassifyError(err) {
	case ReadNotFound, ReadOutOfScope:
		return Healthy
	default: // TIMEOUT, SERVER_ERROR, RATE_LIMITED, MALFORMED
		return Unhealthy
	}
}
