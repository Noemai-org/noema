// Package acctprofile is the SYNTHETIC profile evidence source of the acct pack (A1117): the native connector with a binding that reads the profile entity from the synthetic record system
// and binds no command, so it writes nothing. A contact value never leaves it: only the state, whether the contact was updated and the kind of channel.
//
// May import: adapters/native and internal/contracts.
package acctprofile

import (
	_ "embed"

	"github.com/Noemai-org/noema/services/core/adapters/native"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
)

//go:embed binding.json
var binding []byte

// New is the source for one tenant. profile needs a read credential only.
func New(tenant contracts.CommonV1TenantId, profile native.Target) (*native.Connector, error) {
	b, err := native.ParseBinding(binding)
	if err != nil {
		return nil, err
	}
	profile.WriteTokenFile = ""
	return native.New(tenant, b, map[string]native.Target{"profile": profile})
}
