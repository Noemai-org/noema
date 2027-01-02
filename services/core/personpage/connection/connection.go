// Package connection holds the pure rules of a person's connection to one agent (PGE-02; REQ-PGE-003; design v3.3 sections 2.3, 2.4, 8.3 and 8.6).
// It has no clock, store, route or limit of its own: the time, the freshness age of a sign-in proof and the enterprise ceiling are passed in (AGENT-16),
// and every change returns the Change the caller writes to the Record with who, what, before and after. The person's identity is the caller's, from the authenticated session (INV-12).
package connection

import (
	"errors"
	"slices"
	"strings"
	"time"
)

// State is where a connection stands (the states of agent-connection-state.v1).
type State string

const (
	StateActive                State = "active"
	StatePausedByYou           State = "paused_by_you"
	StatePausedByOrganisation  State = "paused_by_organisation"
	StateStoppedByOrganisation State = "stopped_by_organisation"
	StateBrokenByKeyChange     State = "broken_by_key_change"
	StateHeldForSecurity       State = "held_for_security"
	StateDisconnected          State = "disconnected"
)

// Actor says who acts. The caller derives it from the session's roles, never from a request body.
type Actor string

const (
	ByPerson   Actor = "person"
	ByOperator Actor = "operator"
)

// Action names a sign-in proof's one action.
type Action string

const (
	ActionResume      Action = "resume"
	ActionDisconnect  Action = "disconnect"
	ActionSetExpiry   Action = "set_expiry"
	ActionAcceptOffer Action = "accept_offer"
)

// What names a recorded change.
type What string

const (
	WhatConnected     What = "CONNECTION_CREATED"
	WhatPaused        What = "CONNECTION_PAUSED"
	WhatResumed       What = "CONNECTION_RESUMED"
	WhatStopped       What = "CONNECTION_STOPPED"
	WhatNarrowed      What = "CONNECTION_NARROWED"
	WhatAlwaysAsk     What = "CONNECTION_ALWAYS_ASK"
	WhatDisconnected  What = "CONNECTION_DISCONNECTED"
	WhatExpirySet     What = "CONNECTION_EXPIRY_SET"
	WhatOfferAccepted What = "CONNECTION_OFFER_ACCEPTED"
	WhatKeyBroken     What = "CONNECTION_KEY_BROKEN"
	WhatKeyRotated    What = "CONNECTION_KEY_ROTATED"
)

// KeyChange says how an agent's key changed, as the operator's verification found it.
type KeyChange string

const (
	KeyRotationVerified     KeyChange = "verified"
	KeyRotationUnrecognised KeyChange = "unrecognised"
)

var (
	ErrNotOffered        = errors.New("connection: the choice is not in the offer")
	ErrAboveCeiling      = errors.New("connection: the choice is above the enterprise ceiling")
	ErrExpiryInPast      = errors.New("connection: the expiry is not in the future")
	ErrProofNotBound     = errors.New("connection: the sign-in proof is not bound to this action and this connection")
	ErrProofStale        = errors.New("connection: the sign-in proof is not fresh")
	ErrOperatorPause     = errors.New("connection: the organisation stopped this agent, and only the organisation can resume it")
	ErrBrokenByKeyChange = errors.New("connection: an unrecognised key change broke it, and only the connect flow restores it")
	ErrDisconnected      = errors.New("connection: it is disconnected")
	ErrWouldWiden        = errors.New("connection: the change would widen the permission")
)

// Offer is what the enterprise's approved operations can grant, per group (the consent screen's choices).
type Offer struct{ Look, Change, Sensitive []string }

// Ceiling is the set of choices the enterprise allows this person; nothing is granted above it.
type Ceiling struct{ Allowed []string }

// Choice is the person's answer. Empty lists switch nothing on. There is no delegation member (R12).
type Choice struct {
	Look, Change, Sensitive []string
	ExcludeRefs             []string
	ExpiresAt               *time.Time
}

// Grants are the person's own grants, apart from the enterprise's restrictions.
type Grants struct{ Look, Change, Sensitive []string }

func (g Grants) all() []string {
	return slices.Concat(g.Look, g.Change, g.Sensitive)
}

// Proof is a fresh sign-in proof bound to one action on one connection.
type Proof struct {
	Ref        string
	Action     Action
	Connection string
	IssuedAt   time.Time
}

// Change is what the caller records: who, what, before and after.
type Change struct {
	Who    string
	What   What
	Before string
	After  string
	At     time.Time
}

// Connection is one person's connection of one agent. Version is the version of the standing permission.
type Connection struct {
	Ref, Person string
	State       State
	AlwaysAsk   bool
	Version     int
	Grants      Grants
	ExcludeRefs []string
	ExpiresAt   *time.Time
}

func summary(c Connection) string {
	return strings.Join([]string{string(c.State), "v" + itoa(c.Version), "look=" + strings.Join(c.Grants.Look, ","), "change=" + strings.Join(c.Grants.Change, ","), "sensitive=" + strings.Join(c.Grants.Sensitive, ",")}, ";")
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b []byte
	for ; n > 0; n /= 10 {
		b = append([]byte{byte('0' + n%10)}, b...)
	}
	return string(b)
}

