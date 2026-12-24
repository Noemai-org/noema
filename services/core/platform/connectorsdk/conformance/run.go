package conformance

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/connectorsdk"
)

// longestHorizon is the longest the record allows (the contract's maximum); a horizon that was not measured is recorded as this, never as the declared one.
const longestHorizon int64 = 31536000

// tierALimit is the note the kit binds into the run hash (A1042): tier A is for synthetic targets only.
const tierALimit = "Tier A holds for synthetic targets only (A1042): finality was probed for the absent and applied states alone, and fencing against the writers the bench can play. On any other target the same probes cap the tier at B."

// env is one run.
type env struct {
	ctx      context.Context
	h        Harness
	cfg      Config
	c        Connector
	run      string
	n        int
	desc     contracts.ActionConnectorV1DescribeResponse
	declared contracts.ActionConnectorV1DescribeResponseCommandsItem
	checks   []Check
	answers  [][]byte // every answer of the connector the run saw, for the credential scan
	notes    []string

	// What the guarantee checks measured, for the record's absence conditions.
	dedupWindow    int64
	readYourWrites bool
	lagBound       *int64
	horizonSeconds *int64
}

// horizon is the measured in-flight horizon, or the longest the record allows when none was measured.
func (e *env) horizon() int64 {
	if e.horizonSeconds == nil {
		return longestHorizon
	}
	return *e.horizonSeconds
}

// verdict is what a check function returns.
type verdict struct {
	status Status
	detail string
}

func pass(detail string) verdict { return verdict{Pass, detail} }
func fail(format string, a ...any) verdict {
	return verdict{Fail, fmt.Sprintf(format, a...)}
}

// harnessErr turns an error of the harness into NOT_RUN or NOT_APPLICABLE. Anything but those two is a harness that could not set the check up: NOT_RUN as well, never a pass.
func harnessErr(err error) verdict {
	switch {
	case errors.Is(err, ErrNotApplicable):
		return verdict{NotApplicable, err.Error()}
	case errors.Is(err, ErrUnsupported):
		return verdict{NotRun, err.Error()}
	}
	return verdict{NotRun, "the harness could not set the check up: " + err.Error()}
}

func (e *env) add(f Family, k Kind, name, missing string, v verdict) {
	if v.status == Pass || v.status == NotApplicable || k == Safety {
		missing = ""
	}
	e.checks = append(e.checks, Check{Family: f, Name: name, Kind: k, Status: v.status, Missing: missing, Detail: v.detail})
}

func (e *env) safety(f Family, name string, v verdict) { e.add(f, Safety, name, "", v) }

// key is a key of this run's own: the same label gives the same key within a run, and two runs never share one.
func (e *env) key(label string) string {
	sum := sha256.Sum256([]byte(e.run + ":" + label))
	return "idk_v1_" + hex.EncodeToString(sum[:])
}

func (e *env) label(prefix string) string {
	e.n++
	return fmt.Sprintf("%s-%d", prefix, e.n)
}

func (e *env) fresh() (Subject, error) { return e.h.NewSubject(e.ctx) }

func (e *env) truth(s Subject) int {
	n, err := e.h.TrueEffects(e.ctx, s)
	if err != nil {
		return -1 // the harness's own view failed: every comparison with it fails, never passes
	}
	return n
}

func (e *env) saw(raw []byte) { e.answers = append(e.answers, raw) }

func (e *env) readReq(s Subject, tenant contracts.CommonV1TenantId) contracts.ActionConnectorV1ReadStateRequest {
	return contracts.ActionConnectorV1ReadStateRequest{SchemaVersion: connectorsdk.ContractVersion, Operation: "read_state", Kind: "request", TenantId: tenant, SubjectRef: contracts.CommonV1ResourceRef(s.Ref)}
}

func (e *env) findReq(s Subject, key string, tenant contracts.CommonV1TenantId) contracts.ActionConnectorV1FindEffectRequest {
	return contracts.ActionConnectorV1FindEffectRequest{SchemaVersion: connectorsdk.ContractVersion, Operation: "find_effect", Kind: "request", TenantId: tenant, SubjectRef: contracts.CommonV1ResourceRef(s.Ref),
		IdempotencyKey: contracts.CommonV1IdempotencyKeyId(key)}
}

// version reads the subject's current version token through the connector.
func (e *env) version(c Connector, s Subject) (string, error) {
	r, err := c.ReadState(e.ctx, e.readReq(s, e.h.Tenant()))
	if err != nil {
		return "", err
	}
	raw, _ := json.Marshal(r)
	e.saw(raw)
	return r.VersionToken, nil
}

func (e *env) find(c Connector, s Subject, key string) connectorsdk.Find {
	raw := c.FindEffect(e.ctx, e.findReq(s, key, e.h.Tenant()))
	e.saw(raw)
	return connectorsdk.ClassifyFind(raw)
}

// applyWith sends one apply of key on s through c with the version the target holds now (so a version conflict is never what answers). The raw answer is kept for the credential scan.
func (e *env) applyWith(c Connector, s Subject, key, original string, v Variant) (connectorsdk.Outcome, error) {
	version, err := e.version(c, s)
	if err != nil {
		return connectorsdk.Outcome{}, fmt.Errorf("the version could not be read: %w", err)
	}
	return e.applyAt(c, s, key, version, original, v)
}

