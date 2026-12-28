package agentkeys

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"time"

	"github.com/Noemai-org/noema/services/core/edge/session"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
)

// HumanCeiling is the human session ceiling of ruling A1 (session.CeilingLifetime). A1518 (b) keeps the agent token's lifetime below it.
const HumanCeiling = session.CeilingLifetime

// Settings are the Founder-owned values of A1518, read from one agent-ingress-settings.v1 document. Nothing in the core sets one.
type Settings struct {
	TokenLifetimeMax   time.Duration // the longest an agent token may live (exp - iat)
	FreshnessWindow    time.Duration // the longest expires - created of one proposal signature
	SignatureSkew      time.Duration // the leeway on created and expires of a proposal signature
	FileSizeCap        int64         // bytes; read through a limit of the cap plus one byte
	MaxKeys            int           // keys in one tenant's list
	MaxDelegations     int           // delegations in one tenant's list
	MaxDelegationDepth int           // 1 in the POC (A1518 (d))
	ReplayRetention    time.Duration // from the first acceptance of a signature
}

// Bounds returns the bounds a key list is read with.
func (s Settings) Bounds() Bounds {
	return Bounds{FileSizeCap: s.FileSizeCap, MaxKeys: s.MaxKeys, MaxDelegations: s.MaxDelegations}
}

// SettingsError is the one error of LoadSettings. Reason names the rule that failed and never carries the document.
type SettingsError struct {
	Reason string
	Err    error
}

func (e *SettingsError) Error() string {
	if e.Err != nil {
		return "agentkeys: settings: " + e.Reason + ": " + e.Err.Error()
	}
	return "agentkeys: settings: " + e.Reason
}

// Unwrap keeps the decode cause for errors.Is and errors.As.
func (e *SettingsError) Unwrap() error { return e.Err }

func refuseSettings(reason string, cause error) error {
	return &SettingsError{Reason: reason, Err: cause}
}

// maxSeconds keeps a number of seconds convertible to a time.Duration.
const maxSeconds = math.MaxInt64 / int64(time.Second)

// LoadSettings reads exactly one agent-ingress-settings.v1 document and checks A1518's loader invariants:
//
//	(a) every value is supplied, positive and within its type;
//	(b) 0 < skew < freshness window < agent token lifetime < the human ceiling;
//	(c) replay retention > freshness window + 2 x skew (the acceptance span of one signed proposal);
//	(d) the delegation depth is 1.
//
// Any failure is a *SettingsError and the caller refuses to start. There is no default for any value.
func LoadSettings(r io.Reader) (Settings, error) {
	dec := json.NewDecoder(r)
	var d contracts.AgentIngressSettingsV1
	if err := dec.Decode(&d); err != nil {
		return Settings{}, refuseSettings("the document is not agent-ingress-settings.v1", err)
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return Settings{}, refuseSettings("anything after the document is refused", nil)
	}
	if d.SchemaVersion != "1.0" || (d.Label != "SYNTHETIC" && d.Label != "VALIDATED") {
		return Settings{}, refuseSettings("schema_version or label is not the contract's", nil)
	}
	for name, v := range map[string]int64{
		"agent_token_lifetime_max_s": d.AgentTokenLifetimeMaxS, "proposal_signature_freshness_window_s": d.ProposalSignatureFreshnessWindowS,
		"proposal_signature_skew_s": d.ProposalSignatureSkewS, "replay_retention_s": d.ReplayRetentionS,
	} {
		if v < 1 || v > maxSeconds {
			return Settings{}, refuseSettings(name+" is not a positive number of seconds", nil)
		}
	}
	for name, v := range map[string]int64{"key_file_size_cap_bytes": d.KeyFileSizeCapBytes, "max_keys": d.MaxKeys, "max_delegations": d.MaxDelegations, "max_delegation_depth": d.MaxDelegationDepth} {
		if v < 1 || v > math.MaxInt32 {
			return Settings{}, refuseSettings(name+" is not a positive count", nil)
		}
	}
	s := Settings{
		TokenLifetimeMax: time.Duration(d.AgentTokenLifetimeMaxS) * time.Second, FreshnessWindow: time.Duration(d.ProposalSignatureFreshnessWindowS) * time.Second,
		SignatureSkew: time.Duration(d.ProposalSignatureSkewS) * time.Second, FileSizeCap: d.KeyFileSizeCapBytes, MaxKeys: int(d.MaxKeys),
		MaxDelegations: int(d.MaxDelegations), MaxDelegationDepth: int(d.MaxDelegationDepth), ReplayRetention: time.Duration(d.ReplayRetentionS) * time.Second,
	}
	if err := s.check(); err != nil {
		return Settings{}, err
	}
	return s, nil
}

// check holds the invariants (b) to (d) of A1518.
func (s Settings) check() error {
	if !(0 < s.SignatureSkew && s.SignatureSkew < s.FreshnessWindow && s.FreshnessWindow < s.TokenLifetimeMax && s.TokenLifetimeMax < HumanCeiling) {
		return refuseSettings(fmt.Sprintf("A1518 (b) needs 0 < skew < freshness window < agent token lifetime < %v", HumanCeiling), nil)
	}
	if s.ReplayRetention <= s.FreshnessWindow+2*s.SignatureSkew {
		return refuseSettings("A1518 (c) needs the replay retention above the freshness window plus 2 times the skew", nil)
	}
	if s.MaxDelegationDepth != 1 {
		return refuseSettings("A1518 (d) allows only a delegation depth of 1 in the POC", nil)
	}
	return nil
}
