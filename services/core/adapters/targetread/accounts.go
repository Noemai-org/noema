package targetread

import (
	"context"
	"errors"
	"net/http"

	"github.com/Noemai-org/noema/services/core/adapters"
)

// CoreBank is the account system's REST API, read with a read-only user whose password is in a file.
type CoreBank struct{ BaseURL, Tenant, User, PasswordFile string }

// AccountsConfig configures NewAccounts.
type AccountsConfig struct {
	Tenant, RefPrefix, DataSource string
	Identity                      Source
	Core                          CoreBank
	Accounts                      map[string]int64 // account reference -> the account system's own id, from the seed
	HTTP                          *http.Client
}

// Accounts answers adapters.Transactions, adapters.Ledger and Owner.
type Accounts struct{}

var errNotBuilt = errors.New("targetread: accounts not built")

// NewAccounts is not built.
func NewAccounts(AccountsConfig) (*Accounts, error) { return &Accounts{}, nil }

// FindCandidates is not built.
func (a *Accounts) FindCandidates(context.Context, adapters.Scope, adapters.TransactionQuery) (adapters.CandidatePage, error) {
	return adapters.CandidatePage{}, errNotBuilt
}

// LedgerEntries is not built.
func (a *Accounts) LedgerEntries(context.Context, adapters.Scope, string) (adapters.LedgerRead, error) {
	return adapters.LedgerRead{}, errNotBuilt
}

// Owns is not built.
func (a *Accounts) Owns(context.Context, adapters.Scope, string) (bool, error) { return false, errNotBuilt }
