// Package actions runs one action of a signed-in person at a time: a mode change, a stop or a release of the kill switch, or the opening of one handoff (UI-08 slices 2 and 3; REQ-TRU-017, REQ-SEC-001, REQ-EXE-008; INV-12, INV-16, INV-21;
// A2021, A2022, A2023, A1905).
//
// The sequence is the design note's section 6.3, in three steps, and the console is only the go-between:
//
//  1. Start: the action is checked by the very core check that will decide it (the ops process's preview), hashed (platform/operatoraction, the hash trust/operator recomputes); the person is sent to the
//     enterprise's identity provider for a sign-in whose nonce is that hash. Only a raise of a mode and a release ask for a FRESH login.
//  2. Callback: the provider returns; the ID token is checked (one fixed algorithm, this tenant, this nonce); it must be the SAME person the session belongs to; for a fresh action the login time the
//     provider SIGNED (auth_time) must be within the enterprise's fresh-login age (nothing the browser says counts); the token is kept in memory for one confirmation.
//  3. Confirm: the operator token the provider signed for this exact action goes to the ops process, once (a stop sends none). The pending action is taken out BEFORE the call, so whatever happens to the call (a crash, a timeout, a lie) the same
//     sign-in is never sent again: the first send may have been made, and the person starts a new action to try again.
//
// The console takes no tenant, person or permission from a request: the tenant is its own, the person is the session's and the token's, and what the person may do is the session's role and the
// permissions of the enterprise's groups (checked by the caller before Start) and, for the last word, the ops process's own check of the token.
//
// May import: the standard library, console/oidc (the Completed type), console/opsclient (the answers), internal/contracts, platform/clock, platform/operatoraction and platform/opsview.
//
// Must never: sign; keep a token beyond its one confirmation; resend; read the wall clock; name a token, a one-time ID or a person in an error; start an action for a tenant that is not its own.
package actions

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"io"
	"regexp"
	"slices"
	"sync"
	"time"

	"github.com/Noemai-org/noema/services/core/console/coreclient"
	"github.com/Noemai-org/noema/services/core/console/oidc"
	"github.com/Noemai-org/noema/services/core/console/opsclient"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/operatoraction"
	"github.com/Noemai-org/noema/services/core/platform/opsview"
)

// SignIn is the console's sign-in for one exact action (*oidc.Client).
type SignIn interface {
	BeginAction(actionHash string, fresh bool) (actionID, redirect string, err error)
	BeginApproval(actionHash string, b oidc.ApprovalBinding) (actionID, redirect string, err error)
	CompleteAction(ctx context.Context, actionID, state, code string) (oidc.Completed, error)
}

// Ops is the ops process (*opsclient.Client).
type Ops interface {
	Preview(ctx context.Context, req contracts.ModeChangeRequestV1) (opsview.ModePreview, error)
	Facts(ctx context.Context) (opsview.FactsAnswer, error)
	ModeChange(ctx context.Context, operatorToken string, req contracts.ModeChangeRequestV1) (opsclient.ModeAnswer, error)
	Brake(ctx context.Context, operatorToken string, kind operatoraction.Kind, scopeKind, scopeKey string) (opsclient.BrakeAnswer, error)
	OpenHandoff(ctx context.Context, operatorToken, handoffRef string) (opsclient.HandoffAnswer, error)
	HeldDecide(ctx context.Context, operatorToken string, r opsclient.HeldRequest) (opsclient.HeldAnswer, error)
}

// Core is the core's confirmation route (*coreclient.Client): where an approver's answer goes, with the approval token the identity provider signed for the packet (A2305; UI-08 slice 4). Optional: with
// none the answer is refused before any sign-in.
type Core interface {
	Answer(ctx context.Context, sessionToken, approvalToken, requestID, response string) (coreclient.Answer, error)
}

// Errors. Their text names no token, one-time ID or person.
var (
	// ErrNoAction: there is no action of this session waiting: none was started, it was already confirmed, it expired or it ended. One answer for each.
	ErrNoAction = errors.New("actions: no action is waiting")
	// ErrNotFresh: the login time the provider signed is older than a fresh sign-in may be (or in the future). The action ended and nothing was sent.
	ErrNotFresh = errors.New("actions: the sign-in is not a fresh one")
	// ErrSignIn: the sign-in did not complete, or was not the session's own person. The action ended and nothing was sent.
	ErrSignIn = errors.New("actions: the sign-in was not accepted")
	// ErrNotConfirmed: the ops process gave no usable answer. The action may have been made: it is never sent again.
	ErrNotConfirmed = errors.New("actions: the result could not be confirmed")
)

