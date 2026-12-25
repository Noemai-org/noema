// Package slack is the handoff connector for one Slack channel (CON-14; A1870 to A1873, A1877, A1881, A1889; REQ-CAP-007, REQ-EXE-010, REQ-OPS-006; INV-07, INV-37, INV-38; AGENT-07, AGENT-08,
// AGENT-13, AGENT-21). It is a Target of the connector SDK's engine: chat.postMessage sends one message with one opaque reference in its metadata, and conversations.history of the one
// configured channel is the independent read that says whether the message is there.
//
// What it cannot do: it cannot prove absence. History can lag, can be cut and is bounded, and the target gives no in-flight horizon, so a message that is not found is NOT_YET_KNOWN and
// nothing is resent. It implements no AbsenceProver. Tested against a simulator only (A1877).
//
// May import: the standard library, internal/contracts, platform/clock and platform/connectorsdk.
package slack

import (
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/connectorsdk"
)

// Command is the one command the connector serves.
const Command = "deliver_handoff"

// unboundedSeconds is the longest the contract allows. The target documents no lag bound and no in-flight horizon; the contract requires a number, so the largest one is stated.
const unboundedSeconds int64 = 31536000

// maxPageLimit is the target's own documented maximum of messages in one page.
const maxPageLimit = 999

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

// ErrConfig is a configuration that is missing something or names something it may not. It never holds a credential.
var ErrConfig = errors.New("slack: the configuration is not complete or not allowed")

var idRe = regexp.MustCompile(`\A[A-Z][A-Z0-9]{1,31}\z`)

func (c Config) check() error {
	for _, id := range []string{c.Team, c.Channel, c.BotID, c.BotUser} {
		if !idRe.MatchString(id) {
			return fmt.Errorf("%w: the team, channel, bot and bot user are IDs of the workspace", ErrConfig)
		}
	}
	if c.PostTokenFile == "" || c.ReadTokenFile == "" || c.PostTokenFile == c.ReadTokenFile {
		return fmt.Errorf("%w: two different credential files are required", ErrConfig)
	}
	if c.Timeout <= 0 || c.MaxAnswerBytes <= 0 || c.PageLimit < 1 || c.PageLimit > maxPageLimit || c.MaxPages < 1 || c.Lookback <= 0 || c.Clock == nil {
		return fmt.Errorf("%w: the timeout, answer size, page limit, page count, lookback and clock are required", ErrConfig)
	}
	return nil
}

// address checks the base URL against the configured host. https is required outside the simulator.
func address(base, host string, synthetic bool) (*url.URL, error) {
	u, err := url.Parse(base)
	if err != nil || host == "" || u.Host != host || u.User != nil || u.RawQuery != "" || u.Fragment != "" || (u.Scheme != "https" && (u.Scheme != "http" || !synthetic)) {
		return nil, fmt.Errorf("%w: the address must be https on the configured host", ErrConfig)
	}
	u.Path = strings.TrimRight(u.Path, "/")
	return u, nil
}

// New builds the connector. It sends nothing; Bind must succeed before the first apply.
func New(cfg Config) (*connectorsdk.Engine, error) {
	if err := cfg.check(); err != nil {
		return nil, err
	}
	base, err := address(cfg.BaseURL, cfg.Host, cfg.Synthetic)
	if err != nil {
		return nil, err
	}
	t := &target{cfg: cfg, api: newClient(base, cfg.Timeout, cfg.MaxAnswerBytes), sent: map[string]dispatch{}}
	return connectorsdk.New(connectorsdk.Config{Tenant: cfg.Tenant, Expect: connectorsdk.Identity{System: cfg.Host, Tenant: identity(cfg.Team, cfg.Team, cfg.BotID, cfg.BotUser)},
		Description: description(cfg.Synthetic), Commands: map[string]connectorsdk.Command{Command: {Plan: plan}}, Clock: cfg.Clock}, t)
}

// description states only what the target's documentation gives: no deduplication, no atomicity, no lag bound, no per-original rule; messages can be deleted, and anyone who may remove messages
// writes the same state.
func description(synthetic bool) contracts.ActionConnectorV1DescribeResponse {
	lag := unboundedSeconds
	clk := contracts.ActionConnectorV1DescribeResponseTimeSemanticsClockSYSTEMUTC
	if synthetic {
		clk = contracts.ActionConnectorV1DescribeResponseTimeSemanticsClockSYNTHETIC
	}
	return contracts.ActionConnectorV1DescribeResponse{SchemaVersion: connectorsdk.ContractVersion, Operation: "describe", Kind: "response",
		Commands: []contracts.ActionConnectorV1DescribeResponseCommandsItem{{Command: Command, Atomic: false, DedupScope: contracts.ActionConnectorV1DescribeResponseCommandsItemDedupScopeNONE,
			DedupWindowSeconds: 0, PerOriginalRule: contracts.ActionConnectorV1DescribeResponseCommandsItemPerOriginalRuleNONE}},
		InFlightHorizonSeconds: unboundedSeconds,
		StatusRead:             contracts.ActionConnectorV1DescribeResponseStatusRead{Consistency: contracts.ActionConnectorV1DescribeResponseStatusReadConsistencyEVENTUAL, LagBoundSeconds: &lag},
		OtherWriters:           []contracts.ActionConnectorV1DescribeResponseOtherWritersItem{{Name: "workspace_members", Fenced: false}},
		Finality:               []contracts.ActionConnectorV1DescribeResponseFinalityItem{{State: "POSTED", Finality: contracts.ActionConnectorV1DescribeResponseFinalityItemFinalityREVOCABLE}},
		TimeSemantics:          contracts.ActionConnectorV1DescribeResponseTimeSemantics{Zone: "Etc/UTC", Clock: clk}}
}
