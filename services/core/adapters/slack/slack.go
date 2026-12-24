// Package slack is the handoff connector for one Slack channel (CON-14). Red stub: only the shape the tests compile against.
package slack

import (
	"errors"
	"time"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/connectorsdk"
)

// Config is one tenant's channel. Nothing has a default: a missing value is refused (AGENT-16).
type Config struct {
	Tenant contracts.CommonV1TenantId
	// BaseURL is the root of the web API and Host the one host it may be on. Synthetic allows plain http, for the simulator only.
	BaseURL, Host string
	Synthetic     bool
	// Team, Channel, BotID and BotUser name the one workspace, channel and author. Bind checks the author against auth.test of the posting credential.
	Team, Channel, BotID, BotUser string
	// PostTokenFile holds the credential that may only post, ReadTokenFile the one that may only read the channel's history (INV-38). They are read at each use.
	PostTokenFile, ReadTokenFile string
	Timeout                      time.Duration
	MaxAnswerBytes               int64
	// PageLimit is how many messages one read asks for, MaxPages how many pages one lookup reads, and Lookback how far back it looks. A lookup that needs more is incomplete, never an absence.
	PageLimit, MaxPages int
	Lookback            time.Duration
	Clock               clock.Clock
}

// New is not built yet.
func New(Config) (*connectorsdk.Engine, error) { return nil, errors.New("slack: not built") }
