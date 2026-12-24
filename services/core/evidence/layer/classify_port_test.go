package layer_test

// EVD-07 slice 1 (A1766, A1800; REQ-CTX-002; INV-19): ClassifyError reads the generic port's closed failure set. A connector that returns the port's own ReadError classifies on its failure,
// never on its raw code; a failure outside the set is MALFORMED (UNKNOWN), never KNOWN. The adapter errors of main classify exactly as before (classify_test.go, unchanged).

import (
	"fmt"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/evidence/layer"
	"github.com/Noemai-org/noema/services/core/platform/sourceread"
)

func TestClassifyErrorMapsEveryPortFailure(t *testing.T) {
	h := "sha256:" + "cd"
	cases := map[string]struct {
		err  *sourceread.ReadError
		want layer.ReadClass
	}{
		"a timeout":                        {&sourceread.ReadError{Failure: sourceread.FailureTimeout}, layer.ReadTimeout},
		"rate-limited":                     {&sourceread.ReadError{Failure: sourceread.FailureRateLimited, RetryAfter: time.Second}, layer.ReadRateLimited},
		"unavailable":                      {&sourceread.ReadError{Failure: sourceread.FailureUnavailable, RawHash: h}, layer.ReadServerError},
		"unavailable with a TIMEOUT code":  {&sourceread.ReadError{Failure: sourceread.FailureUnavailable, RawCode: "TIMEOUT"}, layer.ReadServerError},
		"unavailable with a 429 code":      {&sourceread.ReadError{Failure: sourceread.FailureUnavailable, RawCode: "429"}, layer.ReadServerError},
		"unavailable with a Retry-After":   {&sourceread.ReadError{Failure: sourceread.FailureUnavailable, RetryAfter: time.Second}, layer.ReadServerError},
		"not found":                        {&sourceread.ReadError{Failure: sourceread.FailureNotFound, RawHash: h}, layer.ReadNotFound},
		"an invalid query":                 {&sourceread.ReadError{Failure: sourceread.FailureInvalid}, layer.ReadMalformed},
		"a refused credential":             {&sourceread.ReadError{Failure: sourceread.FailureUnauthorized}, layer.ReadOutOfScope},
		"malformed bytes":                  {&sourceread.ReadError{Failure: sourceread.FailureMalformed, RawHash: h}, layer.ReadMalformed},
		"a failure outside the closed set": {&sourceread.ReadError{Failure: "SOMETHING_NEW"}, layer.ReadMalformed},
		"an empty failure":                 {&sourceread.ReadError{}, layer.ReadMalformed},
	}
	for name, c := range cases {
		for how, err := range map[string]error{"bare": c.err, "wrapped": fmt.Errorf("read: %w", c.err)} {
			if got := layer.ClassifyError(err); got != c.want {
				t.Errorf("%s (%s): class = %s, want %s", name, how, got, c.want)
			}
			hash, noBytes := layer.BodyOf(err)
			if hash != c.err.RawHash || noBytes != (c.err.RawHash == "") {
				t.Errorf("%s (%s): BodyOf = (%q, %v)", name, how, hash, noBytes)
			}
		}
	}
	var typedNil *sourceread.ReadError
	if got := layer.ClassifyError(typedNil); got != layer.ReadMalformed {
		t.Errorf("a typed nil port error: class = %s, want MALFORMED", got)
	}
	if hash, noBytes := layer.BodyOf(typedNil); hash != "" || !noBytes {
		t.Errorf("a typed nil port error: BodyOf = (%q, %v)", hash, noBytes)
	}
}
