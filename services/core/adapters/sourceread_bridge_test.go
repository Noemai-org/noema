package adapters_test

// EVD-07 slice 1 (A1766, A1800; REQ-CTX-002; INV-19, AGENT-13): the bridge from the connector layer's ReadError to the generic port's. It carries the mapping evidence/layer.ClassifyError
// made on main before this slice, so every adapter failure classifies as it did; the raw code, the Retry-After and the body hash pass through, and a typed nil carries no failure.

import (
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/adapters"
	"github.com/Noemai-org/noema/services/core/platform/sourceread"
)

func TestEveryAdapterFailureBridgesToThePortsClosedSet(t *testing.T) {
	h := "sha256:" + "ab"
	cases := map[string]struct {
		in   adapters.ReadError
		want sourceread.ReadFailure
	}{
		"a timeout":                       {adapters.ReadError{Failure: adapters.ReadUnavailable, RawCode: "TIMEOUT"}, sourceread.FailureTimeout},
		"a timeout with a detail":         {adapters.ReadError{Failure: adapters.ReadUnavailable, RawCode: "TIMEOUT:READ"}, sourceread.FailureTimeout},
		"a timeout with a Retry-After":    {adapters.ReadError{Failure: adapters.ReadUnavailable, RawCode: "TIMEOUT", RetryAfter: time.Second}, sourceread.FailureTimeout},
		"a 429":                           {adapters.ReadError{Failure: adapters.ReadUnavailable, RawCode: "429", RetryAfter: 2 * time.Second}, sourceread.FailureRateLimited},
		"a 429 without Retry-After":       {adapters.ReadError{Failure: adapters.ReadUnavailable, RawCode: "429"}, sourceread.FailureRateLimited},
		"a 503 with a Retry-After":        {adapters.ReadError{Failure: adapters.ReadUnavailable, RawCode: "503", RetryAfter: time.Second}, sourceread.FailureRateLimited},
		"a 503":                           {adapters.ReadError{Failure: adapters.ReadUnavailable, RawCode: "503", RawHash: h}, sourceread.FailureUnavailable},
		"a reset":                         {adapters.ReadError{Failure: adapters.ReadUnavailable, RawCode: "CONNECTION_RESET"}, sourceread.FailureUnavailable},
		"a code that only contains 429":   {adapters.ReadError{Failure: adapters.ReadUnavailable, RawCode: "500:429"}, sourceread.FailureUnavailable},
		"not found":                       {adapters.ReadError{Failure: adapters.ReadNotFound, RawCode: "404", RawHash: h}, sourceread.FailureNotFound},
		"an invalid query":                {adapters.ReadError{Failure: adapters.ReadInvalid, RawCode: "400"}, sourceread.FailureInvalid},
		"a refused credential":            {adapters.ReadError{Failure: adapters.ReadUnauthorized, RawCode: "403"}, sourceread.FailureUnauthorized},
		"malformed bytes":                 {adapters.ReadError{Failure: adapters.ReadMalformed, RawCode: "200", RawHash: h}, sourceread.FailureMalformed},
		"a failure nobody defined":        {adapters.ReadError{Failure: "SOMETHING_NEW", RawCode: "?"}, sourceread.FailureMalformed},
		"a not-found with a TIMEOUT code": {adapters.ReadError{Failure: adapters.ReadNotFound, RawCode: "TIMEOUT"}, sourceread.FailureNotFound},
	}
	for name, c := range cases {
		in := c.in
		got := in.PortError()
		if got == nil || got.Failure != c.want || got.RawCode != in.RawCode || got.RetryAfter != in.RetryAfter || got.RawHash != in.RawHash {
			t.Errorf("%s: PortError = %+v, want failure %s and the raw code, Retry-After and hash unchanged", name, got, c.want)
			continue
		}
		if !got.Failure.Known() {
			t.Errorf("%s: %s is outside the closed set", name, got.Failure)
		}
		// The core finds it through any wrapping, without importing this package.
		if re := sourceread.ErrorOf(fmt.Errorf("read: %w", &in)); re == nil || *re != *got {
			t.Errorf("%s: ErrorOf through a wrap = %+v, want %+v", name, re, got)
		}
	}
}

func TestATypedNilAdapterErrorCarriesNoFailure(t *testing.T) { // INV-19: a bug in a connector is never a reading, and never a panic
	var typedNil *adapters.ReadError
	if typedNil.PortError() != nil {
		t.Error("a typed nil answers a failure")
	}
	var err error = typedNil
	for name, e := range map[string]error{"a typed nil": err, "a wrapped typed nil": fmt.Errorf("read: %w", err), "a joined typed nil": errors.Join(errors.New("x"), err)} {
		if re := sourceread.ErrorOf(e); re != nil {
			t.Errorf("%s: ErrorOf = %+v, want nil", name, re)
		}
	}
}
