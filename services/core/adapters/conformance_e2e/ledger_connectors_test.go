package conformance_e2e

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Noemai-org/noema/services/core/adapters/native"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/connectorsdk"
	"github.com/Noemai-org/noema/services/core/platform/connectorsdk/conformance"
)

// defaultTimeout is the deadline of a connector the harness builds with no Timeout given.
const defaultTimeout = 20 * time.Second

// ConnectorWith implements conformance.Harness: another instance of the connector under test, wired through the proxy.
func (h *ledgerHarness) ConnectorWith(ctx context.Context, o conformance.Options) (conformance.Connector, error) {
	timeout := o.Timeout
	if timeout <= 0 {
		timeout = defaultTimeout
	}
	var c conformance.Connector
	var err error
	switch h.cfg.Kind {
	case ledgerKindEngine:
		c, err = h.engine(ctx, timeout)
	default:
		c, err = h.native(timeout)
	}
	if err != nil {
		return nil, err
	}
	if h.cfg.Wrap != nil {
		c = h.cfg.Wrap(c, ledgerWire{BaseURL: h.proxy.URL(), ReadToken: readToken, WriteToken: writeToken, Tenant: ledgerTenant, Timeout: timeout})
	}
	return c, nil
}

func (h *ledgerHarness) native(timeout time.Duration) (conformance.Connector, error) {
	read, write := filepath.Join(h.cfg.WorkDir, "read"), filepath.Join(h.cfg.WorkDir, "write")
	t := native.Target{BaseURL: h.proxy.URL(), ReadTokenFile: read, WriteTokenFile: write, HTTP: &http.Client{Timeout: timeout}}
	// The synthetic pack's binding (adapters/gwsyn/binding.json) binds a second kind to a second target (the customer service), which this run does not start. The same binding data, cut
	// down to the kind of the ledger, goes to the same native connector: only data is removed, no code is changed.
	raw, err := os.ReadFile(filepath.Join(h.cfg.Repo, "services", "core", "adapters", "gwsyn", "binding.json"))
	if err != nil {
		return nil, err
	}
	b, err := native.ParseBinding(raw)
	if err != nil {
		return nil, err
	}
	for kind, target := range b.Kinds {
		if target != "ledger" {
			delete(b.Kinds, kind)
		}
	}
	for id, c := range b.Commands {
		if _, ok := b.Kinds[c.Kind]; !ok {
			delete(b.Commands, id)
		}
	}
	for id, e := range b.Entities {
		if _, ok := b.Kinds[e.Kind]; !ok {
			delete(b.Entities, id)
		}
	}
	return native.New(ledgerTenant, b, map[string]native.Target{"ledger": t})
}

// engine is the engine of adapters/connectorsdk over the ledger's own contract-native routes. It shows what an author writes: a Target, a Plan for the command and a description.
func (h *ledgerHarness) engine(ctx context.Context, timeout time.Duration) (conformance.Connector, error) {
	tg := &engineTarget{base: h.proxy.URL(), http: &http.Client{Timeout: timeout, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}, workDir: h.cfg.WorkDir}
	d, err := tg.describe(ctx)
	if err != nil {
		return nil, err
	}
	e, err := connectorsdk.New(connectorsdk.Config{Tenant: ledgerTenant, Expect: connectorsdk.Identity{System: "mock_ledger", Tenant: ledgerTenant}, Description: d, Clock: clock.System{},
		Commands: map[string]connectorsdk.Command{ledgerCommand: {Plan: plan}}}, tg)
	if err != nil {
		return nil, err
	}
	if err := e.Bind(ctx); err != nil {
		return nil, err
	}
	h.mu.Lock()
	h.engines = append(h.engines, e)
	h.mu.Unlock()
	return e, nil
}

// plan is the engine's Plan for the command: the parameters of the pack command and the target's names for them. A parameter it does not name is refused, never dropped (A886).
func plan(req contracts.ActionConnectorV1ApplyRequest) (map[string]json.RawMessage, string) {
	out := map[string]json.RawMessage{}
	for name, raw := range req.Params {
		switch name {
		case "original_ref":
			var id string
			if json.Unmarshal(raw, &id) != nil || (id != strings.TrimPrefix(string(req.SubjectRef), subjectKind+":") && id != string(req.SubjectRef)) {
				return nil, "SUBJECT_MISMATCH"
			}
			out["subject"] = json.RawMessage(fmt.Sprintf("%q", id))
		case "quantity":
			out["amount_minor"] = json.RawMessage(raw)
		default:
			return nil, "INVALID_PARAMS"
		}
	}
	if len(out) != 2 || !strings.HasPrefix(string(req.SubjectRef), subjectKind+":") {
		return nil, "INVALID_PARAMS"
	}
	return out, ""
}

type engineTarget struct {
	base    string
	http    *http.Client
	workDir string
}

func (t *engineTarget) token(name string) (string, error) {
	raw, err := os.ReadFile(filepath.Join(t.workDir, name))
	if err != nil {
		return "", fmt.Errorf("%w: a credential file cannot be read", connectorsdk.ErrNotSent)
	}
	return strings.TrimSpace(string(raw)), nil
}

