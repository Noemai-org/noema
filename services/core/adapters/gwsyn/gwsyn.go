// Package gwsyn is the connector and read source of the benchmark-only synthetic governed-write pack (A964, A1117): the native connector with this folder's binding. Entries and holds live
// on the synthetic ledger, records on the synthetic record system. No release of a hold is bound, so none can be sent. SYNTHETIC.
//
// May import: adapters/native, internal/contracts and platform/sourceread.
package gwsyn

import (
	_ "embed"

	"github.com/Noemai-org/noema/services/core/adapters/native"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
)

//go:embed binding.json
var binding []byte

// New is the connector for one tenant over the two targets.
func New(tenant contracts.CommonV1TenantId, ledger, records native.Target) (*native.Connector, error) {
	b, err := native.ParseBinding(binding)
	if err != nil {
		return nil, err
	}
	return native.New(tenant, b, map[string]native.Target{"ledger": ledger, "records": records})
}
