package main

import (
	"crypto/ecdsa"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/Noemai-org/noema/services/core/edge/session"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trustpg2"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/packload"
	"github.com/Noemai-org/noema/services/core/trust/approval"
	"github.com/Noemai-org/noema/services/core/trust/confirm"
	"github.com/Noemai-org/noema/services/core/trust/finality"
	"github.com/Noemai-org/noema/services/core/trust/grants"
)

// compose_approval.go composes the approval-evidence gate of the confirmation route (TRU-15; A1774, A1810; REQ-TRU-009; INV-12, INV-25; AGENT-16). The six settings below have NO default in code
// and are never set by an agent: the lifetime and the skew are Founder values. All of them or none: none means no gate, and then the route accepts no approver approval (it never skips the
// check); some but not all, or one that is invalid, stops the process. The error names the setting and never its value. The pack's policy is the pack's own optional document, read from the bytes
// the manifest pinned; with no document the policy is empty and every approval is refused (A1774).
const (
	// EnvApprovalIssuer is the issuer the approval tokens must carry (the approval channel's identity provider).
	EnvApprovalIssuer = "NOEMA_APPROVAL_ISSUER"
	// EnvApprovalKid is the key id the tokens name; EnvApprovalKeyFile is that key's public half, a PEM file of one P-256 key.
	EnvApprovalKid     = "NOEMA_APPROVAL_KID"
	EnvApprovalKeyFile = "NOEMA_APPROVAL_KEY_FILE"
	// EnvApprovalMaxLifetimeMS is the longest an approval token may live, in whole milliseconds; EnvApprovalSkewMS is the leeway on its times, zero or more and below the lifetime.
	EnvApprovalMaxLifetimeMS = "NOEMA_APPROVAL_MAX_LIFETIME_MS"
	EnvApprovalSkewMS        = "NOEMA_APPROVAL_SKEW_MS"
	// EnvApprovalEvidencePath is the pinned path of the pack's approval-evidence document; the core names no pack file.
	EnvApprovalEvidencePath = "NOEMA_APPROVAL_EVIDENCE_PATH"
)

var approvalSettingNames = []string{EnvApprovalIssuer, EnvApprovalKid, EnvApprovalKeyFile, EnvApprovalMaxLifetimeMS, EnvApprovalSkewMS, EnvApprovalEvidencePath}

// approvalMSRe is a whole number of milliseconds with no sign and no leading zero; zero itself is allowed, for the skew only (minMS decides).
var approvalMSRe = regexp.MustCompile(`\A(0|[1-9][0-9]*)\z`)

func approvalMS(env Env, name string, minMS int64) (time.Duration, error) {
	raw := env.Getenv(name)
	ms, err := strconv.ParseInt(raw, 10, 64)
	if !approvalMSRe.MatchString(raw) || err != nil || ms < minMS || ms > maxReadTimeoutMS {
		return 0, fmt.Errorf("cmd/core: %s must be a whole number of milliseconds in range", name)
	}
	return time.Duration(ms) * time.Millisecond, nil
}