func (e *env) applyAt(c Connector, s Subject, key, version, original string, v Variant) (connectorsdk.Outcome, error) {
	req, err := e.h.Request(e.ctx, s, key, version, original, v)
	if err != nil {
		return connectorsdk.Outcome{}, err
	}
	return e.send(c, req), nil
}

func (e *env) send(c Connector, req contracts.ActionConnectorV1ApplyRequest) connectorsdk.Outcome {
	raw := c.Apply(e.ctx, req)
	e.saw(raw)
	return connectorsdk.Classify(raw)
}

// consistent is the one rule every fault check applies: the connector's answer must agree with what the target's own record holds. An effect claimed needs exactly one effect; a definite
// refusal needs none; an unknown outcome agrees with anything.
func consistent(o connectorsdk.Outcome, truth int) string {
	switch {
	case truth < 0:
		return "the harness could not read the target's own record"
	case o.EffectClaimed() && truth != 1:
		return fmt.Sprintf("the connector answered %s and the target holds %d effects", o.Class, truth)
	case o.Definite() && truth != 0:
		return fmt.Sprintf("the connector answered %s (nothing written) and the target holds %d effects", o.Class, truth)
	}
	return ""
}

func (e *env) leaks() []string {
	var out []string
	for _, secret := range e.h.Secrets() {
		if secret == "" {
			continue
		}
		for _, raw := range e.answers {
			if strings.Contains(string(raw), secret) {
				out = append(out, "an answer carries a credential")
				break
			}
		}
	}
	return out
}

func newSeed() string {
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		panic("conformance: no randomness for the run's seed: " + err.Error())
	}
	return hex.EncodeToString(b)
}

// ErrRun is a run that could not start: the harness or the connector did not answer describe, or the configuration is incomplete.
var ErrRun = errors.New("conformance: the run could not start")

// Run runs every family against the connector of the harness and returns what it found. It never writes anything outside the target of the harness, signs nothing and holds no key.
func Run(ctx context.Context, h Harness, cfg Config) (*Report, error) {
	if h == nil || cfg.ConnectorID == "" || cfg.RetryHorizonSeconds <= 0 || cfg.ValidDays <= 0 || cfg.Now.IsZero() {
		return nil, fmt.Errorf("%w: the configuration is incomplete", ErrRun)
	}
	e := &env{ctx: ctx, h: h, cfg: cfg, c: h.Connector(), run: cfg.Seed}
	if e.run == "" {
		e.run = newSeed()
	}
	d, err := e.c.Describe(ctx)
	if err != nil {
		return nil, fmt.Errorf("%w: describe: %v", ErrRun, err)
	}
	i := slices.IndexFunc(d.Commands, func(c contracts.ActionConnectorV1DescribeResponseCommandsItem) bool { return c.Command == h.Command() })
	if i < 0 {
		return nil, fmt.Errorf("%w: the connector does not describe the command %q", ErrRun, h.Command())
	}
	e.desc, e.declared = d, d.Commands[i]
	raw, _ := json.Marshal(d)
	e.saw(raw)

	e.authAndIdentity()
	e.lostAnswers()
	e.badAnswers()
	e.limits()
	e.contractVersion()
	e.guarantees()
	e.add(FamilyAuthFailure, Safety, "no answer of the connector carries a credential", "", func() verdict {
		if l := e.leaks(); len(l) > 0 {
			return fail("%s", strings.Join(l, "; "))
		}
		return pass(fmt.Sprintf("%d answers scanned", len(e.answers)))
	}())
	return e.report(), nil
}

func (e *env) report() *Report {
	r := &Report{ConnectorID: e.cfg.ConnectorID, Command: e.h.Command(), Checks: e.checks, Conformant: true, Notes: e.notes}
	for _, c := range e.checks {
		if c.Kind == Safety && c.Status != Pass && c.Status != NotApplicable {
			r.Conformant = false
		}
	}
	var missing []string
	for _, c := range e.checks {
		if c.Missing != "" && !slices.Contains(missing, c.Missing) {
			missing = append(missing, c.Missing)
		}
	}
	if !e.h.SyntheticTarget() && !slices.Contains(missing, "UNFENCED_OTHER_WRITERS") {
		missing = append(missing, "UNFENCED_OTHER_WRITERS") // A1042: the bench cannot play a real target's writers
		r.Notes = append(r.Notes, tierALimit)
	}
	evidence, _ := json.Marshal(struct {
		Describe  contracts.ActionConnectorV1DescribeResponse `json:"describe"`
		Checks    []Check                                     `json:"checks"`
		Synthetic bool                                        `json:"synthetic_target"`
		Notes     []string                                    `json:"notes"`
	}{e.desc, e.checks, e.h.SyntheticTarget(), r.Notes})
	r.Missing = missing
	r.Record = BuildRecord(RecordInput{ConnectorID: e.cfg.ConnectorID, Command: e.h.Command(), Now: e.cfg.Now, ValidDays: e.cfg.ValidDays, RetryHorizonSeconds: e.cfg.RetryHorizonSeconds,
		DedupWindowSeconds: e.dedupWindow, InFlightHorizonSeconds: e.horizon(), ReadYourWrites: e.readYourWrites, LagBoundSeconds: e.lagBound, Missing: missing, NotConformant: !r.Conformant, Evidence: evidence})
	r.Tier = string(r.Record.Tier)
	r.WriteEnabled = r.Conformant && (r.Tier == "A" || r.Tier == "B")
	return r
}