func (t *engineTarget) call(ctx context.Context, method, path, cred string, body []byte) (int, []byte, error) {
	token, err := t.token(cred)
	if err != nil {
		return 0, nil, err
	}
	req, err := http.NewRequestWithContext(ctx, method, t.base+path, strings.NewReader(string(body)))
	if err != nil {
		return 0, nil, fmt.Errorf("%w: the request cannot be built", connectorsdk.ErrNotSent)
	}
	req.Header.Set("Authorization", "Bearer "+token)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if method != http.MethodGet {
		connectorsdk.NoReplay(req) // one apply is one write on the wire: the transport must not resend it on a lost connection (AGENT-08)
	}
	res, err := t.http.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	return res.StatusCode, raw, err
}

func (t *engineTarget) describe(ctx context.Context) (contracts.ActionConnectorV1DescribeResponse, error) {
	code, raw, err := t.call(ctx, http.MethodGet, "/v1/describe", "read", nil)
	var d contracts.ActionConnectorV1DescribeResponse
	if err != nil || code != http.StatusOK || json.Unmarshal(raw, &d) != nil {
		return d, errors.New("the target did not describe itself")
	}
	for _, c := range d.Commands {
		if c.Command == targetCommand(ledgerCommand) {
			c.Command = ledgerCommand
			d.Commands = []contracts.ActionConnectorV1DescribeResponseCommandsItem{c}
			return d, nil
		}
	}
	return d, errors.New("the target does not describe the command")
}

// targetCommand is the target's name of the pack command (adapters/gwsyn/binding.json).
func targetCommand(string) string { return "fin.cap.reverse_failed_debit" }

func (t *engineTarget) Identity(ctx context.Context) (connectorsdk.Identity, error) {
	code, _, err := t.call(ctx, http.MethodGet, "/v1/describe", "read", nil)
	if err != nil || code != http.StatusOK {
		return connectorsdk.Identity{}, connectorsdk.ErrNotAuthenticated
	}
	return connectorsdk.Identity{System: "mock_ledger", Tenant: ledgerTenant}, nil
}

func (t *engineTarget) Read(ctx context.Context, subject string) (connectorsdk.Snapshot, error) {
	q := url.Values{"tenant_id": {ledgerTenant}}
	code, raw, err := t.call(ctx, http.MethodGet, "/v1/records/"+url.PathEscape(subject)+"?"+q.Encode(), "read", nil)
	if err == nil && (code == http.StatusUnauthorized || code == http.StatusForbidden) {
		return connectorsdk.Snapshot{}, connectorsdk.ErrNotAuthenticated
	}
	var r contracts.ActionConnectorV1ReadStateResponse
	if err != nil || code != http.StatusOK || json.Unmarshal(raw, &r) != nil {
		return connectorsdk.Snapshot{}, errors.New("the record could not be read")
	}
	snap := connectorsdk.Snapshot{Version: r.VersionToken, State: map[string]json.RawMessage{}}
	for k, v := range r.State {
		snap.State[k] = json.RawMessage(v)
	}
	for _, c := range r.Corrections {
		q := url.Values{"tenant_id": {ledgerTenant}, "subject_ref": {subject}}
		code, raw, err := t.call(ctx, http.MethodGet, "/v1/effects/"+url.PathEscape(string(c.IdempotencyKey))+"?"+q.Encode(), "read", nil)
		if err != nil || code != http.StatusOK {
			return connectorsdk.Snapshot{}, errors.New("an effect of the record could not be read")
		}
		if f := connectorsdk.ClassifyFind(contracts.ActionConnectorV1FindEffectResponse(raw)); f.Kind == connectorsdk.FindFound {
			f.Effect.Command = ledgerCommand // the target names the command as it knows it; the connector speaks the pack's name
			snap.Effects = append(snap.Effects, connectorsdk.Observed{Key: string(c.IdempotencyKey), Effect: f.Effect})
		}
	}
	return snap, nil
}

func (t *engineTarget) Write(ctx context.Context, w connectorsdk.Write) connectorsdk.Wire {
	body, _ := json.Marshal(map[string]any{"schema_version": "1.0", "operation": "apply", "kind": "request", "tenant_id": ledgerTenant, "subject_ref": w.Subject, "command": targetCommand(w.Command),
		"idempotency_key": w.Key, "expected_version": w.ExpectedVersion, "slot_key": w.SlotKey, "params": w.Params})
	code, raw, err := t.call(ctx, http.MethodPost, "/v1/apply", "write", body)
	if err != nil {
		return connectorsdk.Wire{Err: err}
	}
	// A 2xx whose body is not an answer of the contract is not usable: the engine reads the record, never the body.
	return connectorsdk.Wire{Status: code, BodyUnusable: code/100 == 2 && !connectorsdk.Readable(contracts.ActionConnectorV1ApplyResponse(raw))}
}

// Absent is the engine's proof of absence (connectorsdk.AbsenceProver): the target's own find_effect answers ABSENT_AUTHORITATIVE only once the in-flight horizon has passed on its clock and
// while its status read is read-your-writes (its describe says so), so the engine repeats that answer and invents none.
func (t *engineTarget) Absent(ctx context.Context, subject, key string) (time.Time, bool) {
	q := url.Values{"tenant_id": {ledgerTenant}, "subject_ref": {subject}}
	code, raw, err := t.call(ctx, http.MethodGet, "/v1/effects/"+url.PathEscape(key)+"?"+q.Encode(), "read", nil)
	if err != nil || code != http.StatusOK {
		return time.Time{}, false
	}
	f := connectorsdk.ClassifyFind(contracts.ActionConnectorV1FindEffectResponse(raw))
	return f.AsOf, f.Kind == connectorsdk.FindAbsent
}
