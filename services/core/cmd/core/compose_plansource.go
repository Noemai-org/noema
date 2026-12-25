package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"strconv"

	"github.com/Noemai-org/noema/services/core/execution/controller"
	"github.com/Noemai-org/noema/services/core/execution/ledger"
	"github.com/Noemai-org/noema/services/core/execution/planner"
	execreg "github.com/Noemai-org/noema/services/core/execution/registry"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	trustport "github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trust"
	"github.com/Noemai-org/noema/services/core/platform/crypto"
	"github.com/Noemai-org/noema/services/core/platform/resourceref"
	"github.com/Noemai-org/noema/services/core/trust/intake"
)

// compose_plansource.go is the plan source of the write path (STM-01; A868, A891, interim; REQ-STM-001, REQ-EXE-001, REQ-PLN-002; INV-03, INV-14, INV-17, INV-18). There is no plan
// store. Execution's E5 asks for the plan step a grant names, and the source recomputes it: the decision's own pinned policy version, pack version and intent hash are read from
// Postgres and held to the grant's, the admitted intent is read at the version the decision names, and the pack's graph is planned again by the same adapter Trust planned with.
// The recomputed plan must hash to the grant's plan hash, its step must name the grant's capability, and its params must hash to the grant's params hash. Anything else is a refusal
// and no step is returned (fail closed). It builds no value of its own: what is not in the pinned inputs is not planned (a step whose params need a run-time fact, a policy param or
// an evidence packet is not plannable here, and the planner refuses it).

// errPlanRefused is the source's refusal: the grant's plan is not the plan the pinned inputs give. It is never an empty step.
var errPlanRefused = errors.New("cmd/core: the plan source refuses the grant's plan")

func refusePlan(format string, args ...any) error {
	return fmt.Errorf("%w: %s", errPlanRefused, fmt.Sprintf(format, args...))
}

// planInputs are what the decision pins, read from the Record for the grant's own tenant and decision, and the identity of the admitted intent it names at its version.
type planInputs struct {
	Outcome       string
	PolicyVersion string
	PackVersion   string
	CorrelationID string
	IntentID      string
	IntentVersion int
	IntentHash    string
	IntentNode    string
	// Capabilities, PolicyParams and Facts are what Trust's login stored in the decision's own transaction (migration 0058, A917): the capabilities the planner was asked to plan at that
	// evaluation, the winning PERMIT rule's params of each, and the facts a continuation learned. The plan is recomputed from them and from nowhere else (A363, A868).
	Capabilities []string
	PolicyParams map[string]map[string]string
	Facts        map[string]string
	// PolicyID is the decision's policy id, never its version, and LogicalResolutionEpoch the investigation's persisted epoch (nil when the reader holds none). They are two of the key
	// fields of PERD 27.2 (A916): the source forms the key's fields from what it holds and refuses a missing one.
	PolicyID               string
	LogicalResolutionEpoch *int64
	// SubjectRef is the admitted intent's resolved subject, the resource reference `<vertical>.<kind>:<id>` of the intent the decision names (admitted_intent.subject_ref). The key's subject
	// of a write that is not governed is its id part (A1008).
	SubjectRef string
	// SLAPhase is the SLA phase Trust stored with the decision (migration 0058, A1009): one of the four phases of trust/clocks, empty when no row is stored. The escalation queue is the
	// pack's routing for it (A918).
	SLAPhase string
}

// planInputsReader reads planInputs as the tenant's own Execution login. A decision that is not found is an error, never an empty planInputs.
type planInputsReader interface {
	Inputs(ctx context.Context, tenantID, decisionID string) (planInputs, error)
}

// planStepFacts are the facts of a step that come from the capability's descriptor and the grant's key, not from the plan: whether an adapter exists, the timeout, whether the write
// is conditional, and the parameter a governed write names as its subject. The idempotency key's fields are the source's to form (A916), never the reader's to supply. A later slice (A891, the dispatcher and the revalidator, stacked on EXE-15 and CON-11) gives the production reader; until it
// does, the source's Facts is nil and the source says so (ledger.ErrBinderNotWired).
type planStepFacts struct {
	AdapterExists bool
	Conditional   bool
	TimeoutMS     int64
	// SubjectParam is the step parameter a governed write's descriptor names as its subject (A916): its value is the key's subject. Empty when the descriptor names none, which refuses a
	// governed step. A write that is not governed has none: its subject is the admitted intent's resolved transaction (A1008).
	SubjectParam string
	// Governed is the capability's descriptor v3 `governed_write`, verbatim (A984, A943; REQ-CAP-006); nil when the descriptor declares none. GovernedWrite is the reader's own flag for the
	// same fact. The two must agree: the step is a governed write exactly when the descriptor says so, and a disagreement refuses the step.
	Governed      *contracts.CapabilityDescriptorV3GovernedWrite
	GovernedWrite bool
	// ConnectorRef and ConnectorCommand are the descriptor v3 `adapter_binding.connector_ref` and `.command`: the connector and command the tier gate reads the qualification of (EXE-15, REQ-EXE-010).
	ConnectorRef     string
	ConnectorCommand string
	// RevalidationReads are the descriptor's `revalidation_reads` names in the pack's declared order (A1207 (5)).
	RevalidationReads []string
}

