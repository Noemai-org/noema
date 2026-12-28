package connectorsdk

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/clock"
)

// Identity is who a credential is, as the target says: the system it belongs to and the tenant it serves. Bind compares it with the configured one.
type Identity struct{ System, Tenant string }

// Observed is one effect the target's own record holds, with the idempotency key it carries. PayloadDigest is the digest the write was sent with, as the target kept it; an empty one
// means the target keeps none (the suite then measures NO_PAYLOAD_BINDING).
type Observed struct {
	Key           string
	Effect        contracts.ActionConnectorV1Effect
	PayloadDigest string
}

// Snapshot is one subject as the target's independent read gives it: a version token, the state facts and every effect it holds with its key.
type Snapshot struct {
	Version string
	State   map[string]json.RawMessage
	Effects []Observed
}

// Write is one planned write, fully checked. Params are what the command's Plan returned; Digest is a sha256 of the command, the subject and the params, for the target to keep with the key.
type Write struct {
	Command, Subject, Key, ExpectedVersion, SlotKey string
	Params                                          map[string]json.RawMessage
	Digest                                          string
}

// Target is the one system a connector speaks to, written by the author. Each method uses the credential it needs and no other: Identity and Read use the read credential, Write the write
// credential (INV-38). None may retry, follow a redirect with a credential or put a target's text in an error that crosses the engine (the engine does not repeat it, but an author's log would).
type Target interface {
	// Identity says whose credential this is. An error means the credential does not work.
	Identity(ctx context.Context) (Identity, error)
	// Read is the independent read of one subject. An error is any failure to read; wrap ErrNotAuthenticated for a refused credential.
	Read(ctx context.Context, subject string) (Snapshot, error)
	// Write sends the write once and reports only what the transport saw (Wire). It never says the effect exists.
	Write(ctx context.Context, w Write) Wire
}

// AbsenceProver is the optional proof behind ABSENT_AUTHORITATIVE (INV-37). Implement it only if the target can say that the in-flight horizon has passed since the last dispatch of the key
// and that the status read is read-your-writes or past its lag bound. Without it the engine never says absent.
type AbsenceProver interface {
	Absent(ctx context.Context, subject, key string) (asOf time.Time, ok bool)
}

// Command is how one pack command becomes a write on the target. Plan checks the request's parameters (an allowlist: an unknown one is refused, never dropped) and returns the params to
// send, or a refusal code. Plan runs before anything is read.
type Command struct {
	Plan func(req contracts.ActionConnectorV1ApplyRequest) (params map[string]json.RawMessage, refusal string)
}

// Config is what an engine is given; it has no defaults.
type Config struct {
	Tenant      contracts.CommonV1TenantId
	Expect      Identity // what Bind requires the target to be
	Description contracts.ActionConnectorV1DescribeResponse
	Commands    map[string]Command // by the pack's command ID
	Clock       clock.Clock
}

// Errors of the engine. They carry no target text.
var (
	ErrConfig           = errors.New("sdk: the engine is not completely configured")
	ErrNotAuthenticated = errors.New("sdk: the credential does not work")
	ErrWrongTarget      = errors.New("sdk: the target is not the one configured")
	errRead             = errors.New("sdk: the subject could not be read")
)

// prohibitedWord marks a command that names a release of a hold: refused whatever the configuration says (BD-08, INV-05; the coded REST adapter refuses the same word).
const prohibitedWord = "release"

// Engine is the safe order of one governed write (REQ-EXE-010). It implements Connector.
//
// Apply: refuse an engine that is not bound (a 401 or 403 on a write, or a read refused by the credential, unbinds it until Bind succeeds again); check the request (contract version, operation, tenant, command, key, subject, parameters) before anything is read; read the subject; if the key
// already has an effect, answer DUPLICATE (or IDEMPOTENCY_CONFLICT for another payload); compare the expected version; send the write once; read the subject again and answer APPLIED only
// with the effect found there under this key. A success status alone, with the record showing nothing, is an unknown outcome. The engine never retries.
type Engine struct {
	cfg    Config
	target Target
	bound  atomic.Bool
}

