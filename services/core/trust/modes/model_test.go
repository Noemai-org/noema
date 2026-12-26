package modes_test

// TRU-21 (P1; REQ-TRU-017; SoT v1.18 §39, PLAT-FR-18, BD-17): the mode data model. Every value below is a SYNTHETIC test value (AGENT-25); no threshold is set here (AGENT-16).

import (
	"errors"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/trust/modes"
)

var t0 = time.Date(2026, 12, 22, 9, 0, 0, 0, time.UTC)

func cfg(read bool, w modes.WriteMode) modes.Config {
	return modes.Config{TenantID: "ten_synthetic", CapabilityID: "tst.cap.example_write", Version: 1, ReadEnabled: read, WriteMode: w, ChangedBy: "operator:op_synthetic_1", ChangedAt: t0}
}

// REQ-TRU-017: the five operator states are views of the two fields (SoT §39 "Mode data model").
func TestTheFiveStatesAreViewsOfTheTwoFields(t *testing.T) {
	for _, c := range []struct {
		read bool
		w    modes.WriteMode
		want modes.Mode
	}{
		{false, modes.WriteOff, modes.Off},
		{true, modes.WriteOff, modes.Read},
		{true, modes.WriteShadow, modes.Shadow},
		{true, modes.WriteAssisted, modes.Assisted},
		{true, modes.WriteGoverned, modes.Governed},
	} {
		if got := cfg(c.read, c.w).Requested(); got != c.want {
			t.Errorf("read=%v write=%s: state %s, want %s", c.read, c.w, got, c.want)
		}
	}
}

// REQ-TRU-017 (INV-17-style fail closed): SHADOW, ASSISTED and GOVERNED require reads, and an unknown write mode is not a config.
func TestAWriteModeNeedsReadsAndAKnownName(t *testing.T) {
	for _, w := range []modes.WriteMode{modes.WriteShadow, modes.WriteAssisted, modes.WriteGoverned} {
		if err := cfg(false, w).Validate(); err == nil {
			t.Errorf("%s with reads off was accepted", w)
		}
	}
	for _, w := range []modes.WriteMode{"", "READ", "governed", "GOVERNED ", "AUTO"} {
		if err := cfg(true, w).Validate(); err == nil {
			t.Errorf("write mode %q was accepted", w)
		}
	}
	for _, ok := range []modes.Config{cfg(false, modes.WriteOff), cfg(true, modes.WriteOff), cfg(true, modes.WriteGoverned)} {
		if err := ok.Validate(); err != nil {
			t.Errorf("%+v refused: %v", ok, err)
		}
	}
}

