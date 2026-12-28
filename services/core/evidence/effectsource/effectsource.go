// Package effectsource builds the connector of a governed capability from its binding data and hands it to the core as the plain ports the core defines (GW1, A1330; A949, A1225; REQ-EXE-010,
// REQ-VER-001; INV-14). It is the one place of the evidence layer that imports the reference adapters; cmd/core calls Build and imports no adapter. May import: adapters/native, evidence/effectread, evidence/entityread, internal/contracts, outcome/effectfinding, outcome/effectverify, platform/sourceread.
package effectsource

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/Noemai-org/noema/services/core/adapters/native"
	"github.com/Noemai-org/noema/services/core/evidence/effectread"
	"github.com/Noemai-org/noema/services/core/evidence/entityread"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/outcome/effectfinding"
	"github.com/Noemai-org/noema/services/core/outcome/effectverify"
	"github.com/Noemai-org/noema/services/core/platform/sourceread"
)

// Target is one system of the binding: its address, the files of its two credentials and the client to reach it with. The write credential is optional and is never the read credential.
type Target struct {
	BaseURL        string
	ReadTokenFile  string
	WriteTokenFile string
	HTTP           *http.Client
}

// Connector is the connector built from a binding. It is the effectread.Source of the verdict (find_effect with the read credential) and the holder of the connector for the ports built in
// this package.
type Connector struct {
	native   *native.Connector
	byTenant map[contracts.CommonV1TenantId]*native.Connector // A1343: one native connector per served tenant; a call for another tenant goes to `native`, which refuses it
}

// of returns the connector of a tenant; a tenant this connector does not serve gets the first one, which refuses any tenant but its own (fail closed).
func (c *Connector) of(tenant contracts.CommonV1TenantId) *native.Connector {
	if n, ok := c.byTenant[tenant]; ok {
		return n
	}
	return c.native
}

var _ effectread.Source = (*Connector)(nil)

// Build parses the binding (data, never code) and builds its connector. A missing tenant, an empty or malformed binding, an unbound kind and a target that is not completely configured are errors.
func Build(tenant contracts.CommonV1TenantId, binding []byte, targets map[string]Target) (*Connector, error) {
	return BuildFor([]contracts.CommonV1TenantId{tenant}, binding, targets)
}

// tenantTargetSep joins a target's name and a tenant: `<name>@<tenant>` is that tenant's own target, with its own address and credential files (A1480; a reference target serves one tenant, REQ-SEC-004).
const tenantTargetSep = "@"

// BuildFor is Build for several tenants (A1343): one connector per tenant on the same binding and targets. The first tenant answers for a call about a tenant that is not served, and refuses it.
func BuildFor(tenants []contracts.CommonV1TenantId, binding []byte, targets map[string]Target) (*Connector, error) {
	if len(tenants) == 0 || len(binding) == 0 {
		return nil, errors.New("effectsource: there is no tenant or no binding")
	}
	for _, t := range tenants {
		if t == "" {
			return nil, errors.New("effectsource: there is no tenant or no binding")
		}
	}
	b, err := native.ParseBinding(binding)
	if err != nil {
		return nil, err
	}
	served := make(map[contracts.CommonV1TenantId]bool, len(tenants))
	for _, t := range tenants {
		served[t] = true
	}
	for name := range targets {
		if _, tenant, own := strings.Cut(name, tenantTargetSep); own && !served[contracts.CommonV1TenantId(tenant)] {
			return nil, errors.New("effectsource: a target names a tenant that is not served")
		}
	}
	out := &Connector{byTenant: make(map[contracts.CommonV1TenantId]*native.Connector, len(tenants))}
	for _, t := range tenants {
		in := make(map[string]native.Target, len(targets))
		for name, tg := range targets {
			if !strings.Contains(name, tenantTargetSep) {
				in[name] = native.Target{BaseURL: tg.BaseURL, ReadTokenFile: tg.ReadTokenFile, WriteTokenFile: tg.WriteTokenFile, HTTP: tg.HTTP}
			}
		}
		for name, tg := range targets { // a target named `<name>@<tenant>` is that tenant's own and replaces the plain one for it (A1480)
			if base, tenant, own := strings.Cut(name, tenantTargetSep); own && contracts.CommonV1TenantId(tenant) == t {
				in[base] = native.Target{BaseURL: tg.BaseURL, ReadTokenFile: tg.ReadTokenFile, WriteTokenFile: tg.WriteTokenFile, HTTP: tg.HTTP}
			}
		}
		c, err := native.New(t, b, in)
		if err != nil {
			return nil, err
		}
		if out.native == nil {
			out.native = c
		}
		out.byTenant[t] = c
	}
	return out, nil
}

