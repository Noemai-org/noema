package main

// compose_steps.go builds the steps that carry a matter to a person in the enterprise's own work system (EXE-16; A1893, A1255; REQ-EXE-006, REQ-EXE-011, REQ-TRU-010; INV-03, INV-14, AGENT-02).
// Which capability a step is comes from the served pack's archetype_bindings and never from a name in the code. A pack that lacks one of the three has no such steps: nothing is started and
// nothing is asked for, and the matter stays with the person who opens it in the console.

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"

	"github.com/Noemai-org/noema/services/core/execution/binding"
	"github.com/Noemai-org/noema/services/core/execution/bridge"
	"github.com/Noemai-org/noema/services/core/execution/controller"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/orchestrator"
	trustport "github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trust"
	"github.com/Noemai-org/noema/services/core/platform/packdoc"
	"github.com/Noemai-org/noema/services/core/workflows"
)

// stepCapabilities is the capability of each step, by the pack's own binding.
type stepCapabilities struct{ Create, Route, Evidence string }

// stepCapabilitiesOf reads the three from the pack. They come together or not at all: each must be a write the case connector carries, which is what caseBindings says of the deployment's case source.
// With one that has no archetype, no binding, or a binding of another system, the steps would stop half way, after a write.
func stepCapabilitiesOf(env Env, pack []byte) (stepCapabilities, error) {
	var out stepCapabilities
	steps := []struct {
		kind packdoc.Archetype
		to   *string
	}{{packdoc.CreateWorkItem, &out.Create}, {packdoc.RouteWorkItem, &out.Route}, {packdoc.AppendEvidence, &out.Evidence}}
	for _, s := range steps {
		id, err := packdoc.CapabilityOf(pack, s.kind)
		if errors.Is(err, packdoc.ErrArchetypeUnbound) {
			return stepCapabilities{}, nil
		}
		if err != nil {
			return stepCapabilities{}, fmt.Errorf("cmd/core: the pack's archetype bindings: %w", err)
		}
		*s.to = id
	}
	var doc struct {
		Capabilities []contracts.CapabilityDescriptorV3 `json:"capabilities"`
	}
	if err := json.Unmarshal(pack, &doc); err != nil {
		return stepCapabilities{}, errors.New("cmd/core: a served pack's capabilities cannot be read")
	}
	table, err := caseBindings(doc.Capabilities, env.Getenv(EnvEvidenceSourceCase))
	if err != nil {
		return stepCapabilities{}, err
	}
	for _, s := range steps {
		if _, err := table.Resolve(*s.to, nil); errors.Is(err, binding.ErrUnmapped) {
			return stepCapabilities{}, nil
		}
	}
	return out, nil
}

// declaredIDsOf is the capabilities the pack declares.
func declaredIDsOf(raw []byte) ([]string, error) {
	var f struct {
		Capabilities []struct {
			ID string `json:"capability_id"`
		} `json:"capabilities"`
	}
	if err := json.Unmarshal(raw, &f); err != nil {
		return nil, errors.New("cmd/core: a served pack's capabilities cannot be read")
	}
	out := make([]string, 0, len(f.Capabilities))
	for _, c := range f.Capabilities {
		out = append(out, c.ID)
	}
	return out, nil
}

// plannedSteps is what the start of the steps needs: Trust, and the capability of the first write ("" when the pack does not bind all three).
type plannedSteps struct {
	trust  stepDecider
	create string
}

// stepParts are what the activities of the steps are made of.
type stepParts struct {
	Controllers  map[string]*controller.Controller // each tenant's own (INV-11)
	Reader       workflows.CaseReader
	Trust        stepDecider
	Capabilities stepCapabilities
	Ends         workflows.InvestigationEnds
	// Sessions and Verifier ask Outcome for each write's verdict. Without a verifier the steps stop at the first verdict they need.
	Sessions trustport.RouteSessions
	Verifier orchestrator.Verifier
	Log      *slog.Logger
}

// stepActivities builds the activities whole, or gives an error that names the missing part and no activities.
func stepActivities(p stepParts) (*workflows.EscalateActivities, error) {
	for _, part := range []struct {
		name   string
		absent bool
	}{{"Controllers", len(p.Controllers) == 0}, {"Reader", p.Reader == nil}, {"Trust", p.Trust == nil}, {"Ends", p.Ends == nil}, {"Sessions", p.Verifier != nil && p.Sessions == nil}} {
		if part.absent {
			return nil, fmt.Errorf("cmd/core: the step activities need %s", part.name)
		}
	}
	exec := make(tenantGrantExecutor, len(p.Controllers))
	for tenant, ctl := range p.Controllers {
		if ctl == nil {
			return nil, errors.New("cmd/core: the step activities need Controllers")
		}
		exec[tenant] = loggedExecutor{inner: bridge.GrantExecutor{Controller: ctl}, log: p.Log}
	}
	issuer, err := newRouteGrantIssuer(routeDecider{p.Trust}, p.Capabilities.Route)
	if err != nil {
		return nil, err
	}
	acts := &workflows.EscalateActivities{Executor: exec, Reader: p.Reader, Issuer: issuer, Evidence: evidenceGrantIssuer{trust: p.Trust, capability: p.Capabilities.Evidence}, Ends: p.Ends}
	if p.Verifier != nil {
		acts.Verifier = loggedVerifier{inner: grantVerifier{sessions: p.Sessions, verifier: p.Verifier}, log: p.Log}
	}
	return acts, nil
}