// REQ-TRU-017: a config with no version, no tenant, a bad capability or segment, no author or an inverted window is not a config (fail closed).
func TestAMalformedConfigIsRefused(t *testing.T) {
	bad := map[string]func(*modes.Config){
		"version 0":         func(c *modes.Config) { c.Version = 0 },
		"negative version":  func(c *modes.Config) { c.Version = -1 },
		"no tenant":         func(c *modes.Config) { c.TenantID = "" },
		"bad tenant":        func(c *modes.Config) { c.TenantID = "tenant one" },
		"no capability":     func(c *modes.Config) { c.CapabilityID = "" },
		"bad capability":    func(c *modes.Config) { c.CapabilityID = "Example Write" },
		"upper segment":     func(c *modes.Config) { c.Segment = "Retail" },
		"no author":         func(c *modes.Config) { c.ChangedBy = "" },
		"author not person": func(c *modes.Config) { c.ChangedBy = "admin:op_synthetic_1" },
		"inverted window":   func(c *modes.Config) { c.Window = modes.Window{NotBefore: t0.Add(time.Hour), NotAfter: t0} },
		"empty window":      func(c *modes.Config) { c.Window = modes.Window{NotBefore: t0, NotAfter: t0} },
	}
	for name, mut := range bad {
		c := cfg(true, modes.WriteGoverned)
		mut(&c)
		if err := c.Validate(); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

// REQ-TRU-017 ("plus segment and time window"): outside its window a setting is inactive, never the nearest mode; the bounds are inclusive at the start and exclusive at the end.
func TestOutsideItsWindowASettingIsInactive(t *testing.T) {
	c := cfg(true, modes.WriteGoverned)
	c.Window = modes.Window{NotBefore: t0, NotAfter: t0.Add(time.Hour)}
	for _, tc := range []struct {
		at   time.Time
		want modes.Mode
	}{
		{t0.Add(-time.Nanosecond), modes.Off}, {t0, modes.Governed}, {t0.Add(time.Hour - time.Nanosecond), modes.Governed}, {t0.Add(time.Hour), modes.Off},
	} {
		if got := c.Active(tc.at); got != tc.want {
			t.Errorf("at %s: %s, want %s", tc.at.Format(time.RFC3339Nano), got, tc.want)
		}
	}
	open := cfg(true, modes.WriteAssisted)
	if open.Active(t0.Add(1000*time.Hour)) != modes.Assisted || open.Active(t0.Add(-1000*time.Hour)) != modes.Assisted {
		t.Error("a setting with no window is active at every time")
	}
}

// REQ-TRU-017: the order OFF < READ < SHADOW < ASSISTED < GOVERNED is the order of authority, and names parse exactly.
func TestTheOrderOfAuthorityAndNames(t *testing.T) {
	order := []modes.Mode{modes.Off, modes.Read, modes.Shadow, modes.Assisted, modes.Governed}
	for i := 1; i < len(order); i++ {
		if !(order[i-1] < order[i]) {
			t.Errorf("%s is not below %s", order[i-1], order[i])
		}
	}
	for _, m := range order {
		back, err := modes.ParseMode(m.String())
		if err != nil || back != m {
			t.Errorf("%s does not round-trip: %v %v", m, back, err)
		}
	}
	for _, s := range []string{"", "off", "Read", "AUTONOMOUS", "GOVERNED "} {
		if _, err := modes.ParseMode(s); err == nil {
			t.Errorf("%q parsed", s)
		}
	}
}

// REQ-TRU-017 (SoT §39 "Mode rules"): the rows of the table. READ and SHADOW perform zero writes and dispatch nothing; READ produces no authorisation decision; SHADOW decides, records and
// prompts nobody; ASSISTED asks for approval of every action; GOVERNED does not; OFF does nothing.
func TestEachModePerformsExactlyItsRow(t *testing.T) {
	want := map[modes.Mode]modes.Behaviour{
		modes.Off:      {},
		modes.Read:     {Reads: true},
		modes.Shadow:   {Reads: true, Decides: true, RecordsWouldHave: true},
		modes.Assisted: {Reads: true, Decides: true, RequiresApproval: true, IssuesGrants: true, Dispatches: true},
		modes.Governed: {Reads: true, Decides: true, IssuesGrants: true, Dispatches: true, HandsOffOutsideCaps: true},
	}
	for m, w := range want {
		if got := modes.BehaviourOf(m); got != w {
			t.Errorf("%s: %+v, want %+v", m, got, w)
		}
	}
	for _, m := range []modes.Mode{modes.Off, modes.Read, modes.Shadow} {
		if b := modes.BehaviourOf(m); b.IssuesGrants || b.Dispatches {
			t.Errorf("%s writes or issues a grant", m)
		}
	}
	if modes.BehaviourOf(modes.Mode(99)) != (modes.Behaviour{}) || modes.BehaviourOf(modes.Mode(-1)) != (modes.Behaviour{}) {
		t.Error("an unknown mode does something")
	}
}

// A refusal is typed: a caller reads its code, never its text (AGENTS §7).
func TestARefusalIsTyped(t *testing.T) {
	err := error(&modes.Refusal{Code: modes.CodeStaleVersion, Reason: "the setting changed"})
	if !errors.Is(err, modes.ErrRefused) || modes.CodeOf(err) != modes.CodeStaleVersion {
		t.Errorf("code %q, is-refused %v", modes.CodeOf(err), errors.Is(err, modes.ErrRefused))
	}
	if modes.CodeOf(errors.New("other")) != "" || modes.CodeOf(nil) != "" {
		t.Error("a foreign error has a code")
	}
}
