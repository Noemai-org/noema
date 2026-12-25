package portread_test

// CAP-01 part 4 (A1548; REQ-CAP-003; EC-E08; INV-12, AGENT-07, AGENT-16): each read asks the circuit of its source's read capability, for the session's tenant. A read the circuit refuses
// is never made: it is CIRCUIT_OPEN (UNAVAILABLE) evidence with no bytes, and the other sources are still read. A read that was made is settled by what it says about the source. The read
// timeout is still the configured one (A1548: NOEMA_READ_TIMEOUT_MS is unchanged). Fake ports, fake circuits; SYNTHETIC.

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/adapters"
	"github.com/Noemai-org/noema/services/core/evidence/layer"
	"github.com/Noemai-org/noema/services/core/evidence/portread"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/sourceread"
)

type permit struct {
	c   *circuits
	cap string
}

func (p permit) Done(ok bool) error {
	p.c.settled = append(p.c.settled, p.cap+map[bool]string{true: ":ok", false: ":fail"}[ok])
	return nil
}
func (p permit) Release() { p.c.settled = append(p.c.settled, p.cap+":released") }

type circuits struct {
	open    map[string]bool // capability -> refused
	known   map[string]bool // capability -> has a circuit
	asked   []string        // tenant/capability
	settled []string
}

func (c *circuits) Allow(tenantID, capabilityID string) (portread.CircuitPermit, error) {
	c.asked = append(c.asked, tenantID+"/"+capabilityID)
	if !c.known[capabilityID] {
		return nil, errors.New("synthetic: no circuit")
	}
	if c.open[capabilityID] {
		return nil, errors.New("synthetic: open")
	}
	return permit{c: c, cap: capabilityID}, nil
}

const (
	capPrimary = "pk.cap.read_a"
	capSwitch  = "pk.cap.read_b"
	capDest    = "pk.cap.read_c"
)

func guarded(p *ports, rec *recorder, c *circuits) *portread.TransactionReader {
	r := reader(p, rec)
	r.Sources.Primary.ReadCapability, r.Sources.Switch.ReadCapability, r.Sources.Destination.ReadCapability = capPrimary, capSwitch, capDest
	r.Circuits = c
	return r
}

func allKnown() *circuits {
	return &circuits{open: map[string]bool{}, known: map[string]bool{capPrimary: true, capSwitch: true, capDest: true}}
}

func TestEachReadAsksItsCapabilitysCircuitForTheSessionsTenant(t *testing.T) {
	p, rec, c := healthy(), &recorder{}, allKnown()
	if _, err := run(t, guarded(p, rec, c)); err != nil {
		t.Fatal(err)
	}
	want := []string{"ten_aa/" + capPrimary, "ten_aa/" + capSwitch, "ten_aa/" + capDest}
	if len(c.asked) != 3 || c.asked[0] != want[0] || c.asked[1] != want[1] || c.asked[2] != want[2] {
		t.Fatalf("asked %v; want %v", c.asked, want)
	}
	if len(c.settled) != 3 || c.settled[0] != capPrimary+":ok" || c.settled[1] != capSwitch+":ok" || c.settled[2] != capDest+":ok" {
		t.Fatalf("settled %v; want each healthy once", c.settled)
	}
}

func TestARefusedReadIsNeverMadeAndIsUnavailableEvidence(t *testing.T) {
	for name, refuse := range map[string]func(c *circuits){
		"an open circuit": func(c *circuits) { c.open[capSwitch] = true },
		"no circuit for the capability (fail closed)": func(c *circuits) { delete(c.known, capSwitch) },
	} {
		p, rec, c := healthy(), &recorder{}, allKnown()
		refuse(c)
		items, err := run(t, guarded(p, rec, c))
		if err != nil || len(items) != 3 {
			t.Fatalf("%s: items %d err %v; want 3 and no error", name, len(items), err)
		}
		for _, call := range p.calls {
			if call == "switch" {
				t.Fatalf("%s: the refused read was made (%v)", name, p.calls)
			}
		}
		o := rec.got[1]
		if o.Read.Class != layer.ReadCircuitOpen || status(o) != contracts.EnumsV1FactStatusUNAVAILABLE || !o.NoBytes || o.RawHash != "" || o.Payload != nil {
			t.Fatalf("%s: class %s status %s nobytes %v raw %q payload %v; want CIRCUIT_OPEN, UNAVAILABLE, no bytes, no payload", name, o.Read.Class, status(o), o.NoBytes, o.RawHash, o.Payload != nil)
		}
		if status(rec.got[0]) != contracts.EnumsV1FactStatusKNOWN || status(rec.got[2]) != contracts.EnumsV1FactStatusKNOWN {
			t.Fatalf("%s: the other sources were not read", name)
		}
		for _, s := range c.settled {
			if s[:len(capSwitch)] == capSwitch {
				t.Fatalf("%s: a read that was never made was settled: %v", name, c.settled)
			}
		}
	}
}