// New refuses an incomplete configuration, a command the description does not name (or the reverse), and a command that names a release.
func New(cfg Config, target Target) (*Engine, error) {
	if target == nil || cfg.Clock == nil || !tenantRe.MatchString(string(cfg.Tenant)) || cfg.Expect.System == "" || cfg.Expect.Tenant == "" || len(cfg.Commands) == 0 {
		return nil, ErrConfig
	}
	described := map[string]bool{}
	for _, c := range cfg.Description.Commands {
		described[c.Command] = true
	}
	if len(described) != len(cfg.Description.Commands) || len(described) != len(cfg.Commands) {
		return nil, fmt.Errorf("%w: the description and the commands differ", ErrConfig)
	}
	for name, c := range cfg.Commands {
		if !commandRe.MatchString(name) || strings.Contains(name, prohibitedWord) || c.Plan == nil || !described[name] {
			return nil, fmt.Errorf("%w: a command is not allowed or not described", ErrConfig)
		}
	}
	raw, err := json.Marshal(cfg.Description)
	var back contracts.ActionConnectorV1DescribeResponse
	if err != nil || json.Unmarshal(raw, &back) != nil || !majorOne(cfg.Description.SchemaVersion) {
		return nil, fmt.Errorf("%w: the description is not valid", ErrConfig)
	}
	return &Engine{cfg: cfg, target: target}, nil
}

// unbindIfRefused takes the engine out of service when a read says the credential no longer works: a revoked credential must not be tried again with the next request.
func (e *Engine) unbindIfRefused(err error) {
	if errors.Is(err, ErrNotAuthenticated) {
		e.bound.Store(false)
	}
}

// Bind checks that the credential works and that the target is the one configured. Until it has succeeded every apply is refused NOT_BOUND. Call it at start-up (a composition root), and
// again to re-bind after a refused credential.
func (e *Engine) Bind(ctx context.Context) error {
	id, err := e.target.Identity(ctx)
	if err != nil {
		e.bound.Store(false)
		return ErrNotAuthenticated // the target's error text is not kept: it may carry what was sent
	}
	if id != e.cfg.Expect {
		e.bound.Store(false)
		return ErrWrongTarget
	}
	e.bound.Store(true)
	return nil
}

// Describe returns the author's statement of what the target guarantees. The qualification suite measures it; it never raises a tier (INV-34).
func (e *Engine) Describe(context.Context) (contracts.ActionConnectorV1DescribeResponse, error) {
	return e.cfg.Description, nil
}

// ReadState reads one subject with the read credential.
func (e *Engine) ReadState(ctx context.Context, req contracts.ActionConnectorV1ReadStateRequest) (contracts.ActionConnectorV1ReadStateResponse, error) {
	if req.TenantId != e.cfg.Tenant || !majorOne(req.SchemaVersion) || !subjectRe.MatchString(string(req.SubjectRef)) {
		return contracts.ActionConnectorV1ReadStateResponse{}, errRead
	}
	snap, err := e.target.Read(ctx, string(req.SubjectRef))
	if err != nil || snap.Version == "" || len(snap.Version) > 256 || len(snap.State) > 64 {
		e.unbindIfRefused(err)
		return contracts.ActionConnectorV1ReadStateResponse{}, errRead
	}
	out := contracts.ActionConnectorV1ReadStateResponse{SchemaVersion: ContractVersion, Operation: "read_state", Kind: "response", AsOf: stamp(e.cfg.Clock.Now()), VersionToken: snap.Version,
		State: map[string]contracts.ActionConnectorV1ReadStateResponseStateValue{}, Corrections: []contracts.ActionConnectorV1ReadStateResponseCorrectionsItem{}}
	for name, v := range snap.State {
		out.State[name] = contracts.ActionConnectorV1ReadStateResponseStateValue(v)
	}
	for _, o := range snap.Effects {
		if keyRe.MatchString(o.Key) && validEffect(o.Effect) && len(out.Corrections) < 64 {
			out.Corrections = append(out.Corrections, contracts.ActionConnectorV1ReadStateResponseCorrectionsItem{IdempotencyKey: contracts.CommonV1IdempotencyKeyId(o.Key), Command: o.Effect.Command, AppliedAt: o.Effect.AppliedAt})
		}
	}
	return out, nil
}

// FindEffect answers FOUND only from the target's own record, ABSENT_AUTHORITATIVE only with the author's proof, and otherwise NOT_YET_KNOWN. A failed read is never an absence (INV-37).
func (e *Engine) FindEffect(ctx context.Context, req contracts.ActionConnectorV1FindEffectRequest) contracts.ActionConnectorV1FindEffectResponse {
	if req.TenantId != e.cfg.Tenant || !majorOne(req.SchemaVersion) || !keyRe.MatchString(string(req.IdempotencyKey)) || !subjectRe.MatchString(string(req.SubjectRef)) {
		return NotYetKnown()
	}
	snap, err := e.target.Read(ctx, string(req.SubjectRef))
	if err != nil {
		e.unbindIfRefused(err)
		return NotYetKnown()
	}
	if o, ok := observed(snap, string(req.IdempotencyKey)); ok {
		return Found(o.Effect)
	}
	if p, ok := e.target.(AbsenceProver); ok {
		if at, proven := p.Absent(ctx, string(req.SubjectRef), string(req.IdempotencyKey)); proven {
			return AbsentAuthoritative(at)
		}
	}
	return NotYetKnown()
}

