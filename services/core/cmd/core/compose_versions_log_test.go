package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/evidence/effectsource"
)

// gw1-run-17: the evidence read marked a payload incomplete when the target's version token could not be read, and nothing said why. The refusal is logged once, by a fixed word and never the error's
// text or the subject (A1310, AGENT-13; REQ-RES-001).
func TestARefusedVersionTokenIsLoggedByAFixedWordAndNeverByItsText(t *testing.T) {
	for _, tc := range []struct {
		tok  string
		err  error
		want string
	}{
		{"", fmt.Errorf("read: %w", effectsource.ErrNoVersion), `"class":"NO_VERSION"`},
		{"", fmt.Errorf("x: %w", context.DeadlineExceeded), `"class":"DEADLINE"`},
		{"", errors.New("secret 1234567890"), `"class":"OTHER"`},
		{"a\x00b", nil, `"class":"BAD_TOKEN"`},
	} {
		var buf bytes.Buffer
		versionRefusalLogger(slog.New(slog.NewJSONHandler(&buf, nil)))("ten_alpha", tc.tok, tc.err)
		if !strings.Contains(buf.String(), tc.want) {
			t.Fatalf("log %q lacks %q", buf.String(), tc.want)
		}
		if strings.Contains(buf.String(), "secret") || strings.Contains(buf.String(), "1234567890") {
			t.Fatalf("a message reached the log: %q", buf.String())
		}
	}
	var buf bytes.Buffer
	versionRefusalLogger(slog.New(slog.NewJSONHandler(&buf, nil)))("ten_alpha", "v7", nil)
	if buf.Len() != 0 {
		t.Fatalf("a good token logs nothing: %q", buf.String())
	}
}