func TestAReadThatWasMadeIsSettledByWhatItSaysAboutTheSource(t *testing.T) {
	for name, c := range map[string]struct {
		read func(context.Context, adapters.Scope, string) (adapters.SwitchRead, error)
		want string
	}{
		"a timeout counts (A1548)": {func(context.Context, adapters.Scope, string) (adapters.SwitchRead, error) {
			return adapters.SwitchRead{}, &adapters.ReadError{Failure: adapters.ReadUnavailable, RawCode: "TIMEOUT"}
		}, ":fail"},
		"an answer that says unavailable": {func(context.Context, adapters.Scope, string) (adapters.SwitchRead, error) {
			return adapters.SwitchRead{Unavailable: true, Provenance: prov}, nil
		}, ":fail"},
		"a record not found is an answer": {func(context.Context, adapters.Scope, string) (adapters.SwitchRead, error) {
			return adapters.SwitchRead{}, &adapters.ReadError{Failure: adapters.ReadNotFound, RawCode: "404:NOT_FOUND", RawHash: hash}
		}, ":ok"},
		"our own invalid request is given back": {func(context.Context, adapters.Scope, string) (adapters.SwitchRead, error) {
			return adapters.SwitchRead{}, &adapters.ReadError{Failure: adapters.ReadInvalid, RawCode: "FIN:ref"}
		}, ":released"},
	} {
		p, rec, cs := healthy(), &recorder{}, allKnown()
		p.sw = c.read
		if _, err := run(t, guarded(p, rec, cs)); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if len(cs.settled) != 3 || cs.settled[1] != capSwitch+c.want {
			t.Fatalf("%s: settled %v; want the switch read %s, once", name, cs.settled, c.want)
		}
	}
}

// An answer the reader cannot use counts against the source, once, as the same failure from the connector does; the other reads are settled by their own answers.
func TestAnAnswerThatCannotBeUsedCountsAgainstTheSource(t *testing.T) {
	for name, edit := range map[string]func(*sourceread.Answer){
		"it does not fit the request":     func(a *sourceread.Answer) { a.Observations = nil },
		"its payload cannot be held":      func(a *sourceread.Answer) { a.Observations[0].Payload = json.RawMessage(`{"size":0.5}`) },
		"it is not labelled as synthetic": func(a *sourceread.Answer) { a.Provenance.Synthetic = false },
	} {
		c := allKnown()
		r := generic(&gSource{edit: map[string]func(*sourceread.Answer){gSwitch: edit}}, &recorder{})
		r.Sources.Primary.ReadCapability, r.Sources.Switch.ReadCapability, r.Sources.Destination.ReadCapability, r.Sources.Finality.ReadCapability = capPrimary, capSwitch, capDest, capDest
		r.Circuits = c
		if err := gRead(t, r); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if want := []string{capPrimary + ":ok", capSwitch + ":fail", capDest + ":ok"}; !slices.Equal(c.settled, want) {
			t.Errorf("%s: settled %v; want %v", name, c.settled, want)
		}
	}
}

func TestTheReadTimeoutIsStillTheConfiguredOne(t *testing.T) { // A1548: NOEMA_READ_TIMEOUT_MS unchanged (AGENT-16)
	p, rec := healthy(), &recorder{}
	r := guarded(p, rec, allKnown())
	r.ReadTimeout = 2 * time.Second
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	parent, _ := ctx.Deadline()
	if _, err := r.ReadTransaction(ctx, portScope, "corr_synthetic", "TX1"); err != nil {
		t.Fatal(err)
	}
	if len(p.budgets) != 3 {
		t.Fatalf("%d calls with a deadline, want 3", len(p.budgets))
	}
	for i, d := range p.budgets {
		// the call's deadline is the configured two seconds from the call, minutes before the caller's own (no wall clock is read here)
		if parent.Sub(d) < 9*time.Minute {
			t.Errorf("call %d: deadline %v is not the configured 2s of the call (parent deadline %v)", i, d, parent)
		}
	}
}

func TestCircuitsWithASourceThatNamesNoReadCapabilityReadNothing(t *testing.T) {
	p, rec := healthy(), &recorder{}
	r := guarded(p, rec, allKnown())
	r.Sources.Switch.ReadCapability = ""
	if _, err := run(t, r); err == nil || len(p.calls) != 0 {
		t.Fatalf("err %v, calls %v; want the configuration refused and nothing read", err, p.calls)
	}
}