func subset(chosen, offered []string) bool {
	for _, c := range chosen {
		if !slices.Contains(offered, c) {
			return false
		}
	}
	return true
}

// Connect records a new connection. Nothing is granted that the person did not choose, that was not offered, or that is above the ceiling.
func Connect(ref, person string, offer Offer, choice Choice, ceiling Ceiling, now time.Time) (Connection, Change, error) {
	if !subset(choice.Look, offer.Look) || !subset(choice.Change, offer.Change) || !subset(choice.Sensitive, offer.Sensitive) {
		return Connection{}, Change{}, ErrNotOffered
	}
	g := Grants{Look: slices.Clone(choice.Look), Change: slices.Clone(choice.Change), Sensitive: slices.Clone(choice.Sensitive)}
	if !subset(g.all(), ceiling.Allowed) {
		return Connection{}, Change{}, ErrAboveCeiling
	}
	if choice.ExpiresAt != nil && !choice.ExpiresAt.After(now) {
		return Connection{}, Change{}, ErrExpiryInPast
	}
	c := Connection{Ref: ref, Person: person, State: StateActive, Version: 1, Grants: g, ExcludeRefs: slices.Clone(choice.ExcludeRefs), ExpiresAt: choice.ExpiresAt}
	return c, Change{Who: person, What: WhatConnected, After: summary(c), At: now}, nil
}

func (c Connection) change(who string, what What, next Connection, at time.Time) (Connection, Change, error) {
	return next, Change{Who: who, What: what, Before: summary(c), After: summary(next), At: at}, nil
}

// PersonCanResume is false for an organisation pause or stop, a key-change break, a security hold and a disconnect (E8; OD-P-411).
func (c Connection) PersonCanResume() bool { return c.State == StatePausedByYou }

// Pause narrows. A person's pause never replaces an organisation's pause or stop, and an operator's pause never replaces a stop, a key-change break or a security hold: a stronger state stays as it is (E8).
func (c Connection) Pause(by Actor, at time.Time) (Connection, Change, error) {
	if c.State == StateDisconnected {
		return c, Change{}, ErrDisconnected
	}
	n := c
	switch by {
	case ByOperator:
		switch c.State {
		case StateStoppedByOrganisation, StateBrokenByKeyChange, StateHeldForSecurity:
			return c, Change{Who: "operator", What: WhatPaused, Before: summary(c), After: summary(c), At: at}, nil
		}
		n.State = StatePausedByOrganisation
	default:
		if c.State != StateActive {
			return c, Change{Who: c.Person, What: WhatPaused, Before: summary(c), After: summary(c), At: at}, nil
		}
		n.State = StatePausedByYou
	}
	who := c.Person
	if by == ByOperator {
		who = "operator"
	}
	return c.change(who, WhatPaused, n, at)
}

// Stop is an enterprise stop. The person cannot resume it.
func (c Connection) Stop(by Actor, at time.Time) (Connection, Change, error) {
	if by != ByOperator {
		return c, Change{}, ErrOperatorPause
	}
	if c.State == StateDisconnected {
		return c, Change{}, ErrDisconnected
	}
	n := c
	n.State = StateStoppedByOrganisation
	return c.change("operator", WhatStopped, n, at)
}

// Resume re-enables a person's own pause. It needs a proof bound to this action and this connection, fresh within maxAge (a value the caller reads from configuration; zero refuses).
func (c Connection) Resume(by Actor, p Proof, now time.Time, maxAge time.Duration) (Connection, Change, error) {
	switch c.State {
	case StateDisconnected:
		return c, Change{}, ErrDisconnected
	case StateBrokenByKeyChange:
		return c, Change{}, ErrBrokenByKeyChange
	case StatePausedByOrganisation, StateStoppedByOrganisation, StateHeldForSecurity:
		return c, Change{}, ErrOperatorPause
	}
	if by != ByPerson || c.State != StatePausedByYou {
		return c, Change{}, ErrOperatorPause
	}
	if err := c.checkProof(p, ActionResume, now, maxAge); err != nil {
		return c, Change{}, err
	}
	n := c
	n.State = StateActive
	return c.change(c.Person, WhatResumed, n, now)
}

// KeyChanged applies the operator's finding on a key change: a verified rotation keeps the connection, an unrecognised change breaks it until the person connects again.
func (c Connection) KeyChanged(k KeyChange, at time.Time) (Connection, Change, error) {
	if c.State == StateDisconnected {
		return c, Change{}, ErrDisconnected
	}
	if k == KeyRotationVerified {
		return c, Change{Who: "operator", What: WhatKeyRotated, Before: summary(c), After: summary(c), At: at}, nil
	}
	n := c
	n.State = StateBrokenByKeyChange
	return c.change("operator", WhatKeyBroken, n, at)
}

// AlwaysAskMe only narrows: it sets the flag and changes nothing else, and it never switches the enterprise's agent on or off.
func (c Connection) AlwaysAskMe(at time.Time) (Connection, Change, error) {
	if c.State == StateDisconnected {
		return c, Change{}, ErrDisconnected
	}
	n := c
	n.AlwaysAsk = true
	return c.change(c.Person, WhatAlwaysAsk, n, at)
}