// EffectRows is effectread.Source: the target's own answer to find_effect by key, with the read credential.
func (c *Connector) EffectRows(ctx context.Context, tenant contracts.CommonV1TenantId, entity, ref, key string) (string, string, []map[string]any, error) {
	return c.of(tenant).EffectRows(ctx, tenant, entity, ref, key)
}

// Apply is bridge.Applier: one write through the connector, with the write credential. The connector answers every failure as a contract answer, never an error (REQ-EXE-011).
func (c *Connector) Apply(ctx context.Context, req contracts.ActionConnectorV1ApplyRequest) contracts.ActionConnectorV1ApplyResponse {
	return c.of(req.TenantId).Apply(ctx, req)
}

// ReadState is bridge.StateReader: the target's own state of one resource with the read credential, which E7 compares with the grant's version.
func (c *Connector) ReadState(ctx context.Context, req contracts.ActionConnectorV1ReadStateRequest) (contracts.ActionConnectorV1ReadStateResponse, error) {
	return c.of(req.TenantId).ReadState(ctx, req)
}

// The causes of a refused read of a subject's state, typed so that nothing matches an error's text.
var (
	ErrSubjectNotHeld = native.ErrSubjectNotHeld
	ErrNotSynthetic   = native.ErrNotSynthetic
)

// ReadStatusError is a read the target answered with a status other than 200.
type ReadStatusError = native.ReadStatusError

// ErrNoVersion is the target's answer to read_state that carries no version token.
var ErrNoVersion = errors.New("effectsource: the target gave no version")

// VersionToken is the target's own version token of one subject, from its read_state with the read credential, for the tenant asked (A1425). The token is opaque: it is passed on as the target
// gave it. A tenant this connector does not serve, a target that does not answer and an answer with an empty token are errors, never a token (INV-19).
func (c *Connector) VersionToken(ctx context.Context, tenant, subjectRef string) (string, error) {
	s, err := c.ReadState(ctx, contracts.ActionConnectorV1ReadStateRequest{SchemaVersion: "1.0", Operation: "read_state", Kind: "request", TenantId: contracts.CommonV1TenantId(tenant), SubjectRef: contracts.CommonV1ResourceRef(subjectRef)})
	if err != nil {
		return "", err
	}
	if s.VersionToken == "" {
		return "", ErrNoVersion
	}
	return s.VersionToken, nil
}

// failedRead is a refused read as the evidence port names it, so the evidence layer records what happened and whether bytes arrived (INV-19), with the connector's own error still in its chain.
type failedRead struct {
	*sourceread.ReadError
	cause error
}

func (e failedRead) Unwrap() error { return e.cause }