func observed(s Snapshot, key string) (Observed, bool) {
	i := slices.IndexFunc(s.Effects, func(o Observed) bool { return o.Key == key })
	if i < 0 || !validEffect(s.Effects[i].Effect) {
		return Observed{}, false
	}
	return s.Effects[i], true
}

// check is the request's own validity, before anything is read: nothing here depends on the target.
func (e *Engine) check(req contracts.ActionConnectorV1ApplyRequest) (Command, string) {
	switch {
	case !majorOne(req.SchemaVersion):
		return Command{}, "UNSUPPORTED_CONTRACT_VERSION"
	case req.Operation != "apply" || req.Kind != "request":
		return Command{}, "INVALID_REQUEST"
	case req.TenantId != e.cfg.Tenant:
		return Command{}, "TENANT_MISMATCH"
	}
	cmd, ok := e.cfg.Commands[req.Command]
	switch {
	case !ok:
		return Command{}, "UNKNOWN_COMMAND"
	case !keyRe.MatchString(string(req.IdempotencyKey)), !subjectRe.MatchString(string(req.SubjectRef)), len(req.ExpectedVersion) > 256, len(req.SlotKey) > 128:
		return Command{}, "INVALID_PARAMS"
	}
	return cmd, ""
}

// digest is a sha256 over the command, the subject and the params in one canonical form: sorted names, compacted values.
func digest(command, subject string, params map[string]json.RawMessage) string {
	names := make([]string, 0, len(params))
	for n := range params {
		names = append(names, n)
	}
	slices.Sort(names)
	h := sha256.New()
	fmt.Fprintf(h, "%q %q", command, subject)
	for _, n := range names {
		var buf bytes.Buffer
		if json.Compact(&buf, params[n]) != nil {
			buf.Reset()
			buf.Write(params[n])
		}
		fmt.Fprintf(h, " %q=%s", n, buf.Bytes())
	}
	return "sha256:" + hex.EncodeToString(h.Sum(nil))
}

// Apply is one governed write. See Engine.
func (e *Engine) Apply(ctx context.Context, req contracts.ActionConnectorV1ApplyRequest) contracts.ActionConnectorV1ApplyResponse {
	if !e.bound.Load() {
		return Refused("NOT_BOUND")
	}
	cmd, code := e.check(req)
	if code != "" {
		return Refused(code)
	}
	params, code := cmd.Plan(req)
	if code != "" {
		return Refused(code)
	}
	w := Write{Command: req.Command, Subject: string(req.SubjectRef), Key: string(req.IdempotencyKey), ExpectedVersion: req.ExpectedVersion, SlotKey: req.SlotKey, Params: params,
		Digest: digest(req.Command, string(req.SubjectRef), params)}
	before, err := e.target.Read(ctx, w.Subject)
	if err != nil || before.Version == "" || len(before.Version) > 256 {
		e.unbindIfRefused(err)
		return Refused("STATE_UNREADABLE") // nothing was sent
	}
	if o, ok := observed(before, w.Key); ok {
		if o.PayloadDigest != "" && o.PayloadDigest != w.Digest {
			return Refused("IDEMPOTENCY_CONFLICT") // the key was used for another payload: it is not this write's key
		}
		return Duplicate(o.Effect)
	}
	if before.Version != w.ExpectedVersion {
		return VersionConflict(before.Version)
	}
	v := ClassifyWire(e.target.Write(ctx, w))
	switch v.Class {
	case WireNotSent, WireRejected:
		if v.Code == "AUTH_REJECTED" {
			e.bound.Store(false) // the credential no longer works: nothing more is sent until Bind succeeds again
		}
		return Refused(v.Code)
	case WireUnknown:
		return Unknown(v.Transport)
	}
	// A success status is a transport fact (AGENT-21). Only the target's own record shows the effect.
	after, err := e.target.Read(ctx, w.Subject)
	if err != nil {
		e.unbindIfRefused(err)
		return Unknown(contracts.ActionConnectorV1ApplyResponseOption5TransportClassUNPARSEABLE)
	}
	o, ok := observed(after, w.Key)
	if !ok || (o.PayloadDigest != "" && o.PayloadDigest != w.Digest) {
		return Unknown(contracts.ActionConnectorV1ApplyResponseOption5TransportClassUNPARSEABLE)
	}
	if v.Replayed {
		return Duplicate(o.Effect)
	}
	return Applied(o.Effect)
}
