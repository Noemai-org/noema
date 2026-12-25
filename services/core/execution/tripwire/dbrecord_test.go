package tripwire_test

// EXE-13: what the recorder refuses to write, the hash a firing carries, and the join of a tenant's packs (REQ-OPS-002, REQ-AUD-001; A1529, A1768, A1960). The writes themselves are proved on
// PostgreSQL by cmd/core's composed tests. SYNTHETIC data only.

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Noemai-org/noema/services/core/execution/brake"
	"github.com/Noemai-org/noema/services/core/execution/tripwire"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	idgen "github.com/Noemai-org/noema/services/core/platform/ids"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

var errNoLogin = errors.New("synthetic: the login does not answer")

type noLogin struct{ asked int }

func (n *noLogin) Begin(context.Context) (pgx.Tx, error) { n.asked++; return nil, errNoLogin }

func TestAFiringTheEventCannotNameIsRefusedBeforeTheRecordIsAsked(t *testing.T) {
	db := &noLogin{}
	clk := clock.NewManual(time.Date(2026, 12, 24, 9, 0, 0, 0, time.UTC))
	r := &tripwire.PGRecorder{TenantID: "ten_aa", DB: db, Appender: &chain.Appender{Clock: clk, IDs: idgen.New(clk, nil)}, Timeout: time.Second}
	whole := tripwire.Firing{TenantID: "ten_aa", RuleID: "x.trip.a", Signal: tripwire.SignalStaleVersionRejections, RulesHash: "sha256:" + strings.Repeat("a", 64), Scope: capScope("syn.cap.a")}
	for name, change := range map[string]func(*tripwire.Firing){
		"no rule":          func(f *tripwire.Firing) { f.RuleID = "" },
		"no signal":        func(f *tripwire.Firing) { f.Signal = "" },
		"no document":      func(f *tripwire.Firing) { f.RulesHash = "" },
		"no key":           func(f *tripwire.Firing) { f.Scope.Key = "" },
		"the whole tenant": func(f *tripwire.Firing) { f.Scope = brake.Scope{Kind: brake.Tenant, Key: "ten_aa"} },
	} {
		f := whole
		change(&f)
		if err := r.Incident(context.Background(), f, false); !errors.Is(err, tripwire.ErrFiring) {
			t.Errorf("%s: %v; want ErrFiring", name, err)
		}
	}
	for _, tenant := range []string{"ten_bb", ""} { // REQ-SEC-004: another tenant's firing never enters this tenant's Record
		f := whole
		f.TenantID = tenant
		if err := r.Incident(context.Background(), f, false); !errors.Is(err, tripwire.ErrTenant) {
			t.Errorf("a firing of %q: %v; want ErrTenant", tenant, err)
		}
	}
	if db.asked != 0 {
		t.Fatalf("the login was asked %d times for firings that cannot be named", db.asked)
	}
	if err := r.Incident(context.Background(), whole, false); !errors.Is(err, errNoLogin) {
		t.Fatalf("a whole firing: %v; want the login's error", err)
	}
	r.Timeout = 0
	if err := r.RulesRefused(context.Background(), "reason"); !errors.Is(err, tripwire.ErrRecorderConfig) {
		t.Fatalf("no timeout: %v; want ErrRecorderConfig", err)
	}
}

func TestAFiringCarriesItsSignalAndTheHashOfItsOwnDocument(t *testing.T) {
	body := doc(capRule)
	set, err := tripwire.LoadRules(strings.NewReader(body), "x", registeredCaps)
	if err != nil {
		t.Fatal(err)
	}
	fired, err := set.Evaluate([]tripwire.Observation{{Signal: tripwire.SignalStaleVersionRejections, Count: 1000, Principals: 1000}})
	if err != nil || len(fired) != 1 || fired[0].Signal != tripwire.SignalStaleVersionRejections || fired[0].RulesHash != fmt.Sprintf("sha256:%x", sha256.Sum256([]byte(body))) {
		t.Fatalf("fired %+v, %v", fired, err)
	}
	if _, err := tripwire.Join(set, set); !errors.Is(err, tripwire.ErrRule) {
		t.Errorf("one id twice: %v", err)
	}
	for name, sets := range map[string][]*tripwire.Set{"none": nil, "a missing one": {set, nil}} {
		if got, err := tripwire.Join(sets...); got != nil || !errors.Is(err, tripwire.ErrNoRules) {
			t.Errorf("%s: %v, %v", name, got, err)
		}
	}
}
