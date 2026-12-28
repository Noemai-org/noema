package adapters

import "time"

// ReadFailure is why a read produced no usable answer. UNKNOWN and UNAVAILABLE are real answers
// (PERD 34.4): the caller maps them to an evidence status and never to "does not exist".
type ReadFailure string

// Every read failure.
const (
	ReadUnavailable  ReadFailure = "UNAVAILABLE"  // timeout, reset, 5xx, 429, no response
	ReadNotFound     ReadFailure = "NOT_FOUND"    // 404: the id is not in this tenant's scope
	ReadInvalid      ReadFailure = "INVALID"      // 400: the adapter or its caller built a bad query
	ReadUnauthorized ReadFailure = "UNAUTHORIZED" // 401 or 403: the adapter's credential or scope is wrong
	ReadMalformed    ReadFailure = "MALFORMED"    // a 2xx body the adapter cannot read: schema drift is UNKNOWN
)

// ReadError is returned by the read methods. It carries no response body and no credential.
type ReadError struct {
	Failure    ReadFailure
	RawCode    string
	RetryAfter time.Duration
	// RawHash is "sha256:" and the hex SHA-256 of the response bytes the adapter received, set wherever it has them (a non-2xx body, a malformed
	// 2xx body). It is empty only when no bytes arrived (a timeout, a reset, no response). The Evidence Layer needs it to hash an error read.
	RawHash string
}

func (e *ReadError) Error() string {
	return "target read failed: " + string(e.Failure) + " (" + e.RawCode + ")"
}
