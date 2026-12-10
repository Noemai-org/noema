package inputgateway_test

// A1103/A1104: a 503 from POST /v1/conversations leaves one redacted structured log line naming which branch refused (the Record or the turn start) and the correlation ID, and
// never the body. Before this the error was discarded and the stack's log said nothing. No database. SYNTHETIC.

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/inputgateway"
)

type okRecorder struct{}

func (okRecorder) Received(context.Context, inputgateway.Identity, string, inputgateway.Received) (inputgateway.Ref, error) {
	return inputgateway.Ref{EventID: "ev_1", Seq: 1}, nil
}
func (okRecorder) Deduplicated(context.Context, inputgateway.Identity, string, string, inputgateway.Ref) error {
	return nil
}
func (okRecorder) Reused(context.Context, inputgateway.Identity, string, string, string, inputgateway.Ref) error {
	return nil
}

type absentIndex struct{}

func (absentIndex) Find(context.Context, inputgateway.Identity, string) (inputgateway.Prior, bool, error) {
	return inputgateway.Prior{}, false, nil
}

type fixedIDs struct{}

func (fixedIDs) ID(prefix string) (string, error) { return prefix + "_01SYNTHETICID", nil }

const logBody = `{"request_id":"6f1d2c3a-4b5e-4f60-8a7b-9c0d1e2f3a4b","channel":"text","text":"SECRET-WORDS-8841"}`

func refusedWith(t *testing.T, idx inputgateway.Index, start func(context.Context, inputgateway.Turn) error) (status int, logged string) {
	t.Helper()
	var buf bytes.Buffer
	g, err := inputgateway.New(inputgateway.Config{Recorder: okRecorder{}, Index: idx, IDs: fixedIDs{}, MaxBody: 512, HashKey: hashKey(), Start: start,
		Logger: slog.New(slog.NewJSONHandler(&buf, nil))})
	if err != nil {
		t.Fatal(err)
	}
	h := underMiddleware(g.Handler(func(*http.Request) (inputgateway.Identity, bool) {
		return inputgateway.Identity{TenantID: "ten_aa", PrincipalID: "usr_88213", PrincipalKind: "customer", SessionID: "ses_7a1b"}, true
	}), "corr_REQ0001")
	rec := serve(h, http.MethodPost, logBody)
	return rec.Code, buf.String()
}

func TestAnUnavailableRecordIsLoggedWithItsKindAndCorrelationAndNoBody(t *testing.T) { // REQ-INP-002; EC-E16; A1103
	status, logged := refusedWith(t, neverIndex{}, func(context.Context, inputgateway.Turn) error { return nil })
	if status != http.StatusServiceUnavailable {
		t.Fatalf("status %d, want 503", status)
	}
	for _, want := range []string{`"kind":"record"`, `"correlation_id":"corr_REQ0001"`} {
		if !strings.Contains(logged, want) {
			t.Errorf("the log %q lacks %s", logged, want)
		}
	}
	if strings.Contains(logged, "SECRET-WORDS-8841") || strings.Contains(logged, "6f1d2c3a") {
		t.Errorf("the log carries the body: %q", logged)
	}
}

func TestAFailedTurnStartIsLoggedWithItsKindAndCorrelationAndNoBody(t *testing.T) { // REQ-INP-002; A1103
	status, logged := refusedWith(t, absentIndex{}, func(context.Context, inputgateway.Turn) error { return errors.New("synthetic: the store refused") })
	if status != http.StatusServiceUnavailable {
		t.Fatalf("status %d, want 503", status)
	}
	for _, want := range []string{`"kind":"start"`, `"correlation_id":"corr_REQ0001"`, "synthetic: the store refused"} {
		if !strings.Contains(logged, want) {
			t.Errorf("the log %q lacks %s", logged, want)
		}
	}
	if strings.Contains(logged, "SECRET-WORDS-8841") {
		t.Errorf("the log carries the body: %q", logged)
	}
}