type planStepFactsReader interface {
	StepFacts(ctx context.Context, capabilityID string) (planStepFacts, error)
}

// planSource is ledger.PlanSource over the pinned inputs and the pack's graph.
type planSource struct {
	Inputs   planInputsReader
	Graphs   trustport.PlanGraphs
	Registry *execreg.Registry
	Facts    planStepFactsReader
	// Reasons is the pack's case-reason catalogue (A916): the reason a step names is a key field only if the pack lists it.
	Reasons reasonCatalogue
	// Magnitudes names each bounded capability's magnitude parameter and its unit (A1325): the plan the grant names is recomputed as Trust planned it, the magnitude as an integer, or its hash differs.
	Magnitudes trustport.Magnitudes
	// LogsReference is the capability the pack binds to logging a reference on a case, empty when it binds none: the reason in its key is the case's own (A2158).
	LogsReference string
}

var _ ledger.PlanSource = planSource{}

// Plan recomputes the step the grant names (E5). A refusal wraps errPlanRefused; a read that fails is returned as it is and is never a refusal.
func (s planSource) Plan(ctx context.Context, g controller.Grant) (controller.PlanStep, error) {
	if _, ok := ctx.Deadline(); !ok {
		return controller.PlanStep{}, errors.New("cmd/core: the plan source needs a context deadline")
	}
	if absent(s.Inputs) || absent(s.Graphs) || s.Registry == nil || absent(s.Facts) {
		return controller.PlanStep{}, ledger.ErrBinderNotWired
	}
	if g.TenantID == "" || g.DecisionID == "" {
		return controller.PlanStep{}, refusePlan("the grant names no tenant or no decision")
	}
	in, err := s.Inputs.Inputs(ctx, g.TenantID, g.DecisionID)
	if err != nil {
		return controller.PlanStep{}, fmt.Errorf("cmd/core: the plan source reads the decision's pins: %w", err)
	}
	if err := holdsPins(in, g); err != nil {
		return controller.PlanStep{}, err
	}
	doc, hash, err := s.recompute(ctx, g, in)
	if err != nil {
		return controller.PlanStep{}, err
	}
	if hash != g.PlanHash {
		return controller.PlanStep{}, refusePlan("the recomputed plan does not hash to the grant's plan hash")
	}
	if g.PlanStep < 0 || g.PlanStep >= int64(len(doc.Steps)) {
		return controller.PlanStep{}, refusePlan("the grant's step is not a step of the plan")
	}
	st := doc.Steps[g.PlanStep]
	if string(st.CapabilityId) != g.CapabilityID {
		return controller.PlanStep{}, refusePlan("the plan's step does not name the grant's capability")
	}
	params, err := stepParamValues(st.Params)
	if err != nil {
		return controller.PlanStep{}, err
	}
	if h, err := crypto.HashOf(params); err != nil || h != g.ParamsHash {
		return controller.PlanStep{}, refusePlan("the plan's params do not hash to the grant's params hash")
	}
	facts, err := s.Facts.StepFacts(ctx, g.CapabilityID)
	if err != nil {
		return controller.PlanStep{}, fmt.Errorf("cmd/core: the plan source reads the step's facts: %w", err)
	}
	if (facts.Governed != nil) != facts.GovernedWrite {
		return controller.PlanStep{}, refusePlan("the capability's governed-write flag disagrees with its descriptor")
	}
	subject, err := keySubject(facts.Governed != nil, facts.SubjectParam, params, in)
	if err != nil {
		return controller.PlanStep{}, err
	}
	keys, err := formKeyFields(g.CapabilityID, subject, s.keyReasonParams(g.CapabilityID, params, in), in, s.Reasons)
	if err != nil {
		return controller.PlanStep{}, err
	}
	step := controller.PlanStep{PlanHash: hash, Step: g.PlanStep, CapabilityID: g.CapabilityID, Registered: s.Registry.Registered(g.CapabilityID), Prohibited: s.Registry.IsProhibited(g.CapabilityID),
		AdapterExists: facts.AdapterExists, Params: params, KeyFields: keys, TimeoutMS: facts.TimeoutMS, Conditional: facts.Conditional, GovernedWrite: facts.Governed != nil,
		ConnectorRef: facts.ConnectorRef, ConnectorCommand: facts.ConnectorCommand, RevalidationReads: append([]string(nil), facts.RevalidationReads...)}
	if facts.Governed != nil {
		step.MinConnectorTier = string(facts.Governed.MinConnectorTier)                                                  // the descriptor's own floor (REQ-EXE-010); the Controller refuses a step whose floor is not A, B or C
		step.Correction = facts.Governed.Archetype == contracts.CapabilityDescriptorV3GovernedWriteArchetypeCOMPENSATING // A1662: the descriptor's own declaration, recorded on EFFECT_SLOT_DISPATCHED
	}
	return step, nil
}

