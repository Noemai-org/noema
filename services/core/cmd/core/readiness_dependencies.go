package main

import (
	"context"
	"errors"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// readiness_dependencies.go: /readyz refuses to report ready while a required dependency is down (OBS-05, P14; REQ-NFR-002, INV-16: a failed dependency never gives a green light;
// INV-30). The composition's own readiness says that every component is built; this says that what the components stand on answers now. Nothing here decides anything: a probe
// is a question to a dependency and the answer is yes or no.
//
// Required dependencies, each one probe:
//
//	record database    every served tenant's own Record login opens a read-only transaction (Postgres is the only authoritative store, INV-30)
//	trust database     every tenant's Trust login answers a ping
//	workflow engine    the connection the worker holds asks the Temporal server whether it is serving (Temporal runs the workflows and is never authoritative, INV-30)
//
// Not probed, and named so: the model service (the Interpreter's failure is already a refusal on the request path, ESCALATE or UNKNOWN, INV-16), the Execution and Outcome
// logins (the same Postgres; a login of its own that fails is a request-path failure), the enterprise's own systems (a connector that is down is a verdict, not readiness).

// dependencyProbeTimeout is the longest one readiness check waits for the dependencies. It is the bound the container's own health probe uses (main.go probeTimeout): no new number.
const dependencyProbeTimeout = probeTimeout

// dependency is one thing the core needs to be up. Name is fixed text with no value in it: it is what /readyz says, publicly.
type dependency struct {
	Name  string
	Check func(ctx context.Context) error
}

// healthChecker is what a Temporal connection offers for its server's health (the SDK's CheckHealth). A connection without it cannot say, and is not assumed healthy.
type healthChecker interface {
	CheckHealth(ctx context.Context) error
}

// withDependencies is inner plus the dependencies. inner's own reason comes first and nothing is dialled while it is not ready. With no dependencies the answer is inner's; with a
// dependency that has no name, no check or a name that is not plain text, or with no positive bound, the core is never ready (fail closed). Callers that arrive while a probe is
// running share its answer, so a public /readyz cannot multiply the database round trips; a probe that is still running from an earlier check is not started again and counts as down,
// so a probe that ignores its context cannot pile up goroutines.
func withDependencies(inner readiness, deps []dependency, timeout time.Duration) readiness {
	if len(deps) == 0 {
		return inner
	}
	usable := timeout > 0
	probes := make([]*probe, len(deps))
	for i, d := range deps {
		if d.Name == "" || d.Check == nil || strings.ContainsAny(d.Name, "\"\\\r\n") {
			usable = false
		}
		probes[i] = &probe{dependency: d}
	}
	f := &flights{probes: probes, timeout: timeout}
	return func() (bool, string) {
		ok, reason := inner()
		if !ok {
			return false, reason
		}
		if !usable {
			return false, "dependency probe is not configured"
		}
		if down := f.run(); len(down) > 0 {
			return false, "dependency not available: " + strings.Join(down, ", ")
		}
		return true, ""
	}
}

// probe is one dependency and whether a check of it is still running.
type probe struct {
	dependency
	busy atomic.Bool
}

// flights runs at most one probe round at a time.
type flights struct {
	probes  []*probe
	timeout time.Duration

	mu     sync.Mutex
	active *round
}

type round struct {
	done chan struct{}
	down []string // written before done is closed, read after
}

// run returns the names of the dependencies that are down, in the order given, each once.
func (f *flights) run() []string {
	f.mu.Lock()
	if r := f.active; r != nil {
		f.mu.Unlock()
		<-r.done
		return r.down
	}
	r := &round{done: make(chan struct{})}
	f.active = r
	f.mu.Unlock()
	r.down = f.round()
	f.mu.Lock()
	f.active = nil
	f.mu.Unlock()
	close(r.done)
	return r.down
}

var errProbeFailed = errors.New("cmd/core: a dependency probe failed")

// round asks every dependency at once within the bound and names those that did not answer yes: an error, a panic, no answer in time, or a check still running from before.
func (f *flights) round() []string {
	ctx, cancel := context.WithTimeout(context.Background(), f.timeout)
	defer cancel()
	type result struct {
		done chan struct{}
		err  error
	}
	results := make([]*result, len(f.probes))
	for i, p := range f.probes {
		r := &result{done: make(chan struct{})}
		results[i] = r
		if !p.busy.CompareAndSwap(false, true) {
			r.err = errProbeFailed // the earlier check has not returned: the dependency is not answering
			close(r.done)
			continue
		}
		go func() {
			defer close(r.done)
			defer p.busy.Store(false)
			defer func() {
				if recover() != nil {
					r.err = errProbeFailed
				}
			}()
			r.err = p.Check(ctx)
		}()
	}
	var down []string
	seen := map[string]bool{}
	for i, r := range results {
		select {
		case <-r.done:
			if r.err == nil {
				continue
			}
		case <-ctx.Done():
			select { // an answer that arrived with the deadline still counts
			case <-r.done:
				if r.err == nil {
					continue
				}
			default:
			}
		}
		if name := f.probes[i].Name; !seen[name] {
			seen[name] = true
			down = append(down, name)
		}
	}
	return down
}

// dependenciesOf is the production list of probes for a composed process. A part that is not built has no probe: the composition's own readiness names it.
func dependenciesOf(c Components, rw *workerHandle) []dependency {
	var deps []dependency
	if c.Records != nil {
		deps = append(deps, dependency{Name: "record database", Check: recordDatabaseProbe(c)})
	}
	if len(c.TrustLogins) > 0 {
		deps = append(deps, dependency{Name: "trust database", Check: trustDatabaseProbe(c.TrustLogins)})
	}
	if rw != nil {
		deps = append(deps, dependency{Name: "workflow engine", Check: workflowEngineProbe(rw)})
	}
	return deps
}

// recordDatabaseProbe opens, and rolls back, a read-only transaction on each served tenant's own Record login. A core that serves no tenant has nothing to ask and is not ready.
func recordDatabaseProbe(c Components) func(context.Context) error {
	tenants := append([]string(nil), c.ServedTenants...)
	sort.Strings(tenants)
	return func(ctx context.Context) error {
		if len(tenants) == 0 {
			return errors.New("cmd/core: no served tenant to probe")
		}
		for _, t := range tenants {
			pool, err := c.Records.For(t)
			if err != nil {
				return err
			}
			tx, err := pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
			if err != nil {
				return err
			}
			if err := tx.Rollback(ctx); err != nil {
				return err
			}
		}
		return nil
	}
}

// trustDatabaseProbe pings each tenant's Trust login.
func trustDatabaseProbe(logins map[string]*pgxpool.Pool) func(context.Context) error {
	tenants := make([]string, 0, len(logins))
	for t := range logins {
		tenants = append(tenants, t)
	}
	sort.Strings(tenants)
	return func(ctx context.Context) error {
		for _, t := range tenants {
			if logins[t] == nil {
				return errors.New("cmd/core: a tenant's Trust login is missing")
			}
			if err := logins[t].Ping(ctx); err != nil {
				return err
			}
		}
		return nil
	}
}

// workflowEngineProbe asks the worker's own connection whether the Temporal server is serving. A connection that cannot say is not assumed healthy.
func workflowEngineProbe(rw *workerHandle) func(context.Context) error {
	return func(ctx context.Context) error {
		hc, ok := rw.connection().(healthChecker)
		if !ok {
			return errors.New("cmd/core: the workflow connection cannot report its health")
		}
		return hc.CheckHealth(ctx)
	}
}

// liveDeps is the production build plus the dependency probes: what main runs. The composition tests build productionDeps, which probes nothing, so they need no database.
func liveDeps() composeDeps {
	d := productionDeps()
	d.Dependencies = dependenciesOf
	return d
}

// withLiveDependencies adds the dependency probes of d to a readiness check; with none it is the check unchanged.
func withLiveDependencies(inner readiness, d composeDeps, c Components, rw *workerHandle) readiness {
	if d.Dependencies == nil {
		return inner
	}
	return withDependencies(inner, d.Dependencies(c, rw), dependencyProbeTimeout)
}