// Config is every part of the manager. All are required but Random (crypto/rand when nil).
type Config struct {
	Clock    clock.Clock
	SignIn   SignIn
	Ops      Ops
	Core     Core // optional
	TenantID string
	Pending  time.Duration // how long a begun action lives, the sign-in at the provider included (the enterprise's value)
	FreshAge time.Duration // how old the signed login time of a fresh action may be (the enterprise's value)
	// AllowedAMR and PossessionAMR are the other two parts of the fresh-login policy (A2138.2): every factor the token names must be allowed and at least one must be a possession factor.
	AllowedAMR, PossessionAMR []string
	MaxPending                int
	Random                    io.Reader
}

// Start is what a person asked for.
type Start struct {
	Kind         operatoraction.Kind
	CapabilityID string // mode.change
	Mode         string // mode.change: OFF, READ, SHADOW, ASSISTED or GOVERNED
	ScopeKind    string // brake.*: tenant, capability or principal
	ScopeKey     string
	HandoffRef   string // handoff.open: the handoff to open
	// approval.answer: the confirmation request, the answer (ACCEPT or DECLINE), the hash of the packet the approver was shown, the request's binding hash and its decision. The web layer checked that the
	// request is waiting and took the three from the stored request and its stored packet; the sign-in is bound to the first three, and the provider is told all of them (A2305).
	RequestID, Response, PacketHash, BindingHash, DecisionID string
	// held.override and held.decide: the operator's one decision on one held action (UI-08, O9). The sign-in is bound to the hash of exactly this decision (A2305).
	Held *HeldDecision
}

// HeldDecision is one decision on a held action as the person made it: the action, the version of the hold they were shown, the decision (OVERRIDE, REFUSE, RECHECK or RECORD_OUTCOME), their own words (none
// for a re-check) and, for a recorded outcome, what they say they saw. The web layer checked the permission, the version against the core's current hold, the words and what the hold offers; the words stay
// in memory for the one confirmation and are in no hash (the hash holds their SHA-256).
type HeldDecision struct {
	Ref, Version, Decision, Reason, Observed string
}

// Started is where the person goes next, or why they do not.
type Started struct {
	CookieValue string // the reference the browser carries to the callback (never the token, never the one-time ID)
	RedirectTo  string
	Fresh       bool
	RefusedCode string // a code of the closed set when the action is refused before any sign-in; "UNAVAILABLE" when the ops process could not say
}

// Outcome is the ops process's answer to the confirmed action.
type Outcome struct {
	Kind operatoraction.Kind
	Mode *opsclient.ModeAnswer
	// Brake is set for a stop or a release.
	Brake *opsclient.BrakeAnswer
	// Handoff is set for the opening of a handoff.
	Handoff *opsclient.HandoffAnswer
	// Approval is set for an approver's answer: what the core said.
	Approval *coreclient.Answer
	// Held is set for a decision on a held action: what the ops process said.
	Held *opsclient.HeldAnswer
}

type pending struct {
	id, sessionKey, subject string
	action                  operatoraction.Action
	kind                    operatoraction.Kind
	mode                    *contracts.ModeChangeRequestV1
	scopeKind, scopeKey     string
	handoffRef              string
	held                    *HeldDecision
	requestID, response     string
	packetHash              string
	bindingHash, decisionID string
	fresh                   bool
	created                 time.Time
	token                   string // the operator token of the action, set by the callback and held for one confirmation; empty for a stop, which is the certificate's
	approval                string // an approver's answer: the approver token the provider signed, held for one confirmation (the ID token is never sent to the core)
	session                 string // an approver's answer: the session token the provider signed for the core's edge, held for one confirmation and never logged
	ready                   bool   // the callback finished: the person signed in and, for an action that needs one, the provider gave its token
}

// Manager holds the pending actions in memory, bounded. A restart ends them all, as it ends every session.
type Manager struct {
	cfg  Config
	rand io.Reader
	mu   sync.Mutex
	byID map[string]*pending
	bySS map[string]string
}

var (
	tenantRe     = regexp.MustCompile(`\Aten_[0-9A-Za-z]{2,32}\z`)
	capabilityRe = regexp.MustCompile(`\A[a-z][a-z0-9]*(\.[a-z][a-z0-9_]*)+\z`)
)

