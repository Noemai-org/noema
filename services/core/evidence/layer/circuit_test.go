package layer_test

// CAP-01 part 4 (A1548; REQ-CAP-003; EC-E08; AGENT-07): a read its circuit refused is CIRCUIT_OPEN, which is UNAVAILABLE evidence with no bytes, and what a read says about the source is
// decided in one place. SYNTHETIC.

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/adapters"
	"github.com/Noemai-org/noema/services/core/evidence/layer"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
)

func TestARefusedReadIsCircuitOpenAndUnavailableWithNoBytes(t *testing.T) {
	err := fmt.Errorf("portread: %w", layer.ErrCircuitOpen)
	if got := layer.ClassifyError(err); got != layer.ReadCircuitOpen {
		t.Fatalf("class %s; want CIRCUIT_OPEN", got)
	}
	now := time.Date(2026, 12, 19, 9, 0, 0, 0, time.UTC) // SYNTHETIC
	read := layer.Read{Class: layer.ClassifyError(err), ReadAt: now}
	if got := layer.AssignStatus(read, layer.Source{Authority: layer.AuthAuthoritative, SourceLimit: time.Minute}, now); got != contracts.EnumsV1FactStatusUNAVAILABLE {
		t.Fatalf("status %s; want UNAVAILABLE", got)
	}
	if raw, none := layer.BodyOf(err); raw != "" || !none {
		t.Fatalf("body %q, no bytes %v; want none received", raw, none)
	}
}

func TestWhatAReadSaysAboutItsSource(t *testing.T) {
	re := func(f adapters.ReadFailure, code string) error { return &adapters.ReadError{Failure: f, RawCode: code} }
	for name, c := range map[string]struct {
		err         error
		unavailable bool
		want        layer.Health
	}{
		"an answer":                        {nil, false, layer.Healthy},
		"an answer that says unavailable":  {nil, true, layer.Unhealthy},
		"a timeout (A1548)":                {re(adapters.ReadUnavailable, "TIMEOUT"), false, layer.Unhealthy},
		"a deadline inside the call":       {context.DeadlineExceeded, false, layer.Unhealthy},
		"a 5xx":                            {re(adapters.ReadUnavailable, "503:UNAVAILABLE"), false, layer.Unhealthy},
		"a 429":                            {re(adapters.ReadUnavailable, "429:TOO_MANY"), false, layer.Unhealthy},
		"an answer it could not read":      {re(adapters.ReadMalformed, "FIN:schema"), false, layer.Unhealthy},
		"an error nobody foresaw":          {errors.New("synthetic: surprise"), false, layer.Unhealthy},
		"a record not found":               {re(adapters.ReadNotFound, "404:NOT_FOUND"), false, layer.Healthy},
		"a refused credential":             {re(adapters.ReadUnauthorized, "403:FORBIDDEN"), false, layer.Healthy},
		"our own invalid request":          {re(adapters.ReadInvalid, "FIN:SCOPE_INCOMPLETE"), false, layer.HealthNotCounted},
		"a read its circuit never allowed": {fmt.Errorf("x: %w", layer.ErrCircuitOpen), false, layer.HealthNotCounted},
	} {
		if got := layer.HealthOf(c.err, c.unavailable); got != c.want {
			t.Errorf("%s: health %d; want %d", name, got, c.want)
		}
	}
}
