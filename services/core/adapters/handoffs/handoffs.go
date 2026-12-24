// Package handoffs is the one place that lists the kinds of handoff connector a build has (EXE-18; A1870, A1873, A1889; INV-14, INV-38, AGENT-13, AGENT-16). A new kind is a connector and one
// line in Builders. Each builder reads its own closed configuration: every member is required, none has a default, and a credential is only ever the path of a file.
package handoffs

import (
	"bytes"
	"encoding/json"
	"errors"
	"math"
	"os"
	"time"

	"github.com/Noemai-org/noema/services/core/adapters/slack"
	"github.com/Noemai-org/noema/services/core/adapters/webhook"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/connectorsdk"
)

// Builder makes the connector of one kind for one tenant. It sends nothing: the connector proves its credential and its target when it is bound.
type Builder = func(cfg json.RawMessage, tenant contracts.CommonV1TenantId, clk clock.Clock) (connectorsdk.Connector, error)

// ErrConfig is a configuration a kind does not accept. It never holds a value of the configuration, a path or a credential.
var ErrConfig = errors.New("handoffs: the configuration is not one this kind accepts")

// Builders lists the kinds.
func Builders() map[string]Builder {
	return map[string]Builder{"slack": chat, "webhook": hook}
}

func chat(raw json.RawMessage, tenant contracts.CommonV1TenantId, clk clock.Clock) (connectorsdk.Connector, error) {
	var c struct {
		BaseURL         string `json:"base_url"`
		Host            string `json:"host"`
		Synthetic       bool   `json:"synthetic"`
		Team            string `json:"team"`
		Channel         string `json:"channel"`
		BotID           string `json:"bot_id"`
		BotUser         string `json:"bot_user"`
		PostTokenFile   string `json:"post_token_file"`
		ReadTokenFile   string `json:"read_token_file"`
		TimeoutMS       int64  `json:"timeout_ms"`
		MaxAnswerBytes  int64  `json:"max_answer_bytes"`
		PageLimit       int    `json:"page_limit"`
		MaxPages        int    `json:"max_pages"`
		LookbackSeconds int64  `json:"lookback_seconds"`
	}
	if !decode(raw, &c, "base_url", "host", "synthetic", "team", "channel", "bot_id", "bot_user", "post_token_file", "read_token_file", "timeout_ms", "max_answer_bytes", "page_limit", "max_pages",
		"lookback_seconds") || !held(c.PostTokenFile, c.ReadTokenFile) {
		return nil, ErrConfig
	}
	return made(slack.New(slack.Config{Tenant: tenant, BaseURL: c.BaseURL, Host: c.Host, Synthetic: c.Synthetic, Team: c.Team, Channel: c.Channel, BotID: c.BotID, BotUser: c.BotUser,
		PostTokenFile: c.PostTokenFile, ReadTokenFile: c.ReadTokenFile, Timeout: span(c.TimeoutMS, time.Millisecond), MaxAnswerBytes: c.MaxAnswerBytes, PageLimit: c.PageLimit, MaxPages: c.MaxPages,
		Lookback: span(c.LookbackSeconds, time.Second), Clock: clk}))
}

func hook(raw json.RawMessage, tenant contracts.CommonV1TenantId, clk clock.Clock) (connectorsdk.Connector, error) {
	var c struct {
		BaseURL           string          `json:"base_url"`
		Host              string          `json:"host"`
		Synthetic         bool            `json:"synthetic"`
		System            string          `json:"system"`
		Account           string          `json:"account"`
		SigningSecretFile string          `json:"signing_secret_file"`
		ReceiptSecretFile string          `json:"receipt_secret_file"`
		StatusTokenFile   string          `json:"status_token_file"`
		TimeoutMS         int64           `json:"timeout_ms"`
		MaxAnswerBytes    int64           `json:"max_answer_bytes"`
		Absence           json.RawMessage `json:"absence"` // false: nothing is declared, so nothing is ever proven absent
	}
	if !decode(raw, &c, "base_url", "host", "synthetic", "system", "account", "signing_secret_file", "receipt_secret_file", "status_token_file", "timeout_ms", "max_answer_bytes", "absence") ||
		!held(c.SigningSecretFile, c.ReceiptSecretFile, c.StatusTokenFile) {
		return nil, ErrConfig
	}
	absence, ok := declared(c.Absence)
	if !ok {
		return nil, ErrConfig
	}
	return made(webhook.New(webhook.Config{Tenant: tenant, BaseURL: c.BaseURL, Host: c.Host, Synthetic: c.Synthetic, System: c.System, Account: c.Account, SigningSecretFile: c.SigningSecretFile,
		ReceiptSecretFile: c.ReceiptSecretFile, StatusTokenFile: c.StatusTokenFile, Timeout: span(c.TimeoutMS, time.Millisecond), MaxAnswerBytes: c.MaxAnswerBytes, Absence: absence, Clock: clk}))
}

// declared reads what an enterprise declares about its receiver: false for nothing, or all three facts.
func declared(raw json.RawMessage) (*webhook.Absence, bool) {
	if string(raw) == "false" {
		return nil, true
	}
	var c struct {
		ReplayWindowSeconds int64 `json:"replay_window_seconds"`
		StatusLagSeconds    int64 `json:"status_lag_seconds"`
		SoleSender          bool  `json:"sole_sender"`
	}
	if !decode(raw, &c, "replay_window_seconds", "status_lag_seconds", "sole_sender") {
		return nil, false
	}
	return &webhook.Absence{ReplayWindow: span(c.ReplayWindowSeconds, time.Second), StatusLag: span(c.StatusLagSeconds, time.Second), SoleSender: c.SoleSender}, true
}

// made keeps a refusal from becoming a connector that is not nil and holds nothing.
func made(e *connectorsdk.Engine, err error) (connectorsdk.Connector, error) {
	if err != nil {
		return nil, ErrConfig
	}
	return e, nil
}

// span is n units as a duration. A negative number, or one that would not fit and could wrap to another value, becomes a negative duration, which every connector refuses.
func span(n int64, unit time.Duration) time.Duration {
	if n < 0 || n > math.MaxInt64/int64(unit) {
		return -1
	}
	return time.Duration(n) * unit
}

// held is whether every credential file can be read and holds something. The connectors read them again at each use, so a credential can be replaced without a restart.
func held(paths ...string) bool {
	for _, p := range paths {
		if raw, err := os.ReadFile(p); err != nil || len(bytes.TrimSpace(raw)) == 0 {
			return false
		}
	}
	return true
}

// decode reads an object that has exactly these members, each once, spelled exactly and not null. The library's decoder alone would take a repeated member, another letter case and a missing one.
func decode(raw []byte, into any, names ...string) bool {
	left := map[string]bool{}
	for _, n := range names {
		left[n] = true
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	if start, err := dec.Token(); err != nil || start != json.Delim('{') {
		return false
	}
	for dec.More() {
		key, err := dec.Token()
		name, isName := key.(string)
		var v json.RawMessage
		if err != nil || !isName || !left[name] || dec.Decode(&v) != nil || string(v) == "null" {
			return false
		}
		delete(left, name)
	}
	return len(left) == 0 && json.Unmarshal(raw, into) == nil // which refuses an object cut short and data after it
}
