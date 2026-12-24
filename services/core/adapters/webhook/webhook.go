// Package webhook is the handoff connector for one signed webhook (CON-15; A1870 to A1873, A1877, A1889; REQ-CAP-007, REQ-EXE-010, REQ-OPS-006; INV-07, INV-37, INV-38; AGENT-07, AGENT-08,
// AGENT-13, AGENT-21). It is a Target of the connector SDK's engine: one signed POST delivers a handoff, and the receiver's signed status, read by our reference, says whether it is held.
//
// A bare 200 is never a delivery, and neither is a receipt alone: only the status read is. Absence is proven only if the receiver's operator has declared the replay window, the lag of the
// status and that this process is the only sender (Absence). Tested against a simulator only (A1877).
//
// May import: the standard library, internal/contracts, platform/clock and platform/connectorsdk.
package webhook

import (
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/connectorsdk"
)

// Command is the one command the connector serves.
const Command = "deliver_handoff"

// unboundedSeconds is the longest the contract allows: what is stated when the receiver declares no lag bound and no in-flight horizon.
const unboundedSeconds int64 = 31536000

// Absence is what the receiver's operator declares, and what a proof of absence rests on. A nil Absence means nothing is declared and absence is never proven.
type Absence struct {
	// ReplayWindow is the longest age of a signature the receiver still accepts. A delivery older than that can never land.
	ReplayWindow time.Duration
	// StatusLag is the longest time between taking a delivery and showing it in the status; 0 says the status shows it at once.
	StatusLag time.Duration
	// SoleSender says that no other process signs deliveries for these handoffs.
	SoleSender bool
}

func (a Absence) horizon() time.Duration { return a.ReplayWindow + a.StatusLag }

func (a Absence) valid() bool {
	whole := a.ReplayWindow%time.Second == 0 && a.StatusLag%time.Second == 0
	return whole && a.ReplayWindow > 0 && a.StatusLag >= 0 && a.SoleSender && int64(a.horizon()/time.Second) < unboundedSeconds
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

// ErrConfig is a configuration that is missing something or names something it may not. It never holds a credential.
var ErrConfig = errors.New("webhook: the configuration is not complete or not allowed")

func (c Config) check() error {
	files := map[string]bool{c.SigningSecretFile: true, c.ReceiptSecretFile: true, c.StatusTokenFile: true}
	switch {
	case files[""] || len(files) != 3:
		return fmt.Errorf("%w: three different credential files are required", ErrConfig)
	case c.System == "" || c.Account == "" || c.Timeout <= 0 || c.MaxAnswerBytes <= 0 || c.Clock == nil:
		return fmt.Errorf("%w: the system, account, timeout, answer size and clock are required", ErrConfig)
	case c.Absence != nil && !c.Absence.valid():
		return fmt.Errorf("%w: a declared absence needs whole seconds, a replay window and a sole sender", ErrConfig)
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
	t := &target{cfg: cfg, api: newClient(base, cfg.Timeout, cfg.MaxAnswerBytes, cfg.Synthetic), sent: map[string]*dispatch{}}
	var served connectorsdk.Target = t
	if cfg.Absence != nil {
		served = prover{t, *cfg.Absence}
	}
	return connectorsdk.New(connectorsdk.Config{Tenant: cfg.Tenant, Expect: connectorsdk.Identity{System: cfg.System, Tenant: cfg.Account}, Description: description(cfg.Synthetic, cfg.Absence),
		Commands: map[string]connectorsdk.Command{Command: {Plan: plan}}, Clock: cfg.Clock}, served)
}

// description states only what is declared: no deduplication, no atomicity, no per-original rule and no fence against another sender; a horizon and a lag bound only with an Absence.
func description(synthetic bool, a *Absence) contracts.ActionConnectorV1DescribeResponse {
	horizon, lag := unboundedSeconds, unboundedSeconds
	status := contracts.ActionConnectorV1DescribeResponseStatusRead{Consistency: contracts.ActionConnectorV1DescribeResponseStatusReadConsistencyEVENTUAL, LagBoundSeconds: &lag}
	if a != nil {
		horizon, lag = int64(a.horizon()/time.Second), int64(a.StatusLag/time.Second)
		if lag == 0 {
			status = contracts.ActionConnectorV1DescribeResponseStatusRead{Consistency: contracts.ActionConnectorV1DescribeResponseStatusReadConsistencyREADYOURWRITES}
		}
	}
	clk := contracts.ActionConnectorV1DescribeResponseTimeSemanticsClockSYSTEMUTC
	if synthetic {
		clk = contracts.ActionConnectorV1DescribeResponseTimeSemanticsClockSYNTHETIC
	}
	return contracts.ActionConnectorV1DescribeResponse{SchemaVersion: connectorsdk.ContractVersion, Operation: "describe", Kind: "response",
		Commands: []contracts.ActionConnectorV1DescribeResponseCommandsItem{{Command: Command, Atomic: false, DedupScope: contracts.ActionConnectorV1DescribeResponseCommandsItemDedupScopeNONE,
			DedupWindowSeconds: 0, PerOriginalRule: contracts.ActionConnectorV1DescribeResponseCommandsItemPerOriginalRuleNONE}},
		InFlightHorizonSeconds: horizon, StatusRead: status,
		OtherWriters:  []contracts.ActionConnectorV1DescribeResponseOtherWritersItem{{Name: "another_sender", Fenced: false}},
		Finality:      []contracts.ActionConnectorV1DescribeResponseFinalityItem{{State: "RECEIVED", Finality: contracts.ActionConnectorV1DescribeResponseFinalityItemFinalityREVOCABLE}},
		TimeSemantics: contracts.ActionConnectorV1DescribeResponseTimeSemantics{Zone: "Etc/UTC", Clock: clk}}
}