// New refuses a configuration with a part missing.
func New(c Config) (*Manager, error) {
	if c.Clock == nil || c.SignIn == nil || c.Ops == nil || !tenantRe.MatchString(c.TenantID) || c.Pending <= 0 || c.FreshAge <= 0 || c.MaxPending <= 0 || len(c.AllowedAMR) == 0 || len(c.PossessionAMR) == 0 {
		return nil, errors.New("actions: a clock, the sign-in, the ops client, the tenant, both lengths, the bound and the two factor lists are all required")
	}
	for _, f := range c.PossessionAMR {
		if !slices.Contains(c.AllowedAMR, f) {
			return nil, errors.New("actions: a possession factor is not an allowed factor")
		}
	}
	r := c.Random
	if r == nil {
		r = rand.Reader
	}
	return &Manager{cfg: c, rand: r, byID: map[string]*pending{}, bySS: map[string]string{}}, nil
}

// Len is the number of actions waiting.
func (m *Manager) Len() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.byID)
}

func key(sessionToken string) string {
	h := sha256.Sum256([]byte(sessionToken))
	return hex.EncodeToString(h[:])
}

// modeRequest is the mode-change-request.v1 of a mode word: OFF reads nothing and writes nothing, READ reads, the other three read and write in their mode.
func modeRequest(capabilityID, mode string, expected int64) (contracts.ModeChangeRequestV1, bool) {
	if !capabilityRe.MatchString(capabilityID) {
		return contracts.ModeChangeRequestV1{}, false
	}
	r := contracts.ModeChangeRequestV1{SchemaVersion: contracts.ModeChangeRequestV1SchemaVersion10, CapabilityId: contracts.CommonV2PackId(capabilityID), ExpectedVersion: expected}
	switch mode {
	case "OFF":
		r.ReadEnabled, r.WriteMode = false, "OFF"
	case "READ":
		r.ReadEnabled, r.WriteMode = true, "OFF"
	case "SHADOW", "ASSISTED", "GOVERNED":
		r.ReadEnabled, r.WriteMode = true, contracts.ModeConfigV1WriteMode(mode)
	default:
		return contracts.ModeChangeRequestV1{}, false
	}
	return r, true
}

