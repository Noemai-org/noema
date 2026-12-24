package main

// CAP-01 (REQ-CAP-003, AGENT-16; the review of noema#1548): a process that builds no circuit says so once at start-up, and says why; one that builds them says nothing. SYNTHETIC.

import (
	"bytes"
	"context"
	"log/slog"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trustpack"
)

func circuitLines(t *testing.T, buf *bytes.Buffer) []string {
	t.Helper()
	var out []string
	for _, l := range strings.Split(buf.String(), "\n") {
		if strings.Contains(l, "no circuit guards") {
			out = append(out, l)
		}
	}
	return out
}

func TestCAP01TheWritePathSaysAtStartUpThatNoCircuitGuardsItsWritesAndWhy(t *testing.T) {
	var buf bytes.Buffer
	in := wpEnv(wpIn(t, "ten_aa")) // the pack is served without its limits files
	in.Log = slog.New(slog.NewTextHandler(&buf, nil))
	if _, err := buildWritePath(context.Background(), in); err != nil {
		t.Fatal(err)
	}
	if got := circuitLines(t, &buf); len(got) != 1 || !strings.Contains(got[0], "side=writes") || !strings.Contains(got[0], "part=execution_limits_file") {
		t.Errorf("start-up lines %q; want one that names the writes and the missing execution-limits file", got)
	}

	buf.Reset()
	p := capPack(t)
	in.Pack = func(Env) (*trustpack.Pack, error) { return p, nil }
	if _, err := buildWritePath(context.Background(), in); err != nil {
		t.Fatal(err)
	}
	if got := circuitLines(t, &buf); len(got) != 0 {
		t.Errorf("start-up lines %q; want none: every capability of the pack has its limits", got)
	}
}

func TestCAP01EachReasonForNoCircuitIsNamed(t *testing.T) {
	full := capPack(t)
	bare, err := wpPack(t)(Env{})
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name  string
		packs []*trustpack.Pack
		l     *circuitLimits
		want  []string
	}{
		{"no pack is served", nil, nil, []string{"part=served_pack"}},
		{"no limits file", []*trustpack.Pack{bare}, nil, []string{"part=execution_limits_file"}},
		{"a pack with no descriptor at v3", []*trustpack.Pack{{}}, nil, []string{"part=descriptor_limits"}},
		{"one of two packs has no descriptor at v3", []*trustpack.Pack{full, {}}, capLimits(t), []string{"part=descriptor_limits"}},
		{"every capability has limits", []*trustpack.Pack{full}, capLimits(t), nil},
	} {
		var buf bytes.Buffer
		reportCircuitLimits(slog.New(slog.NewTextHandler(&buf, nil)), circuitSideReads, c.packs, c.l)
		got := circuitLines(t, &buf)
		if len(got) != len(c.want) {
			t.Errorf("%s: lines %q; want %v", c.name, got, c.want)
			continue
		}
		for i := range got {
			if !strings.Contains(got[i], c.want[i]) || !strings.Contains(got[i], "side=reads") || !strings.Contains(got[i], "level=WARN") {
				t.Errorf("%s: line %q; want a warning of the reads naming %s", c.name, got[i], c.want[i])
			}
		}
	}
	reportCircuitLimits(nil, circuitSideReads, nil, nil) // a nil logger says nothing and does not panic
}
