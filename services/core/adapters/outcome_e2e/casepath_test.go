package outcomee2e_test

// The case path of this harness is the generic one the composition builds (execution/casesource, EXE-16): the ConnectorDispatcher and the ConnectorRevalidator over the case connector, bound by the
// shipped pack's own descriptors.

import (
	"encoding/json"
	"os"
	"testing"

	"github.com/Noemai-org/noema/services/core/adapters"
	"github.com/Noemai-org/noema/services/core/adapters/caseconnector"
	"github.com/Noemai-org/noema/services/core/execution/binding"
	"github.com/Noemai-org/noema/services/core/execution/casesource"
	"github.com/Noemai-org/noema/services/core/execution/controller"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/packdoc"
)

const (
	capCreate = "fin.cap.create_escalation_case"
)

const fintechPack = "../../../../packs/fintech_v1.json"

// casePath is the two ports of the Execution side over one client of the case system. Without records, a write of a record is refused.
func casePath(t testing.TB, cases adapters.Case, records adapters.CaseRecords, clk clock.Clock) (controller.Dispatcher, controller.Revalidator) {
	t.Helper()
	site := casesource.Over(caseconnector.System{Case: cases, Records: records, Clock: clk}, casesource.Served{Bindings: bindingsOf(), Finished: func(string) packdoc.FinishedStatuses { return packdoc.FinishedStatuses{} }})
	d, err := site.Dispatcher()
	if err != nil {
		t.Fatal(err)
	}
	r, err := site.Revalidator()
	if err != nil {
		t.Fatal(err)
	}
	return d, r
}

// bindingsOf is the shipped pack's bindings of its writes that are not governed.
func bindingsOf() *binding.Table {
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
