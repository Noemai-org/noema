package handoffconn_test

// EXE-18 (A1870, INV-14): a third kind of destination, registered here and nowhere else. No file of the core and no adapter knows it, and it passes the same table. SYNTHETIC: an in-memory notebook.

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/execution/handoffconn"
	"github.com/Noemai-org/noema/services/core/execution/handoffconn/handofftest"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/connectorsdk"
)

var start = time.Date(2026, 12, 24, 9, 0, 0, 0, time.UTC)

type line struct{ subject, key, digest string }

// notebook is the target: it outlives the connectors that write in it.
type notebook struct {
	mu           sync.Mutex
	lines        []line
	writes       []string
	lose, vanish string
}

func (n *notebook) LoseReply(h string) error { n.lose = h; return nil }
func (n *notebook) Vanish(h string) error    { n.vanish = h; return nil }
func (n *notebook) Kind() string             { return "notebook" }
func (n *notebook) Config() json.RawMessage  { return json.RawMessage(`{"page":"one"}`) }
func (n *notebook) Clock() clock.Clock       { return clock.NewManual(start) }
func (n *notebook) TimeoutMS() int64         { return 5000 }

func (n *notebook) Deliveries(h string) (int, error) {
	n.mu.Lock()
	defer n.mu.Unlock()
	return strings.Count(strings.Join(n.writes, " "), h), nil
}

func (n *notebook) Arrived(h string) (int, error) {
	n.mu.Lock()
	defer n.mu.Unlock()
	c := 0
	for _, l := range n.lines {
		if strings.HasSuffix(l.subject, h) {
			c++
		}
	}
	return c, nil
}

func (n *notebook) Builders() map[string]handoffconn.Builder {
	return map[string]handoffconn.Builder{"notebook": func(cfg json.RawMessage, tenant contracts.CommonV1TenantId, clk clock.Clock) (connectorsdk.Connector, error) {
		if string(cfg) != `{"page":"one"}` {
			return nil, errors.New("SYNTHETIC-value in an error")
		}
		plan := func(req contracts.ActionConnectorV1ApplyRequest) (map[string]json.RawMessage, string) { return nil, "" }
		return connectorsdk.New(connectorsdk.Config{Tenant: tenant, Expect: connectorsdk.Identity{System: "notebook", Tenant: "one"}, Clock: clk,
			Commands: map[string]connectorsdk.Command{"deliver_handoff": {Plan: plan}}, Description: contracts.ActionConnectorV1DescribeResponse{SchemaVersion: "1.0", Operation: "describe", Kind: "response",
				Commands:               []contracts.ActionConnectorV1DescribeResponseCommandsItem{{Command: "deliver_handoff", DedupScope: "NONE", PerOriginalRule: "NONE"}},
				InFlightHorizonSeconds: 1, StatusRead: contracts.ActionConnectorV1DescribeResponseStatusRead{Consistency: "READ_YOUR_WRITES"},
				OtherWriters: []contracts.ActionConnectorV1DescribeResponseOtherWritersItem{}, Finality: []contracts.ActionConnectorV1DescribeResponseFinalityItem{{State: "WRITTEN", Finality: "REVOCABLE"}},
				TimeSemantics: contracts.ActionConnectorV1DescribeResponseTimeSemantics{Zone: "Etc/UTC", Clock: "SYNTHETIC"}}}, &pen{n: n, sent: map[string]string{}})
	}}
}

// pen is one process's connector to the notebook.
type pen struct {
	n    *notebook
	sent map[string]string
}

func (p *pen) Identity(context.Context) (connectorsdk.Identity, error) {
	return connectorsdk.Identity{System: "notebook", Tenant: "one"}, nil
}

func (p *pen) Read(_ context.Context, subject string) (connectorsdk.Snapshot, error) {
	p.n.mu.Lock()
	defer p.n.mu.Unlock()
	s := connectorsdk.Snapshot{Version: "empty"}
	for _, l := range p.n.lines {
		if l.subject == subject {
			s.Version = "written"
			s.Effects = append(s.Effects, connectorsdk.Observed{Key: l.key, PayloadDigest: l.digest, Effect: contracts.ActionConnectorV1Effect{EffectRef: "line-1", Command: "deliver_handoff", AppliedAt: "2026-12-24T09:00:00Z"}})
		}
	}
	return s, nil
}

func (p *pen) Write(_ context.Context, w connectorsdk.Write) connectorsdk.Wire {
	p.n.mu.Lock()
	defer p.n.mu.Unlock()
	switch before, again := p.sent[w.Subject]; {
	case w.ExpectedVersion != "empty" || (again && before != w.Key):
		return connectorsdk.Wire{Err: connectorsdk.ErrNotSent}
	case again:
		return connectorsdk.Wire{Err: errors.New("still in flight")}
	}
	p.sent[w.Subject] = w.Key
	p.n.writes = append(p.n.writes, w.Subject)
	if p.n.vanish != "" && strings.HasSuffix(w.Subject, p.n.vanish) {
		return connectorsdk.Wire{Status: 200}
	}
	p.n.lines = append(p.n.lines, line{w.Subject, w.Key, w.Digest})
	if p.n.lose != "" && strings.HasSuffix(w.Subject, p.n.lose) {
		return connectorsdk.Wire{Err: errors.New("the reply was lost")}
	}
	return connectorsdk.Wire{Status: 200}
}

func TestAThirdKindOfConnectorPassesTheTableWithNoChangeToTheCoreOrTheAdapters(t *testing.T) {
	handofftest.Run(t, func(*testing.T) handofftest.Target { return &notebook{} })
}