// buildApprovalEvidence returns the gate, or nil with no error when none of the settings is given. v is the one verified pack (its Pack member names the pack's id).
func buildApprovalEvidence(env Env, clk clock.Clock, v packload.Pack) (*ApprovalEvidence, error) {
	var missing []string
	for _, n := range approvalSettingNames {
		if env.Getenv(n) == "" {
			missing = append(missing, n)
		}
	}
	if len(missing) == len(approvalSettingNames) {
		return nil, nil
	}
	if len(missing) > 0 {
		return nil, fmt.Errorf("cmd/core: the approval settings are all or none, missing: %s", strings.Join(missing, ", "))
	}
	issuer := env.Getenv(EnvApprovalIssuer)
	if strings.TrimSpace(issuer) != issuer {
		return nil, fmt.Errorf("cmd/core: %s has surrounding whitespace", EnvApprovalIssuer)
	}
	life, err := approvalMS(env, EnvApprovalMaxLifetimeMS, 1)
	if err != nil {
		return nil, err
	}
	skew, err := approvalMS(env, EnvApprovalSkewMS, 0)
	if err != nil {
		return nil, err
	}
	if env.ReadFile == nil {
		return nil, fmt.Errorf("cmd/core: %s cannot be read", EnvApprovalKeyFile)
	}
	raw, err := env.ReadFile(env.Getenv(EnvApprovalKeyFile))
	if err != nil {
		return nil, fmt.Errorf("cmd/core: %s cannot be read", EnvApprovalKeyFile)
	}
	pub, err := session.ParsePublicKeyPEM(raw)
	if err != nil {
		return nil, fmt.Errorf("cmd/core: %s is not a PEM public key", EnvApprovalKeyFile)
	}
	ver, err := approval.NewVerifier(approval.Config{Keys: map[string]*ecdsa.PublicKey{env.Getenv(EnvApprovalKid): pub}, Issuer: issuer, MaxLifetime: life, Skew: skew, Clock: clk})
	if err != nil {
		return nil, errors.New("cmd/core: the approval settings are not usable together (the skew must be below the lifetime, the key a P-256 key)")
	}
	var head struct {
		PackID string `json:"pack_id"`
	}
	if err := json.Unmarshal(v.Pack, &head); err != nil || head.PackID == "" {
		return nil, errors.New("cmd/core: the pack's id cannot be read to check its approval-evidence policy")
	}
	pol, err := confirm.LoadEvidencePolicy(v.Limits, env.Getenv(EnvApprovalEvidencePath), head.PackID)
	if err != nil {
		return nil, fmt.Errorf("cmd/core: the pack's approval-evidence document: %w", err)
	}
	pol.MaxAge = stricterLoginAge(pol.MaxAge, v.Limits)
	if pol.Channel == "" {
		pol = confirm.EvidencePolicy{} // the Record keeps the channel of every approval (TRU-15): with none declared no approval can be recorded, so every one is refused
	}
	return &ApprovalEvidence{Verify: ver.Verify, Policy: pol}, nil
}

// stricterLoginAge is the shorter of the evidence document's login age and the step-up age of the pack's governed-write limits: the pack states the freshness of an approver's login in both, so
// both hold and neither loosens the other. No evidence document (an age of zero) stays no policy.
func stricterLoginAge(age time.Duration, files map[string][]byte) time.Duration {
	for _, raw := range files {
		if g, err := finality.ParseLimits(raw); err == nil {
			age = min(age, time.Duration(g.Limits.StepUpMaxAgeSeconds)*time.Second)
		}
	}
	return age
}

// composeApprovalEvidence puts the gate and Trust's signer on the confirmation route (TRU-15): the evidence of every approval the gate admits is signed by Trust in the event that records it. With
// no approval setting there is no gate and nothing changes. A gate with no signer, or over stores it cannot give one to, stops the process: an approval could never be recorded.
func composeApprovalEvidence(env Env, clk clock.Clock, v packload.Pack, signer grants.Signer, cfg *confirmationRouteConfig) error {
	gate, err := buildApprovalEvidence(env, clk, v)
	if err != nil || gate == nil {
		return err
	}
	stores, ok := cfg.Answers.(confirmationStores)
	if !ok || signer == nil {
		return errors.New("cmd/core: the approval settings are given, but Trust's signer or the confirmation store is not built")
	}
	stores.signApprovals(signer)
	cfg.Evidence = gate
	return nil
}

// signApprovals gives every tenant's Record events Trust's signer.
func (s confirmationStores) signApprovals(signer grants.Signer) {
	for tenant, r := range s {
		if ev, ok := r.Events.(trustpg2.RecordEvents); ok {
			ev.Signer = signer
			r.Events = ev
			s[tenant] = r
		}
	}
}
