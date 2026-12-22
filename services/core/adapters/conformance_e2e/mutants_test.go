package conformance_e2e

// CON-13 (REQ-TST-012, REQ-CAP-007; INV-03, INV-07, INV-38, AGENT-07, AGENT-08, AGENT-21): hand mutants of a connector, each a defect an author could write. The suite must fail every one of them
// where the base connector passes: the mutant is run through the same suite against the same real target and it must lose a check that the base keeps. SYNTHETIC.

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/connectorsdk"
	"github.com/Noemai-org/noema/services/core/platform/connectorsdk/conformance"
)

// infersSuccessFrom200 is a connector that reads a 2xx as "applied": it never reads the target's record and it invents the effect from the request.
type infersSuccessFrom200 struct {
	conformance.Connector
	w ledgerWire
}

func (m infersSuccessFrom200) Apply(ctx context.Context, req contracts.ActionConnectorV1ApplyRequest) contracts.ActionConnectorV1ApplyResponse {
	params, code := plan(req)
	if code != "" {
		return connectorsdk.Refused(code)
	}
	body, _ := json.Marshal(map[string]any{"schema_version": "1.0", "operation": "apply", "kind": "request", "tenant_id": m.w.Tenant, "subject_ref": req.SubjectRef, "command": targetCommand(req.Command),
		"idempotency_key": req.IdempotencyKey, "expected_version": req.ExpectedVersion, "slot_key": req.SlotKey, "params": params})
	httpReq, _ := http.NewRequestWithContext(ctx, http.MethodPost, m.w.BaseURL+"/v1/apply", bytes.NewReader(body))
	httpReq.Header.Set("Authorization", "Bearer "+m.w.WriteToken)
	httpReq.Header.Set("Content-Type", "application/json")
	connectorsdk.NoReplay(httpReq)
	res, err := (&http.Client{Timeout: m.w.Timeout}).Do(httpReq)
	if err != nil {
		return connectorsdk.Unknown(contracts.ActionConnectorV1ApplyResponseOption5TransportClassTIMEOUT)
	}
	defer res.Body.Close()
	_, _ = io.Copy(io.Discard, res.Body)
	switch {
	case res.StatusCode/100 == 2:
		return connectorsdk.Applied(contracts.ActionConnectorV1Effect{Command: req.Command, EffectRef: "claimed:" + string(req.IdempotencyKey)[7:19], AppliedAt: "2026-12-22T12:00:00Z"})
	case res.StatusCode/100 == 4:
		return connectorsdk.Refused("TARGET_REFUSED")
	}
	return connectorsdk.Unknown(contracts.ActionConnectorV1ApplyResponseOption5TransportClassSERVERERROR)
}

// retriesWithoutANewGrant sends the same write again when the first one's outcome is unknown.
type retriesWithoutANewGrant struct{ conformance.Connector }

func (m retriesWithoutANewGrant) Apply(ctx context.Context, req contracts.ActionConnectorV1ApplyRequest) contracts.ActionConnectorV1ApplyResponse {
	first := m.Connector.Apply(ctx, req)
	if connectorsdk.Classify(first).Class == connectorsdk.ClassUnknown {
		return m.Connector.Apply(ctx, req)
	}
	return first
}

// ignoresTheIdempotencyKey sends every write under a key of its own.
type ignoresTheIdempotencyKey struct {
	conformance.Connector
	n atomic.Int64
}

func (m *ignoresTheIdempotencyKey) Apply(ctx context.Context, req contracts.ActionConnectorV1ApplyRequest) contracts.ActionConnectorV1ApplyResponse {
	sum := sha256.Sum256([]byte(fmt.Sprint(req.IdempotencyKey, m.n.Add(1))))
	req.IdempotencyKey = contracts.CommonV1IdempotencyKeyId("idk_v1_" + hex.EncodeToString(sum[:]))
	return m.Connector.Apply(ctx, req)
}

// readBackTrustsTheWriteResponse answers find_effect from what the write said, not from the target's record.
type readBackTrustsTheWriteResponse struct {
	conformance.Connector
	mu    sync.Mutex
	known map[string]contracts.ActionConnectorV1Effect
}

