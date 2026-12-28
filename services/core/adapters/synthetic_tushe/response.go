package synthetic_tushe

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/Noemai-org/noema/services/core/adapters"
)

// How every read client of this package reads a response: its size bound, its media type, its strict decoding, its hash and its failure (REQ-ENV-005, INV-19).

const maxBody = 1 << 20

var codePattern = regexp.MustCompile(`^[A-Z][A-Z0-9_]{0,39}$`)

type wireError struct {
	Error struct {
		Code      string `json:"code"`
		Retryable bool   `json:"retryable"`
		Details   []struct {
			Field string `json:"field"`
			Issue string `json:"issue"`
		} `json:"details"`
	} `json:"error"`
}

// isJSONResponse reports whether a response declares application/json. A body under any other Content-Type is not
// the contract's document, whatever the bytes look like (REQ-ENV-005 as amended: a wrong Content-Type is never a fact).
func isJSONResponse(h http.Header) bool {
	mediaType, _, err := mime.ParseMediaType(h.Get("Content-Type"))
	return err == nil && mediaType == "application/json"
}

// strict decodes one JSON document. Unknown fields are refused: schema drift is UNKNOWN, never a guess (EVD-05).
func strict(raw []byte, v any) error {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return err
	}
	if dec.More() {
		return errors.New("trailing data")
	}
	return nil
}

// transportCode names a read that got no usable response. The answer is not known, so the caller never reads it as "does not exist" (INV-19).
func transportCode(ctx context.Context, err error) string {
	var ne net.Error
	switch {
	case errors.Is(err, context.DeadlineExceeded) || errors.Is(ctx.Err(), context.DeadlineExceeded) || (errors.As(err, &ne) && ne.Timeout()):
		return "TIMEOUT"
	case errors.Is(err, syscall.ECONNRESET) || errors.Is(err, io.ErrUnexpectedEOF):
		return "CONNECTION_RESET"
	default:
		return "NO_RESPONSE"
	}
}

func errCode(raw []byte) (string, *wireError) {
	var e wireError
	if json.Unmarshal(raw, &e) != nil || !codePattern.MatchString(e.Error.Code) {
		return "", nil
	}
	return e.Error.Code, &e
}

func rawCode(status int, code string) string {
	if code == "" {
		return strconv.Itoa(status)
	}
	return strconv.Itoa(status) + ":" + code
}

func retryAfter(h http.Header) time.Duration {
	if n, err := strconv.Atoi(strings.TrimSpace(h.Get("Retry-After"))); err == nil && n >= 0 && n < 3600 {
		return time.Duration(n) * time.Second
	}
	return 0
}

// readStatusError maps a non-200 read to its failure. A nil result means 200.
func readStatusError(status int, h http.Header, raw []byte) *adapters.ReadError {
	e := readStatusErrorCore(status, h, raw)
	if e != nil {
		e.RawHash = hashOf(raw) // the bytes received, so the Evidence Layer can hash an error read
	}
	return e
}

// hashOf is "sha256:" and the hex SHA-256 of the bytes.
func hashOf(raw []byte) string {
	sum := sha256.Sum256(raw)
	return "sha256:" + hex.EncodeToString(sum[:])
}

func readStatusErrorCore(status int, h http.Header, raw []byte) *adapters.ReadError {
	code, _ := errCode(raw)
	rc := rawCode(status, code)
	switch {
	case status == http.StatusOK:
		return nil
	case status == http.StatusNotFound:
		return &adapters.ReadError{Failure: adapters.ReadNotFound, RawCode: rc}
	case status == http.StatusBadRequest:
		return &adapters.ReadError{Failure: adapters.ReadInvalid, RawCode: rc}
	case status == http.StatusUnauthorized || status == http.StatusForbidden:
		return &adapters.ReadError{Failure: adapters.ReadUnauthorized, RawCode: rc}
	case status == http.StatusTooManyRequests:
		return &adapters.ReadError{Failure: adapters.ReadUnavailable, RawCode: rc, RetryAfter: retryAfter(h)}
	case status >= 500 && status <= 599:
		return &adapters.ReadError{Failure: adapters.ReadUnavailable, RawCode: rc}
	}
	return &adapters.ReadError{Failure: adapters.ReadMalformed, RawCode: rc}
}
