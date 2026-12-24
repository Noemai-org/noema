package main

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"time"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/plangraphs"
	trustport "github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trust"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trustpack"
	"github.com/Noemai-org/noema/services/core/platform/packdoc"
)

// compose_plansource_build.go composes the plan source of the write path (STM-01; A1047; REQ-STM-001, REQ-EXE-001, REQ-PLN-002; INV-03, INV-12, INV-14, AGENT-16) from the verified pack, each
// tenant's own Execution login and the two bounds the settings give (NOEMA_PLAN_TEXT_MAX_BYTES and NOEMA_TRUST_DB_TIMEOUT_MS). Without one of them, or without the pack, nothing is built and
// the write path names the gap. The step facts are read from the pack's capability descriptors as they are today (v2); a pack that carries v3 descriptors is read by compose_plansource_facts.go.

var errPlanBuild = errors.New("cmd/core: the plan source cannot be built from the pack")

// v2StepFacts is planStepFactsReader over the v2 descriptors of the verified pack. A capability is plannable when it is not prohibited; the Dispatcher refuses what it cannot route.
type v2StepFacts struct {
	byID map[string]contracts.CapabilityDescriptorV2
}

var _ planStepFactsReader = v2StepFacts{}

// stepFactsFromPackV2 reads the pack's `capabilities` as v2 descriptors. An unreadable list, a repeated id and an empty list are an error.
func stepFactsFromPackV2(pack []byte) (planStepFactsReader, error) {
	var doc struct {
		Capabilities []contracts.CapabilityDescriptorV2 `json:"capabilities"`
	}
	if json.Unmarshal(pack, &doc) != nil || len(doc.Capabilities) == 0 {
		return nil, errPlanBuild
	}
	by := make(map[string]contracts.CapabilityDescriptorV2, len(doc.Capabilities))
	for _, d := range doc.Capabilities {
		id := string(d.CapabilityId)
		if _, dup := by[id]; id == "" || dup {
			return nil, errPlanBuild
		}
		by[id] = d
	}
	return v2StepFacts{byID: by}, nil
}

// StepFacts gives the facts of the capability's descriptor. No descriptor, a cancelled context and a descriptor with no positive timeout are an error: there is no default timeout.
func (f v2StepFacts) StepFacts(ctx context.Context, capabilityID string) (planStepFacts, error) {
	if ctx.Err() != nil {
		return planStepFacts{}, errStepFacts
	}
	d, ok := f.byID[capabilityID]
	if !ok || d.Limits == nil || d.Limits.TimeoutMs <= 0 {
		return planStepFacts{}, errStepFacts
	}
	return planStepFacts{AdapterExists: !d.Prohibited, TimeoutMS: d.Limits.TimeoutMs,
		Conditional: d.ConcurrencyControl != nil && *d.ConcurrencyControl == contracts.EnumsV1ConcurrencyControlCONDITIONALWRITE}, nil
}

// caseReasons is the pack's case-reason catalogue.
type caseReasons map[string]bool

func (c caseReasons) Has(code string) bool { return c[code] }

// reasonsFromPack reads `case_reasons` of the pack. An empty catalogue is an error: a step whose reason the pack does not list is refused, so none would plan.
func reasonsFromPack(pack []byte) (reasonCatalogue, error) {
	var doc struct {
		Reasons []struct {
			Code string `json:"code"`
		} `json:"case_reasons"`
	}
	if json.Unmarshal(pack, &doc) != nil || len(doc.Reasons) == 0 {
		return nil, errPlanBuild
	}
	out := caseReasons{}
	for _, r := range doc.Reasons {
		out[r.Code] = true
	}
	return out, nil
}

// reasonsOfPack is the case-reason catalogue of one served pack (A1397). A pack that declares no `case_reasons` at all has a catalogue that lists none, so a step of it that names a case reason is
// refused as one the pack does not list (formKeyFields); a pack that declares the list keeps reasonsFromPack's rule, and an empty list is still an error.
func reasonsOfPack(pack []byte) (reasonCatalogue, error) {
	var doc map[string]json.RawMessage
	if json.Unmarshal(pack, &doc) != nil {
		return nil, errPlanBuild
	}
	if _, declared := doc["case_reasons"]; !declared {
		return caseReasons{}, nil
	}
	return reasonsFromPack(pack)
}

