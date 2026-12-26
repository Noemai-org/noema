package modes

import (
	"fmt"
	"regexp"
	"time"
)

// Mode is one of the five operator states of SoT §39, in the order of authority OFF < READ < SHADOW < ASSISTED < GOVERNED. The zero value is OFF: a value nobody set allows nothing.
type Mode int

// The five states.
const (
	Off Mode = iota
	Read
	Shadow
	Assisted
	Governed
)

var modeNames = [...]string{"OFF", "READ", "SHADOW", "ASSISTED", "GOVERNED"}

// String is the state's name; a value outside the five is "UNKNOWN".
func (m Mode) String() string {
	if m < Off || m > Governed {
		return "UNKNOWN"
	}
	return modeNames[m]
}

// ParseMode reads a state's exact name.
func ParseMode(s string) (Mode, error) {
	for i, n := range modeNames {
		if s == n {
			return Mode(i), nil
		}
	}
	return Off, fmt.Errorf("modes: %q is not one of the five modes", s)
}

func valid(m Mode) bool { return m >= Off && m <= Governed }

// WriteMode is the second field of the data model.
type WriteMode string

// The four write modes.
const (
	WriteOff      WriteMode = "OFF"
	WriteShadow   WriteMode = "SHADOW"
	WriteAssisted WriteMode = "ASSISTED"
	WriteGoverned WriteMode = "GOVERNED"
)

func (w WriteMode) known() bool {
	return w == WriteOff || w == WriteShadow || w == WriteAssisted || w == WriteGoverned
}

// Window is the time during which a setting is active: from NotBefore (inclusive) to NotAfter (exclusive). A zero bound is unbounded on that side.
type Window struct{ NotBefore, NotAfter time.Time }

func (w Window) valid() bool {
	return w.NotBefore.IsZero() || w.NotAfter.IsZero() || w.NotAfter.After(w.NotBefore)
}

// Contains reports whether t is inside the window.
func (w Window) Contains(t time.Time) bool {
	return (w.NotBefore.IsZero() || !t.Before(w.NotBefore)) && (w.NotAfter.IsZero() || t.Before(w.NotAfter))
}

// within reports whether every instant of w is an instant of o.
func (w Window) within(o Window) bool {
	if !o.NotBefore.IsZero() && (w.NotBefore.IsZero() || w.NotBefore.Before(o.NotBefore)) {
		return false
	}
	if !o.NotAfter.IsZero() && (w.NotAfter.IsZero() || w.NotAfter.After(o.NotAfter)) {
		return false
	}
	return true
}

func (w Window) equal(o Window) bool {
	return w.NotBefore.Equal(o.NotBefore) && w.NotAfter.Equal(o.NotAfter)
}

// Config is one version of the mode setting of one capability (contracts/schemas/mode-config.v1.json). Versions are immutable: a change is the next version.
type Config struct {
	TenantID     string
	CapabilityID string
	Segment      string // "" is the capability's default setting
	Version      int64  // from 1, one more for each change
	ReadEnabled  bool
	WriteMode    WriteMode
	Window       Window
	ChangedBy    string // "operator:<id>", from the verified operator identity
	ChangedAt    time.Time
}

var (
	tenantRe     = regexp.MustCompile(`^ten_[0-9A-Za-z]{2,32}$`)
	capabilityRe = regexp.MustCompile(`^[a-z][a-z0-9]*(\.[a-z][a-z0-9_]*)+$`)
	segmentRe    = regexp.MustCompile(`^([a-z][a-z0-9_]{0,31})?$`)
	operatorRe   = regexp.MustCompile(`^operator:[A-Za-z0-9][A-Za-z0-9_.-]{0,63}$`)
)

// Validate refuses a value that is not a setting: it is the contract's shape plus the rules the schema cannot hold.
func (c Config) Validate() error {
	switch {
	case !tenantRe.MatchString(c.TenantID):
		return fmt.Errorf("modes: the tenant is not an ID")
	case !capabilityRe.MatchString(c.CapabilityID):
		return fmt.Errorf("modes: the capability is not a pack capability ID")
	case !segmentRe.MatchString(c.Segment):
		return fmt.Errorf("modes: the segment is not a lower-case word")
	case c.Version < 1:
		return fmt.Errorf("modes: the version starts at 1")
	case !c.WriteMode.known():
		return fmt.Errorf("modes: the write mode is not OFF, SHADOW, ASSISTED or GOVERNED")
	case c.WriteMode != WriteOff && !c.ReadEnabled:
		return fmt.Errorf("modes: %s needs reads, because it needs evidence", c.WriteMode)
	case !c.Window.valid():
		return fmt.Errorf("modes: the window ends at or before it starts")
	case !operatorRe.MatchString(c.ChangedBy):
		return fmt.Errorf("modes: the author is not an operator principal")
	}
	return nil
}

// Requested is the operator state the two fields stand for: OFF is read off and write OFF; READ is read on and write OFF; the others are the write mode. A value that is not a setting is OFF.
func (c Config) Requested() Mode {
	switch {
	case c.WriteMode == WriteShadow && c.ReadEnabled:
		return Shadow
	case c.WriteMode == WriteAssisted && c.ReadEnabled:
		return Assisted
	case c.WriteMode == WriteGoverned && c.ReadEnabled:
		return Governed
	case c.WriteMode == WriteOff && c.ReadEnabled:
		return Read
	}
	return Off
}

// Active is the state in force at now before any cap: the setting's own state inside its window and OFF outside it (fail closed).
func (c Config) Active(now time.Time) Mode {
	if !c.Window.Contains(now) {
		return Off
	}
	return c.Requested()
}

// Behaviour is what a mode does, one row of the table of SoT §39. A mode that is not one of the five does nothing.
type Behaviour struct {
	Reads               bool // reads from the target and explains
	Decides             bool // runs a Trust authorisation decision
	RecordsWouldHave    bool // SHADOW: the Record carries the decision it would have made and that a confirmation or approval would have been required; nobody is prompted
	RequiresApproval    bool // ASSISTED: the named approver approves every action before it executes
	IssuesGrants        bool // a Decision Grant may be issued
	Dispatches          bool // a write may be dispatched to a target
	HandsOffOutsideCaps bool // GOVERNED: whatever is outside the caps is handed off to the enterprise's own channel, never held and never moved to ASSISTED
}

// BehaviourOf is the row of mode m.
func BehaviourOf(m Mode) Behaviour {
	switch m {
	case Read:
		return Behaviour{Reads: true}
	case Shadow:
		return Behaviour{Reads: true, Decides: true, RecordsWouldHave: true}
	case Assisted:
		return Behaviour{Reads: true, Decides: true, RequiresApproval: true, IssuesGrants: true, Dispatches: true}
	case Governed:
		return Behaviour{Reads: true, Decides: true, IssuesGrants: true, Dispatches: true, HandsOffOutsideCaps: true}
	}
	return Behaviour{}
}
