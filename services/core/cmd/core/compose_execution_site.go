package main

// The case Site of the Execution side (A707, A1037, A1045, A1893; REQ-EXE-003, REQ-EXE-006, REQ-EXE-011, REQ-STM-001; INV-03, INV-14, INV-19, AGENT-16): the generic Dispatcher and Revalidator,
// built by execution/casesource, which may import the client where cmd/core may not (A949), over the bindings and the finished statuses of the packs the deployment serves.

import (
	"errors"
	"fmt"

	"github.com/Noemai-org/noema/services/core/execution/binding"
	"github.com/Noemai-org/noema/services/core/execution/casesource"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/trust/packset"
)

// errCaseConnectors stops the build: the served packs bind the writes of the one case system to two connectors, and there is one client.
var errCaseConnectors = errors.New("cmd/core: the served packs name two connectors for the one case system")

// completeCaseSeams fills the Dispatcher and the Revalidator seams that are still nil. A seam that was given is kept, and with both given nothing is read. With no case setting it changes nothing
// and names nothing (the Execution side's own gap text stays). With some it returns fixed text naming the missing ones, and builds no stand-in. With both, the case system must be named as an
// evidence source (NOEMA_EVIDENCE_SOURCE_CASE), because a binding and a status word belong to a system: without the name it is a named gap. A setting that cannot be applied is an error that names
// it (AGENT-13). It runs before the governed route is put in front of the case seams.
func completeCaseSeams(env Env, src PackSource, sets map[string]packset.Set, clk clock.Clock, s writePathSeams) (writePathSeams, []string, error) {
	if s.Dispatcher != nil && s.Revalidator != nil {
		return s, nil, nil
	}
	source := env.Getenv(EnvEvidenceSourceCase)
	site, missing, err := casesource.Build(env.Getenv, clk, func() (casesource.Served, error) { return servedWork(env, src, sets, source) })
	if err != nil {
		return s, nil, err
	}
	if site != nil && source == "" {
		site, missing = nil, []string{EnvEvidenceSourceCase}
	}
	var gaps []string
	for _, n := range missing {
		gaps = append(gaps, "execution: "+n+" missing")
	}
	if site == nil {
		return s, gaps, nil
	}
	if s.Dispatcher == nil {
		if s.Dispatcher, err = site.Dispatcher(); err != nil {
			return s, nil, err
		}
	}
	if s.Revalidator == nil {
		if s.Revalidator, err = site.Revalidator(); err != nil {
			return s, nil, err
		}
	}
	return s, nil, nil
}

// servedWork is what every served pack says about the case system behind the evidence source: its bindings, once each, and its finished statuses by capability. Two packs that disagree stop the
// build (INV-19).
func servedWork(env Env, src PackSource, sets map[string]packset.Set, source string) (casesource.Served, error) {
	if source == "" {
		return casesource.Served{}, nil
	}
	packs, err := servedPacks(env, src, sets)
	if err != nil {
		return casesource.Served{}, err
	}
	raws := make([][]byte, len(packs))
	for i, p := range packs {
		raws[i] = p.PackBytes()
	}
	finished, err := finishedByCapability(raws, source)
	if err != nil {
		return casesource.Served{}, err
	}
	ds, err := unionDescriptors(packs)
	if err != nil {
		return casesource.Served{}, err
	}
	table, err := caseBindings(ds, source)
	if err != nil {
		return casesource.Served{}, err
	}
	return casesource.Served{Bindings: table, Finished: finished}, nil
}

// caseBindings is the bindings of the writes that belong to the case system: they are read back from its source and are not governed (a governed write has its own connector,
// compose_governed_route.go). A capability with no binding, one that is prohibited and one of another system are not in the table, so nothing is ever sent for them here.
func caseBindings(ds []contracts.CapabilityDescriptorV3, source string) (*binding.Table, error) {
	var bound []binding.Descriptor
	for i := range ds {
		v := ds[i].Verification
		if ds[i].AdapterBinding == nil || ds[i].GovernedWrite != nil || ds[i].Prohibited || v == nil || string(v.Source) != source {
			continue
		}
		d, err := binding.FromDescriptor(&ds[i])
		if err != nil {
			return nil, fmt.Errorf("cmd/core: the binding of a capability descriptor: %w", err)
		}
		if len(bound) > 0 && bound[0].ConnectorRef != d.ConnectorRef {
			return nil, errCaseConnectors
		}
		bound = append(bound, d)
	}
	table, err := binding.New(bound)
	if err != nil {
		return nil, fmt.Errorf("cmd/core: the binding table: %w", err)
	}
	return table, nil
}

// appendNewGaps adds the lines of each list that the gaps do not hold yet, in order: the case settings are named by the case Site and by the verifier, and a line is named once.
func appendNewGaps(gaps []string, lists ...[]string) []string {
	have := make(map[string]bool, len(gaps))
	for _, g := range gaps {
		have[g] = true
	}
	for _, l := range lists {
		for _, g := range l {
			if !have[g] {
				have[g] = true
				gaps = append(gaps, g)
			}
		}
	}
	return gaps
}