// Start begins an action for the session. sessionToken is the cookie value of the session (only its hash is kept) and subject the session's verified person. A request that is not an action of this
// slice, or names a scope or capability that is not one, is an error; an action the core would refuse is an answer (RefusedCode), with no sign-in begun and nothing kept.
func (m *Manager) Start(ctx context.Context, subject, sessionToken string, in Start) (Started, error) {
	if subject == "" || sessionToken == "" {
		return Started{}, ErrNoAction
	}
	var (
		params   map[string]any
		mode     *contracts.ModeChangeRequestV1
		sk, kk   string
		ref      string
		fresh    bool
		refusedC string
		held     *HeldDecision
	)
	switch in.Kind {
	case operatoraction.ModeChange:
		probe, ok := modeRequest(in.CapabilityID, in.Mode, 0)
		if !ok {
			return Started{}, errors.New("actions: the request is not a mode change")
		}
		p, err := m.cfg.Ops.Preview(ctx, probe)
		if err != nil {
			return Started{RefusedCode: "UNAVAILABLE"}, nil
		}
		if p.Refusal != nil {
			refusedC = p.Refusal.Code
		}
		if refusedC != "" {
			return Started{RefusedCode: refusedC, Fresh: p.FreshLoginRequired}, nil
		}
		req, _ := modeRequest(in.CapabilityID, in.Mode, p.Seen)
		mode, fresh = &req, p.FreshLoginRequired
		params = operatoraction.ModeChangeParams(in.CapabilityID, "", p.Seen, req.ReadEnabled, string(req.WriteMode), "", "")
	case operatoraction.BrakeEngage, operatoraction.BrakeClear:
		sk, kk = in.ScopeKind, in.ScopeKey
		if sk == "" {
			sk = "tenant"
		}
		params, fresh = operatoraction.BrakeParams(sk, kk), in.Kind == operatoraction.BrakeClear
	case operatoraction.HandoffOpen:
		// opening a handoff needs the fresh three-part sign-in like every action (A2138.2: the signed login time, only allowed factors, at least one possession factor); the control plane checks the handoff
		// itself, so a SHADOW one is refused there in plain words
		ref, params, fresh = in.HandoffRef, operatoraction.HandoffOpenParams(in.HandoffRef), true
	case operatoraction.ApprovalAnswer:
		if m.cfg.Core == nil {
			return Started{RefusedCode: "NOT_SET_UP"}, nil // no core route is set up: nothing is asked of the person
		}
		// an approver's answer asks for the fresh three-part sign-in like every action (A2138.2), bound to this request, this answer and this packet; the provider is also told the request's binding hash and
		// decision (A2305), which the approver token must carry, so an answer without them is not started
		if in.BindingHash == "" || in.DecisionID == "" {
			return Started{}, errors.New("actions: the answer names no binding or decision")
		}
		params, fresh = operatoraction.ApprovalAnswerParams(in.RequestID, in.Response, in.PacketHash), true
	case operatoraction.HeldOverride, operatoraction.HeldDecide:
		if in.Held == nil {
			return Started{}, errors.New("actions: the decision names no hold")
		}
		// every decision but a re-check (which only reads) asks for the fresh three-part sign-in (A2138.2, A2305), and the provider signs a token for the hash of THIS decision: the hold, the version shown, the
		// decision and a hash of the person's words. The words themselves never leave the console but to the ops process, with that token.
		if (in.Held.Decision == "RECHECK") != (in.Held.Reason == "") {
			return Started{}, errors.New("actions: a re-check has no words and every other decision has")
		}
		sum := sha256.Sum256([]byte(in.Held.Reason))
		params, fresh = operatoraction.HeldDecisionParams(in.Held.Ref, in.Held.Version, in.Held.Decision, "sha256:"+hex.EncodeToString(sum[:]), in.Held.Observed), in.Held.Decision != "RECHECK"
		held = &HeldDecision{Ref: in.Held.Ref, Version: in.Held.Version, Decision: in.Held.Decision, Reason: in.Held.Reason, Observed: in.Held.Observed}
	default:
		return Started{}, errors.New("actions: the kind is not one this console starts")
	}
	if in.Held != nil && held == nil {
		return Started{}, errors.New("actions: a decision on a hold rides no other kind")
	}
	oneTime, err := operatoraction.NewOneTimeID(m.rand)
	if err != nil {
		return Started{}, errors.New("actions: no randomness")
	}
	act, err := operatoraction.New(in.Kind, m.cfg.TenantID, oneTime, params)
	if err != nil {
		return Started{}, errors.New("actions: the request is not an action")
	}
	var id, redirect string
	if in.Kind == operatoraction.ApprovalAnswer {
		id, redirect, err = m.cfg.SignIn.BeginApproval(act.Hash(), oidc.ApprovalBinding{PacketHash: in.PacketHash, BindingHash: in.BindingHash, DecisionID: in.DecisionID})
	} else {
		id, redirect, err = m.cfg.SignIn.BeginAction(act.Hash(), fresh)
	}
	if err != nil {
		return Started{RefusedCode: "UNAVAILABLE"}, nil
	}
	now := m.cfg.Clock.Now()
	p := &pending{id: id, sessionKey: key(sessionToken), subject: subject, action: act, kind: in.Kind, mode: mode, scopeKind: sk, scopeKey: kk, handoffRef: ref, held: held, requestID: in.RequestID, response: in.Response, packetHash: in.PacketHash, bindingHash: in.BindingHash, decisionID: in.DecisionID, fresh: fresh, created: now}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.sweepLocked(now)
	if old, ok := m.bySS[p.sessionKey]; ok {
		delete(m.byID, old) // one action per session: the newest wins
	}
	for len(m.byID) >= m.cfg.MaxPending {
		var oldest *pending
		for _, q := range m.byID {
			if oldest == nil || q.created.Before(oldest.created) {
				oldest = q
			}
		}
		m.dropLocked(oldest)
	}
	m.byID[id], m.bySS[p.sessionKey] = p, id
	return Started{CookieValue: id, RedirectTo: redirect, Fresh: fresh}, nil
}

func (m *Manager) dropLocked(p *pending) {
	delete(m.byID, p.id)
	if m.bySS[p.sessionKey] == p.id {
		delete(m.bySS, p.sessionKey)
	}
}

// aliveLocked: not expired, and not from a time after this clock's now (a clock that jumped back kills the action).
func (m *Manager) aliveLocked(p *pending, now time.Time) bool {
	return !now.Before(p.created) && now.Sub(p.created) <= m.cfg.Pending
}

func (m *Manager) sweepLocked(now time.Time) {
	for _, p := range m.byID {
		if !m.aliveLocked(p, now) {
			m.dropLocked(p)
		}
	}
}