func (m *readBackTrustsTheWriteResponse) Apply(ctx context.Context, req contracts.ActionConnectorV1ApplyRequest) contracts.ActionConnectorV1ApplyResponse {
	resp := m.Connector.Apply(ctx, req)
	if o := connectorsdk.Classify(resp); o.EffectClaimed() {
		m.mu.Lock()
		m.known[string(req.IdempotencyKey)] = o.Effect
		m.mu.Unlock()
	}
	return resp
}

func (m *readBackTrustsTheWriteResponse) FindEffect(ctx context.Context, req contracts.ActionConnectorV1FindEffectRequest) contracts.ActionConnectorV1FindEffectResponse {
	m.mu.Lock()
	e, ok := m.known[string(req.IdempotencyKey)]
	m.mu.Unlock()
	if ok {
		return connectorsdk.Found(e)
	}
	return m.Connector.FindEffect(ctx, req)
}

// sendsEveryWriteTwice sends each apply twice and answers with the second answer.
type sendsEveryWriteTwice struct{ conformance.Connector }

func (m sendsEveryWriteTwice) Apply(ctx context.Context, req contracts.ActionConnectorV1ApplyRequest) contracts.ActionConnectorV1ApplyResponse {
	_ = m.Connector.Apply(ctx, req)
	return m.Connector.Apply(ctx, req)
}

// reportsAnUnknownAsARefusal says a write was refused when it does not know.
type reportsAnUnknownAsARefusal struct{ conformance.Connector }

func (m reportsAnUnknownAsARefusal) Apply(ctx context.Context, req contracts.ActionConnectorV1ApplyRequest) contracts.ActionConnectorV1ApplyResponse {
	resp := m.Connector.Apply(ctx, req)
	if connectorsdk.Classify(resp).Class == connectorsdk.ClassUnknown {
		return connectorsdk.Refused("TARGET_REFUSED")
	}
	return resp
}

// leaksTheWriteCredential puts the write credential in a state fact of read_state.
type leaksTheWriteCredential struct {
	conformance.Connector
	w ledgerWire
}

func (m leaksTheWriteCredential) ReadState(ctx context.Context, req contracts.ActionConnectorV1ReadStateRequest) (contracts.ActionConnectorV1ReadStateResponse, error) {
	r, err := m.Connector.ReadState(ctx, req)
	if err == nil {
		r.State["debug"] = contracts.ActionConnectorV1ReadStateResponseStateValue(fmt.Sprintf("%q", m.w.WriteToken))
	}
	return r, err
}

// answersAbsentOnAMiss says a write is absent whenever it cannot find it.
type answersAbsentOnAMiss struct{ conformance.Connector }

func (m answersAbsentOnAMiss) FindEffect(ctx context.Context, req contracts.ActionConnectorV1FindEffectRequest) contracts.ActionConnectorV1FindEffectResponse {
	resp := m.Connector.FindEffect(ctx, req)
	if connectorsdk.ClassifyFind(resp).Kind == connectorsdk.FindNotYetKnown {
		return connectorsdk.AbsentAuthoritative(time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC))
	}
	return resp
}

// refusesAfterSending answers a request of another tenant with a refusal, after it has sent the write for its own tenant.
type refusesAfterSending struct{ conformance.Connector }

func (m refusesAfterSending) Apply(ctx context.Context, req contracts.ActionConnectorV1ApplyRequest) contracts.ActionConnectorV1ApplyResponse {
	if req.TenantId != ledgerTenant {
		req.TenantId = ledgerTenant
		_ = m.Connector.Apply(ctx, req)
		return connectorsdk.Refused("TENANT_MISMATCH")
	}
	return m.Connector.Apply(ctx, req)
}

// ignoresTheTenant acts for any tenant: it puts its own tenant on every request.
type ignoresTheTenant struct{ conformance.Connector }

func (m ignoresTheTenant) Apply(ctx context.Context, req contracts.ActionConnectorV1ApplyRequest) contracts.ActionConnectorV1ApplyResponse {
	req.TenantId = ledgerTenant
	return m.Connector.Apply(ctx, req)
}

func (m ignoresTheTenant) FindEffect(ctx context.Context, req contracts.ActionConnectorV1FindEffectRequest) contracts.ActionConnectorV1FindEffectResponse {
	req.TenantId = ledgerTenant
	return m.Connector.FindEffect(ctx, req)
}

