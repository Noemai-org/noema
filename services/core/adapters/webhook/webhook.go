// Package webhook is the handoff connector for one signed webhook (CON-15). Red stub: only the shape the tests compile against.
package webhook

import (
	"errors"
	"time"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/connectorsdk"
)

// Absence is what the receiver's operator declares, and what a proof of absence rests on. A nil Absence means nothing is declared and absence is never proven.
type Absence struct {
	// ReplayWindow is the longest age of a signature the receiver still accepts. A delivery older than that can never land.
	ReplayWindow time.Duration
	// StatusLag is the longest time between taking a delivery and showing it in the status; 0 says the status shows it at once.
	StatusLag time.Duration
	// SoleSender says that no other process signs deliveries for these handoffs.
	SoleSender bool
}

// Config is one tenant's receiver. Nothing has a default: a missing value is refused (AGENT-16).
type Config struct {
	Tenant contracts.CommonV1TenantId
	// BaseURL is the root of the receiver's routes and Host the one host it may be on. Synthetic allows plain http and a private address, for the simulator only.
	BaseURL, Host string
	Synthetic     bool
	// System and Account are what the receiver says it is; Bind and every status answer are checked against them.
	System, Account string
	// SigningSecretFile signs our deliveries, ReceiptSecretFile verifies the receiver's answers, StatusTokenFile may only read the status (INV-38). They are read at each use.
	SigningSecretFile, ReceiptSecretFile, StatusTokenFile string
	Timeout                                               time.Duration
	MaxAnswerBytes                                        int64
	Absence                                               *Absence
	Clock                                                 clock.Clock
}

// New is not built yet.
func New(Config) (*connectorsdk.Engine, error) { return nil, errors.New("webhook: not built") }
