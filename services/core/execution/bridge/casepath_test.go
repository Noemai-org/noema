package bridge_test

// The case path of these tests is the generic one the composition builds (execution/casesource, EXE-16): the ConnectorDispatcher and the ConnectorRevalidator over the case connector, bound by the
// shipped pack's own descriptors. The complaint capability has no binding in the pack and gets none; its connector command is tested here with a SYNTHETIC binding that exists in these tests only.

import (
	"context"
	"encoding/json"
	"os"
	"time"

	"github.com/Noemai-org/noema/services/core/adapters"
	"github.com/Noemai-org/noema/services/core/adapters/caseconnector"
	"github.com/Noemai-org/noema/services/core/execution/binding"
	"github.com/Noemai-org/noema/services/core/execution/casesource"
	"github.com/Noemai-org/noema/services/core/execution/controller"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/packdoc"
)

// The capabilities of the shipped pack, by its own archetype bindings.
var (
	capCreate    = boundTo("CREATE_WORK_ITEM")
	capRoute     = boundTo("ROUTE_WORK_ITEM")
	capEvidence  = boundTo("APPEND_EVIDENCE")
	capComplaint = boundTo("LOG_REFERENCE")
)

const (
	factCaseStatus        = "case_status"
	factOpenCases         = "open_cases"
	factExistingComplaint = "existing_complaint_reference"
)

var (
	shippedBindings   = bindingsOf(false)
	syntheticBindings = bindingsOf(true)
	caseClock         = clock.NewManual(time.Date(2026, 12, 24, 9, 0, 0, 0, time.UTC))
)

// boundTo is the capability the shipped pack binds to the archetype.
func boundTo(archetype string) string {
	raw, err := os.ReadFile(fintechPack)
	if err != nil {
		panic(err)
	}
	var pack struct {
		Bindings []struct {
			Capability string `json:"capability_id"`
			Archetype  string `json:"archetype"`
		} `json:"archetype_bindings"`
	}
	if err := json.Unmarshal(raw, &pack); err != nil {
		panic(err)
	}
	for _, b := range pack.Bindings {
		if b.Archetype == archetype {
			return b.Capability
		}
	}
	panic("the shipped pack binds nothing to " + archetype)
}

// bindingsOf is the shipped pack's bindings of its writes that are not governed and, when asked, the synthetic one of the complaint.
func bindingsOf(withComplaint bool) *binding.Table {
	raw, err := os.ReadFile(fintechPack)
	if err != nil {
		panic(err)
	}
	var pack struct {
		Capabilities []contracts.CapabilityDescriptorV3 `json:"capabilities"`
	}
	if err := json.Unmarshal(raw, &pack); err != nil {
		panic(err)
	}
	var bound []binding.Descriptor
	for i := range pack.Capabilities {
		d := &pack.Capabilities[i]
		if withComplaint && string(d.CapabilityId) == capComplaint {
			if d.AdapterBinding != nil {
				panic("the shipped pack binds the complaint now")
			}
			d.AdapterBinding = &contracts.CapabilityDescriptorV3AdapterBinding{ConnectorRef: "fin_case_system", Command: "log_complaint", ParamMap: map[string]string{"case_id": "case_id"}}
		}
		if d.AdapterBinding == nil || d.GovernedWrite != nil {
			continue
		}
		b, err := binding.FromDescriptor(d)
		if err != nil {
			panic(err)
		}
		bound = append(bound, b)
	}
	table, err := binding.New(bound)
	if err != nil {
		panic(err)
	}
	return table
}

type caseDispatcher struct {
	Case    adapters.Case
	Records adapters.CaseRecords
	Table   *binding.Table
}

func (d caseDispatcher) Dispatch(ctx context.Context, req controller.DispatchRequest) controller.TransportResult {
	table := d.Table
	if table == nil {
		table = syntheticBindings
	}
	out, err := casesource.Over(caseconnector.System{Case: d.Case, Records: d.Records, Clock: caseClock}, casesource.Served{Bindings: table}).Dispatcher()
	if err != nil {
		panic(err)
	}
	return out.Dispatch(ctx, req)
}

// noneDeclared is a pack that declares no finished status.
func noneDeclared(string) packdoc.FinishedStatuses { return packdoc.FinishedStatuses{} }

type caseRevalidator struct {
	Case     adapters.Case
	Records  adapters.CaseRecords
	Finished func(string) packdoc.FinishedStatuses
	Table    *binding.Table
}

func (r caseRevalidator) Revalidate(ctx context.Context, g controller.Grant, step controller.PlanStep) (controller.Revalidation, error) {
	table := r.Table
	if table == nil {
		table = syntheticBindings
	}
	if r.Finished == nil {
		r.Finished = noneDeclared
	}
	out, err := casesource.Over(caseconnector.System{Case: r.Case, Records: r.Records, Clock: caseClock}, casesource.Served{Bindings: table, Finished: r.Finished}).Revalidator()
	if err != nil {
		panic(err)
	}
	return out.Revalidate(ctx, g, step)
}