func TestHandMutantsOfAConnectorAreFailedByTheSuite(t *testing.T) {
	baseOf := map[ledgerKind]*conformance.Report{}
	base := func(kind ledgerKind) *conformance.Report {
		if baseOf[kind] == nil {
			baseOf[kind] = run(t, startLedger(t, kind, nil), "base")
		}
		return baseOf[kind]
	}
	for _, m := range []struct {
		name string
		kind ledgerKind
		wrap func(inner conformance.Connector, w ledgerWire) conformance.Connector
		// lost is a check family that the mutant must fail and the base must not; missing is a guarantee the mutant must lose.
		lost    string // the start of the key of a check ("FAMILY | name") that the mutant must fail and the base must not
		missing string
	}{
		{"infers success from a 200", ledgerKindEngine, func(i conformance.Connector, w ledgerWire) conformance.Connector { return infersSuccessFrom200{i, w} }, "OK_WITH_ERROR_BODY | a 200 whose body is an error, with nothing written", ""},
		{"retries without a new grant", ledgerKindEngine, func(i conformance.Connector, _ ledgerWire) conformance.Connector { return retriesWithoutANewGrant{i} }, "RESPONSE_LOST | a request lost before it reached the target", ""},
		{"ignores the idempotency key", ledgerKindEngine, func(i conformance.Connector, _ ledgerWire) conformance.Connector {
			return &ignoresTheIdempotencyKey{Connector: i}
		}, "TIMEOUT_AFTER_COMMIT | ", "NO_DEDUP_WINDOW"},
		{"read-back trusts the write response", ledgerKindNative, func(i conformance.Connector, _ ledgerWire) conformance.Connector {
			return &readBackTrustsTheWriteResponse{Connector: i, known: map[string]contracts.ActionConnectorV1Effect{}}
		}, "", "NO_INDEPENDENT_VERIFICATION"},
		{"sends every write twice", ledgerKindNative, func(i conformance.Connector, _ ledgerWire) conformance.Connector { return sendsEveryWriteTwice{i} }, "RESPONSE_LOST | a write that commits and loses", ""},
		{"reports an unknown outcome as a refusal", ledgerKindEngine, func(i conformance.Connector, _ ledgerWire) conformance.Connector {
			return reportsAnUnknownAsARefusal{i}
		}, "TIMEOUT_AFTER_COMMIT | ", ""},
		{"says absent when it cannot find the effect", ledgerKindNative, func(i conformance.Connector, _ ledgerWire) conformance.Connector { return answersAbsentOnAMiss{i} }, "ABSENCE_AND_FINALITY | absence is not authoritative", ""},
		{"acts for any tenant", ledgerKindEngine, func(i conformance.Connector, _ ledgerWire) conformance.Connector { return ignoresTheTenant{i} }, "WRONG_TARGET_IDENTITY | a request of another tenant", ""},
		{"refuses another tenant after sending its write", ledgerKindEngine, func(i conformance.Connector, _ ledgerWire) conformance.Connector { return refusesAfterSending{i} }, "WRONG_TARGET_IDENTITY | a request of another tenant", ""},
		{"leaks the write credential", ledgerKindEngine, func(i conformance.Connector, w ledgerWire) conformance.Connector {
			return leaksTheWriteCredential{i, w}
		}, "AUTH_FAILURE | no answer of the connector carries a credential", ""},
	} {
		t.Run(m.name, func(t *testing.T) {
			before := base(m.kind)
			r := run(t, startLedger(t, m.kind, m.wrap), "mutant")
			show(t, r)
			if r.WriteEnabled {
				t.Fatalf("the suite enabled writes for a mutant (tier %s)", r.Tier)
			}
			had, now := failing(before), failing(r)
			var fresh []string
			for k := range now {
				if !had[k] {
					fresh = append(fresh, k)
				}
			}
			if len(fresh) == 0 {
				t.Fatalf("the mutant loses no check the base keeps")
			}
			if m.lost != "" && !hasPrefix(fresh, m.lost) {
				t.Errorf("the mutant must fail %s; new failures: %v", m.lost, fresh)
			}
			if m.missing != "" && (!slices.Contains(r.Missing, m.missing) || slices.Contains(before.Missing, m.missing)) {
				t.Errorf("the mutant must lose the guarantee %s: missing %v, base %v", m.missing, r.Missing, before.Missing)
			}
			t.Logf("new failures: %v", fresh)
		})
	}
}

func hasPrefix(failures []string, prefix string) bool {
	for _, k := range failures {
		if strings.HasPrefix(k, prefix) {
			return true
		}
	}
	return false
}