// packStepFacts reads the step facts from the pack's descriptors at v3 when the pack is a pack.v2 (they carry `governed_write` and the adapter binding; compose_plansource_facts.go), and from its v2
// descriptors otherwise. Which one is the pack's own major, never a setting.
func packStepFacts(pack *trustpack.Pack, bytes []byte) (planStepFactsReader, error) {
	if ds, ok := pack.DescriptorsV3(); ok {
		f, err := stepFactsFromDescriptors(ds)
		if err != nil {
			return nil, errPlanBuild
		}
		return f, nil
	}
	return stepFactsFromPackV2(bytes)
}

// composePlanSource builds the plan source, or returns nil and no error when an input is absent (the caller names the gap). A present input that cannot be applied is an error. With several
// served packs each pack recomputes the plans of its own capabilities (A1397).
func composePlanSource(in writePathIn) (planRecomputer, error) {
	if in.Parts == nil || len(in.Parts.ExecutionPools) == 0 {
		return nil, nil
	}
	textRaw, dbRaw := in.Env.Getenv(EnvPlanTextMaxBytes), in.Env.Getenv(EnvTrustDBTimeout)
	if textRaw == "" || dbRaw == "" {
		return nil, nil
	}
	packs, err := servedPacks(in.Env, in.Pack, in.Components.PackSets)
	if err != nil {
		return nil, err
	}
	if len(packs) == 0 {
		return nil, nil
	}
	text, err := strconv.Atoi(textRaw)
	if err != nil || text < 1 {
		return nil, errors.New("cmd/core: " + EnvPlanTextMaxBytes + " must be a positive whole number")
	}
	timeout, err := recorderSettingMS(in.Env, EnvTrustDBTimeout)
	if err != nil {
		return nil, err
	}
	all := make([]packPlans, 0, len(packs))
	for _, pack := range packs {
		src, err := planSourceOfPack(in, pack, text, timeout)
		if err != nil {
			return nil, err
		}
		caps, err := capabilityIDsOf(pack)
		if err != nil {
			return nil, err
		}
		all = append(all, packPlans{caps: caps, src: src})
	}
	return routePlans(all)
}

// capabilityIDsOf is the ids of the capabilities the pack declares, at v3 when it carries those descriptors and at v2 otherwise.
func capabilityIDsOf(pack *trustpack.Pack) ([]string, error) {
	if ds, ok := pack.DescriptorsV3(); ok {
		out := make([]string, len(ds))
		for i := range ds {
			out[i] = string(ds[i].CapabilityId)
		}
		return out, nil
	}
	var doc struct {
		Capabilities []contracts.CapabilityDescriptorV2 `json:"capabilities"`
	}
	if json.Unmarshal(pack.PackBytes(), &doc) != nil {
		return nil, errPlanBuild
	}
	out := make([]string, len(doc.Capabilities))
	for i, d := range doc.Capabilities {
		out[i] = string(d.CapabilityId)
	}
	return out, nil
}

// planSourceOfPack is the plan source over one pack's step facts, case reasons, graphs and registry.
func planSourceOfPack(in writePathIn, pack *trustpack.Pack, text int, timeout time.Duration) (*planSource, error) {
	bytes := pack.PackBytes()
	facts, err := packStepFacts(pack, bytes)
	if err != nil {
		return nil, err
	}
	reasons, err := reasonsOfPack(bytes)
	if err != nil {
		return nil, err
	}
	reg, err := pack.Registry()
	if err != nil {
		return nil, errPlanBuild
	}
	plans, err := pack.NodePlans()
	if err != nil {
		return nil, errPlanBuild
	}
	pools := trustport.PoolsOf(in.Parts.ExecutionPools)
	intents, err := trustport.NewStoredIntents(pools, bytes, timeout)
	if err != nil {
		return nil, errPlanBuild
	}
	intents = intents.WithOwnCapability(pack.OwnCapability) // GW1 (A1390): the plan source reads the intent as Trust did
	docs, err := newPoolDocuments(pools, timeout)
	if err != nil {
		return nil, errPlanBuild
	}
	handoff, err := packdoc.HandoffOf(bytes)
	if err != nil {
		return nil, errPlanBuild
	}
	inputs := planInputsOver(in.Parts.ExecutionPools)
	pins, _ := inputs.(handoffPinsReader)
	graphs := plangraphs.Adapter{Pack: packPlanGraphs{plans: plans}, Intents: storedSlots{Intents: intents, Docs: docs}, Contexts: planContextsFromRequest{}, MaxTextBytes: text}
	return &planSource{Inputs: inputs, Graphs: withHandoffGraph(graphs, handoff.Deliveries()), Registry: reg, Facts: facts, Reasons: reasons, Magnitudes: newPackMagnitudes(pack), Handoffs: handoffPlans{Declared: handoff, Pins: pins}}, nil
}