// Narrow keeps only grants the connection already holds, and versions the permission. It never widens (widening is a new connect with a fresh sign-in).
func (c Connection) Narrow(to Grants, at time.Time) (Connection, Change, error) {
	if c.State == StateDisconnected {
		return c, Change{}, ErrDisconnected
	}
	if !subset(to.Look, c.Grants.Look) || !subset(to.Change, c.Grants.Change) || !subset(to.Sensitive, c.Grants.Sensitive) {
		return c, Change{}, ErrWouldWiden
	}
	n := c
	n.Grants = Grants{Look: slices.Clone(to.Look), Change: slices.Clone(to.Change), Sensitive: slices.Clone(to.Sensitive)}
	n.Version = c.Version + 1
	return c.change(c.Person, WhatNarrowed, n, at)
}

// Disconnect removes every grant. It is final: the connection comes back only through the connect flow.
func (c Connection) Disconnect(at time.Time) (Connection, Change, error) {
	n := c
	n.State = StateDisconnected
	n.Grants = Grants{}
	n.Version = c.Version + 1
	return c.change(c.Person, WhatDisconnected, n, at)
}

// Allowed is what the connection allows at one moment.
type Allowed struct {
	grants   []string
	excluded []string
}

// Allows says whether a choice id is allowed.
func (a Allowed) Allows(choice string) bool { return slices.Contains(a.grants, choice) }

// Excludes says whether a record is excluded.
func (a Allowed) Excludes(ref string) bool { return slices.Contains(a.excluded, ref) }

// Effective is what the connection allows at `now`: nothing when it is not active or its permission has expired.
func (c Connection) Effective(now time.Time) Allowed {
	if c.State != StateActive || (c.ExpiresAt != nil && !now.Before(*c.ExpiresAt)) {
		return Allowed{excluded: c.ExcludeRefs}
	}
	return Allowed{grants: c.Grants.all(), excluded: c.ExcludeRefs}
}

// checkProof holds one rule for every act that widens or re-enables: the proof names this action on this connection and is fresh within maxAge (a configured value; zero refuses).
func (c Connection) checkProof(p Proof, action Action, now time.Time, maxAge time.Duration) error {
	if p.Ref == "" || p.Action != action || p.Connection != c.Ref {
		return ErrProofNotBound
	}
	if maxAge <= 0 || p.IssuedAt.After(now) || now.Sub(p.IssuedAt) > maxAge {
		return ErrProofStale
	}
	return nil
}

// ownable reports whether the person may still change this connection: it is active or the person's own pause. Any organisation state, a key-change break, a hold or a disconnect is not theirs to change.
func (c Connection) ownable() error {
	switch c.State {
	case StateActive, StatePausedByYou:
		return nil
	case StateDisconnected:
		return ErrDisconnected
	case StateBrokenByKeyChange:
		return ErrBrokenByKeyChange
	}
	return ErrOperatorPause
}

// SetExpiry sets or moves the permission's end. It can lengthen what the agent may do, so it needs a fresh sign-in bound to this one action; only the person does it, and not on a connection someone else stopped.
func (c Connection) SetExpiry(by Actor, p Proof, to *time.Time, now time.Time, maxAge time.Duration) (Connection, Change, error) {
	if err := c.ownable(); err != nil {
		return c, Change{}, err
	}
	if by != ByPerson {
		return c, Change{}, ErrOperatorPause
	}
	if err := c.checkProof(p, ActionSetExpiry, now, maxAge); err != nil {
		return c, Change{}, err
	}
	if to != nil && !to.After(now) {
		return c, Change{}, ErrExpiryInPast
	}
	n := c
	n.ExpiresAt = to
	n.Version = c.Version + 1
	return c.change(c.Person, WhatExpirySet, n, now)
}

// AcceptOffer adds grants the enterprise offers, within the offer and the enterprise ceiling. It widens, so it needs a fresh sign-in bound to this one action, and the new grants are the person's whole set after the change.
func (c Connection) AcceptOffer(by Actor, p Proof, to Grants, offer Offer, ceiling Ceiling, now time.Time, maxAge time.Duration) (Connection, Change, error) {
	if err := c.ownable(); err != nil {
		return c, Change{}, err
	}
	if by != ByPerson {
		return c, Change{}, ErrOperatorPause
	}
	if err := c.checkProof(p, ActionAcceptOffer, now, maxAge); err != nil {
		return c, Change{}, err
	}
	if !subset(to.Look, offer.Look) || !subset(to.Change, offer.Change) || !subset(to.Sensitive, offer.Sensitive) {
		return c, Change{}, ErrNotOffered
	}
	if !subset(to.all(), ceiling.Allowed) {
		return c, Change{}, ErrAboveCeiling
	}
	n := c
	n.Grants = Grants{Look: slices.Clone(to.Look), Change: slices.Clone(to.Change), Sensitive: slices.Clone(to.Sensitive)}
	n.Version = c.Version + 1
	return c.change(c.Person, WhatOfferAccepted, n, now)
}