// Callback finishes the sign-in the provider returned the browser from. Whatever the result, the sign-in itself is spent; on any refusal the action ends and nothing is kept.
func (m *Manager) Callback(ctx context.Context, cookieValue, state, code string) (operatoraction.Kind, error) {
	m.mu.Lock()
	p, ok := m.byID[cookieValue]
	now := m.cfg.Clock.Now()
	if ok && !m.aliveLocked(p, now) {
		m.dropLocked(p)
		ok = false
	}
	m.mu.Unlock()
	if !ok || p.ready {
		_, _ = m.cfg.SignIn.CompleteAction(ctx, cookieValue, "", "") // spends whatever the provider's side holds under this reference
		return "", ErrSignIn
	}
	done, err := m.cfg.SignIn.CompleteAction(ctx, cookieValue, state, code)
	m.mu.Lock()
	defer m.mu.Unlock()
	cur, still := m.byID[cookieValue]
	if err != nil || !still || cur != p {
		if still && cur == p {
			m.dropLocked(p)
		}
		return "", ErrSignIn
	}
	if subtle.ConstantTimeCompare([]byte(done.Identity.Subject), []byte(p.subject)) != 1 || done.Token == "" {
		m.dropLocked(p)
		return "", ErrSignIn
	}
	if p.fresh {
		age := now.Sub(done.Identity.AuthTime)
		if done.Identity.AuthTime.IsZero() || age < 0 || age > m.cfg.FreshAge || !m.factorsOK(done.Identity.AMR) {
			m.dropLocked(p)
			return "", ErrNotFresh
		}
	}
	if p.kind == operatoraction.ApprovalAnswer {
		if done.Approval == "" || done.Session == "" {
			m.dropLocked(p) // the step-up gave no approver token or no session token: nothing could be sent
			return "", ErrSignIn
		}
		p.approval, p.session = done.Approval, done.Session
	} else if p.kind != operatoraction.BrakeEngage {
		// The token the ops process checks is the OPERATOR token the provider signed for this exact action (EXE-12, A2165): a raise, a lowering, a release and an opening need one. A stop is the
		// certificate's and sends none.
		if done.OperatorToken == "" {
			m.dropLocked(p)
			return "", ErrSignIn
		}
		p.token = done.OperatorToken
	}
	p.ready = true
	return p.kind, nil
}

// factorsOK is the factor part of the fresh-login policy: the token names at least one factor, every one is allowed and at least one is a possession factor. A token with no amr is never fresh.
func (m *Manager) factorsOK(amr []string) bool {
	possession := false
	for _, f := range amr {
		if !slices.Contains(m.cfg.AllowedAMR, f) {
			return false
		}
		possession = possession || slices.Contains(m.cfg.PossessionAMR, f)
	}
	return possession
}

// Confirm sends the session's ready action to the ops process, once. The action is taken out first.
func (m *Manager) Confirm(ctx context.Context, sessionToken string) (Outcome, error) {
	m.mu.Lock()
	id, ok := m.bySS[key(sessionToken)]
	var p *pending
	if ok {
		p = m.byID[id]
	}
	now := m.cfg.Clock.Now()
	if p == nil || !p.ready || !m.aliveLocked(p, now) {
		if p != nil && !m.aliveLocked(p, now) {
			m.dropLocked(p)
		}
		m.mu.Unlock()
		return Outcome{}, ErrNoAction
	}
	m.dropLocked(p) // before the call: whatever the call does, this sign-in is never sent again
	m.mu.Unlock()
	token, approval, session := p.token, p.approval, p.session
	p.token, p.approval, p.session = "", "", ""
	held := p.held
	p.held = nil
	switch p.kind {
	case operatoraction.ModeChange:
		a, err := m.cfg.Ops.ModeChange(ctx, token, *p.mode)
		if err != nil {
			return Outcome{Kind: p.kind}, ErrNotConfirmed
		}
		return Outcome{Kind: p.kind, Mode: &a}, nil
	case operatoraction.HandoffOpen:
		a, err := m.cfg.Ops.OpenHandoff(ctx, token, p.handoffRef)
		if err != nil {
			return Outcome{Kind: p.kind}, ErrNotConfirmed
		}
		return Outcome{Kind: p.kind, Handoff: &a}, nil
	case operatoraction.HeldOverride, operatoraction.HeldDecide:
		a, err := m.cfg.Ops.HeldDecide(ctx, token, opsclient.HeldRequest{Ref: held.Ref, Version: held.Version, Decision: held.Decision, Reason: held.Reason, Observed: held.Observed})
		if err != nil {
			return Outcome{Kind: p.kind}, ErrNotConfirmed
		}
		return Outcome{Kind: p.kind, Held: &a}, nil
	case operatoraction.ApprovalAnswer:
		a, err := m.cfg.Core.Answer(ctx, session, approval, p.requestID, p.response)
		if err != nil {
			return Outcome{Kind: p.kind}, ErrNotConfirmed
		}
		return Outcome{Kind: p.kind, Approval: &a}, nil
	default:
		a, err := m.cfg.Ops.Brake(ctx, token, p.kind, p.scopeKind, p.scopeKey)
		if err != nil {
			return Outcome{Kind: p.kind}, ErrNotConfirmed
		}
		return Outcome{Kind: p.kind, Brake: &a}, nil
	}
}