// holdsPins is the whole agreement between the Record's decision and the grant. A grant that leaves a pinned value empty, its correlation id included (A956), is not trusted to agree.
func holdsPins(in planInputs, g controller.Grant) error {
	switch {
	case in.Outcome != "ALLOW":
		return refusePlan("the decision is not an ALLOW")
	case g.PolicyVersion == "" || g.PolicyVersion != in.PolicyVersion:
		return refusePlan("the grant's policy version is not the decision's pinned version")
	case g.PackVersion == "" || g.PackVersion != in.PackVersion:
		return refusePlan("the grant's pack version is not the decision's pinned version")
	case g.IntentHash == "" || g.IntentHash != in.IntentHash:
		return refusePlan("the grant's intent hash is not the decision's")
	case g.CorrelationID == "" || g.CorrelationID != in.CorrelationID:
		return refusePlan("the grant's correlation is empty or is not the decision's")
	case in.IntentID == "" || in.IntentVersion < 1 || in.IntentNode == "":
		return refusePlan("the decision names no admitted intent at a version")
	}
	return holdsStoredCapabilities(in, g)
}

// holdsStoredCapabilities refuses a decision with no stored plan inputs (A917): a missing input is a refusal, never a plan from a guess. The stored list must hold no empty or repeated
// capability and must name the grant's capability.
func holdsStoredCapabilities(in planInputs, g controller.Grant) error {
	if len(in.Capabilities) == 0 {
		return refusePlan("the decision has no stored plan inputs")
	}
	seen := make(map[string]bool, len(in.Capabilities))
	for _, id := range in.Capabilities {
		if id == "" || seen[id] {
			return refusePlan("the decision's stored capabilities hold an empty or repeated capability")
		}
		seen[id] = true
	}
	if !seen[g.CapabilityID] {
		return refusePlan("the grant's capability is not one the decision planned")
	}
	return nil
}

// recompute plans the capabilities the decision stored from the admitted intent at the decision's version, through the adapter Trust plans with, and keeps the plan document the adapter
// built. The adapter's own refusals (an unregistered or prohibited capability, a graph that gives no plan) are intake.ErrPlanInvalid, which is a refusal here.
func (s planSource) recompute(ctx context.Context, g controller.Grant, in planInputs) (doc contracts.PlanV1, hash string, err error) {
	var built planner.Plan
	adapter := trustport.PlannerAdapter{Registry: s.Registry, Graphs: s.Graphs, Magnitudes: s.Magnitudes, Build: func(reg *execreg.Registry, r planner.PathRequest) (planner.Plan, error) {
		p, err := planner.NewPath(reg, r)
		if err == nil {
			built = p
		}
		return p, err
	}}
	// A step's evidence packet is stored among the facts (intake.EvidencePacketFact) and goes back to the planner as the packet, not as a fact, as the evaluation gave it.
	// A decision that stored one capability may be a continuation (A1258), which the stored inputs do not say. It is planned as one: Trust refused a first evaluation with a gap before any
	// grant, and the plan must still hash to the grant's.
	facts, packet := maps.Clone(in.Facts), in.Facts[intake.EvidencePacketFact]
	delete(facts, intake.EvidencePacketFact)
	out, err := adapter.Plan(ctx, intake.PlanRequest{TenantID: g.TenantID, CorrelationID: in.CorrelationID, IntentID: in.IntentID, IntentVersion: in.IntentVersion, IntentHash: in.IntentHash,
		IntentNode: in.IntentNode, WriteRequired: true, Capabilities: in.Capabilities, PolicyParams: in.PolicyParams, Facts: facts, EvidencePacket: packet, Continuation: len(in.Capabilities) == 1})
	switch {
	case errors.Is(err, intake.ErrPlanInvalid):
		return contracts.PlanV1{}, "", fmt.Errorf("%w: %w", errPlanRefused, err)
	case err != nil:
		return contracts.PlanV1{}, "", fmt.Errorf("cmd/core: the plan source plans: %w", err)
	}
	return built.Document(), out.Hash, nil
}