// readFailure says which failure of the port an error of a read is. An error that is no answer to a read, such as an entity the binding does not name, is left as it is.
func readFailure(err error) error {
	out := &sourceread.ReadError{Failure: sourceread.FailureMalformed}
	var status native.ReadStatusError
	var unreadable native.UnreadableError
	var timeout net.Error
	switch {
	case errors.As(err, &status):
		out.RawCode, out.RetryAfter, out.RawHash = strconv.Itoa(status.Status), status.RetryAfter, status.RawHash
		switch {
		case status.Status == http.StatusNotFound:
			out.Failure = sourceread.FailureNotFound
		case status.Status == http.StatusUnauthorized, status.Status == http.StatusForbidden:
			out.Failure = sourceread.FailureUnauthorized
		case status.Status == http.StatusTooManyRequests, status.RetryAfter > 0:
			out.Failure = sourceread.FailureRateLimited
		case status.Status >= http.StatusInternalServerError:
			out.Failure = sourceread.FailureUnavailable
		}
	case errors.As(err, &unreadable):
		out.RawCode, out.RawHash = "BODY", unreadable.RawHash
	case errors.Is(err, native.ErrSubjectNotHeld):
		out.Failure, out.RawCode = sourceread.FailureUnauthorized, "SUBJECT_NOT_HELD"
	case errors.Is(err, context.DeadlineExceeded), errors.As(err, &timeout) && timeout.Timeout():
		out.Failure, out.RawCode = sourceread.FailureTimeout, "TIMEOUT"
	case errors.Is(err, native.ErrNoAnswer):
		out.Failure, out.RawCode = sourceread.FailureUnavailable, "NO_ANSWER"
	default:
		return err
	}
	return failedRead{ReadError: out, cause: err}
}

// ReadEntity is entityread.Connector: the rows of one evidence entity about one subject, with the read credential, as the tenant asked for (a tenant this connector does not serve is refused).
func (c *Connector) ReadEntity(ctx context.Context, tenant contracts.CommonV1TenantId, entity, subjectRef string) (entityread.Reading, error) {
	r, err := c.of(tenant).Read(ctx, tenant, entity, subjectRef)
	if err != nil {
		return entityread.Reading{}, readFailure(err)
	}
	return entityread.Reading{Rows: r.Rows, AsOf: r.AsOf, RawHash: r.RawHash, Synthetic: r.Synthetic}, nil
}

// Owned gives the references of the subjects of one kind a principal holds, as the tenant asked for, with the read credential.
func (c *Connector) Owned(ctx context.Context, tenant contracts.CommonV1TenantId, kind, principal string) ([]string, error) {
	return c.of(tenant).Owned(ctx, tenant, kind, principal)
}

// FindEffect is effectfinding.EffectReader: the target's own answer to find_effect for one idempotency key, with the read credential and no other. Only the three answers of the contract are passed on;
// anything else, silence included, is NOT_YET_KNOWN, never an absence (INV-37). It has no write method (INV-38).
func (c *Connector) FindEffect(ctx context.Context, q effectfinding.Query) (effectfinding.Answer, error) {
	raw := c.of(contracts.CommonV1TenantId(q.TenantID)).FindEffect(ctx, contracts.ActionConnectorV1FindEffectRequest{SchemaVersion: "1.0", Operation: "find_effect", Kind: "request", TenantId: contracts.CommonV1TenantId(q.TenantID),
		SubjectRef: contracts.CommonV1ResourceRef(q.SubjectRef), IdempotencyKey: contracts.CommonV1IdempotencyKeyId(q.IdempotencyKey)})
	notYet := effectfinding.Answer{Kind: effectverify.NotYetKnown}
	var head struct {
		Result string `json:"result"`
	}
	if json.Unmarshal(raw, &head) != nil {
		return notYet, nil
	}
	switch head.Result {
	case "FOUND":
		var f contracts.ActionConnectorV1FindEffectResponseOption1
		if json.Unmarshal(raw, &f) != nil {
			return notYet, nil
		}
		at, err := time.Parse(time.RFC3339Nano, string(f.Effect.AppliedAt))
		if err != nil {
			return notYet, nil
		}
		return effectfinding.Answer{Kind: effectverify.Found, Effect: &effectfinding.Effect{Command: f.Effect.Command, EffectRef: f.Effect.EffectRef, AppliedAt: at.UTC()}}, nil
	case "ABSENT_AUTHORITATIVE":
		var a contracts.ActionConnectorV1FindEffectResponseOption2
		if json.Unmarshal(raw, &a) != nil {
			return notYet, nil
		}
		asOf, err := time.Parse(time.RFC3339Nano, string(a.AsOf))
		if err != nil {
			return notYet, nil
		}
		return effectfinding.Answer{Kind: effectverify.AbsentAuthoritative, AsOf: asOf.UTC()}, nil
	}
	return notYet, nil
}