// stepParamValues reads the plan's params as the plain values the controller hashes: a string, an integer, a boolean or null (plan.v1; never a float).
func stepParamValues(in map[string]contracts.PlanV1StepsItemParamsValue) (map[string]any, error) {
	out := make(map[string]any, len(in))
	for name, raw := range in {
		dec := json.NewDecoder(bytes.NewReader(raw))
		dec.UseNumber()
		var v any
		if err := dec.Decode(&v); err != nil || dec.More() {
			return nil, refusePlan("a param of the plan is not one value")
		}
		if n, ok := v.(json.Number); ok {
			i, err := n.Int64()
			if err != nil {
				return nil, refusePlan("a param of the plan is a number that is not an integer")
			}
			v = i
		}
		switch v.(type) {
		case nil, string, bool, int64:
			out[name] = v
		default:
			return nil, refusePlan("a param of the plan is not a string, an integer, a boolean or null")
		}
	}
	return out, nil
}

// reasonCodeParam is the step parameter that carries the case reason: the key's reason code is read from it (A916).
const reasonCodeParam = "reason_code"

// keyReasonParams is the parameters the key's reason is read from: the step's own, except for a capability that logs a reference on a case. There it is only the reason Trust read from the case record
// and stored with the decision (A2158; PERD 27.2), whatever the step names; with none stored the key has no reason and the step is refused.
func (s planSource) keyReasonParams(capabilityID string, params map[string]any, in planInputs) map[string]any {
	if true || s.LogsReference == "" || capabilityID != s.LogsReference {
		return params
	}
	return map[string]any{reasonCodeParam: in.Facts[intake.CaseReasonFact]}
}

// reasonCatalogue is the pack's case-reason catalogue (`case_reasons`).
type reasonCatalogue interface {
	Has(code string) bool
}

// subjectKindTransaction is the kind of the admitted intent's resolved subject that keys a write that is not governed (A1008): the reference `<vertical>.transaction:<id>`. The vertical is
// never read.
const subjectKindTransaction = "transaction"

// keySubject is the key's subject (A1008, A1007; PERD 27.2). A write that is not governed takes the admitted intent's resolved transaction: the id part of the intent's resource
// reference, split by the contract's one parser, whose kind must be a transaction; no step parameter, whatever its name, stands in for it. A governed write takes the step parameter its
// descriptor's governed_write names (A916). A subject it does not hold refuses the step.
func keySubject(governed bool, subjectParam string, params map[string]any, in planInputs) (string, error) {
	if governed {
		subject, err := stepString(params, subjectParam)
		if err != nil {
			return "", refusePlan("the key's subject: %v", err)
		}
		return subject, nil
	}
	_, kind, id, err := resourceref.Parse(in.SubjectRef)
	if err != nil {
		return "", refusePlan("the key's subject: the admitted intent holds no resolved subject reference")
	}
	if kind != subjectKindTransaction {
		return "", refusePlan("the key's subject: the admitted intent's resolved subject is not a transaction")
	}
	return id, nil
}

// formKeyFields forms the PERD 27.2 inputs the plan source holds (A916): the subject is the one keySubject gave, the logical action the grant's capability, the reason code the case reason
// the step names and the pack lists, the policy scope the decision's policy id (never its version), and the logical resolution epoch the investigation's persisted one, in decimal. The
// tenant and the principal are the grant's, and the attempt is no field. A field it does not hold refuses the step and gives no key fields (fail closed).
func formKeyFields(capabilityID, subject string, params map[string]any, in planInputs, reasons reasonCatalogue) (controller.KeyFields, error) {
	var none controller.KeyFields
	if capabilityID == "" {
		return none, refusePlan("the grant names no capability, so the key has no logical action")
	}
	if subject == "" {
		return none, refusePlan("the key has no subject")
	}
	reason, err := stepString(params, reasonCodeParam)
	if err != nil {
		return none, refusePlan("the key's reason code: %v", err)
	}
	if reasons == nil || !reasons.Has(reason) {
		return none, refusePlan("the key's reason code is not a case reason of the pack")
	}
	if in.PolicyID == "" {
		return none, refusePlan("the decision names no policy id, so the key has no policy scope")
	}
	if in.LogicalResolutionEpoch == nil || *in.LogicalResolutionEpoch < 0 {
		return none, refusePlan("the investigation's epoch is not held, so the key has no logical resolution epoch")
	}
	return controller.KeyFields{SubjectRef: subject, LogicalAction: capabilityID, ReasonCode: reason, PolicyScope: in.PolicyID, LogicalResolutionEpoch: strconv.FormatInt(*in.LogicalResolutionEpoch, 10)}, nil
}

// stepString is the non-empty string value of a step parameter by name; an empty name, an absent parameter, an empty value and a value of another kind are errors.
func stepString(params map[string]any, name string) (string, error) {
	if name == "" {
		return "", errors.New("no parameter is named")
	}
	v, ok := params[name].(string)
	if !ok || v == "" {
		return "", fmt.Errorf("parameter %q is not a non-empty string of the step", name)
	}
	return v, nil
}
