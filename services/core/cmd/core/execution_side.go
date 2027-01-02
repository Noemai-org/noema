package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"regexp"
	"sort"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/execution/connector"
	"github.com/Noemai-org/noema/services/core/execution/connector/qualstore"
	"github.com/Noemai-org/noema/services/core/execution/controller"
	"github.com/Noemai-org/noema/services/core/execution/ledger"
	"github.com/Noemai-org/noema/services/core/execution/tripwire"
	"github.com/Noemai-org/noema/services/core/orchestrator"
	executorport "github.com/Noemai-org/noema/services/core/orchestrator/portadapters/executor"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/modegate"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/signer"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

// execution_side.go: the Execution side per tenant (LANE-5 slice 2; A547, A550, A666, interim, relayed; status/LANE-5.md; REQ-EXE-001, REQ-EXE-006, REQ-EXE-008, REQ-SEC-004, REQ-SEC-005;
// INV-03, INV-07, INV-12, INV-17, INV-29, AGENT-08, AGENT-13, AGENT-16). buildExecutionSide takes slice 1's parts (the receipt ring and one execution pool for each tenant) and the seams other
// lanes own, and builds one Execution Controller for each tenant over that tenant's own execution login, and one Executor that sends a grant to the Controller of the session's tenant. The
// composition root (EL) calls it. A part that is missing is one fixed gap line for /readyz and builds no Executor: a Controller that cannot do everything dispatches nothing. Nothing
// here dials, retries or decides; the order of the protocol and every refusal are the Controller's, the Ledger's and the database's.

const (
	// EnvExecutionRollbackTimeout bounds the rollback of a failed Execution transaction after the caller's context has ended, in whole milliseconds (ledger.Ledger.RollbackTimeout, A24).
	// Required, no default (AGENT-16). Not in A554's list of four; named as an [OPEN] in the pull request.
	EnvExecutionRollbackTimeout = "NOEMA_EXECUTION_ROLLBACK_TIMEOUT_MS"
	// EnvExecutionExecuteTimeout bounds one Execute of one grant, in whole milliseconds (executorport.Port.Timeout). Required, no default (AGENT-16). Also an [OPEN].
	EnvExecutionExecuteTimeout = "NOEMA_EXECUTION_EXECUTE_TIMEOUT_MS"

	// executionWriter is the identity that signs the Execution side's Record events (the key announcement of migration 0004; the ledger's own writer name).
	executionWriter = "core-execution"
)

// ErrNoExecutionForTenant is what the Executor returns for a session with no tenant or no principal, or a tenant it holds no Controller for. Nothing was called.
var ErrNoExecutionForTenant = errors.New("cmd/core: the Execution side has no Controller for this session")

var millisRe = regexp.MustCompile(`^[1-9][0-9]*$`)

// executionIDs is what the Ledger, the Record appender and the Controller need of the ID generator (platform/ids.Generator has both).
type executionIDs interface {
	ID(prefix string) (string, error)
	ReceiptID() (string, error)
}

// executionSeams are the parts other lanes own. A nil seam is a named gap, never a stand-in. The dispatcher and the revalidator are the bridge's over the case adapter, which cmd/core may
// not import, so they are built where that is allowed and passed in.
type executionSeams struct {
	Clock clock.Clock
	IDs   executionIDs
	Keys  controller.KeyVerifier // the grant key ring (E1): HMAC, the same keys Trust signs with
	// QualKeys verifies the signature of a connector qualification record (EXE-15; A1024): the verifying half of the qualification key ring (qualsig). The core never signs one.
	QualKeys    connector.SignatureVerifier
	Dispatcher  controller.Dispatcher
	Revalidator controller.Revalidator
	Intents     ledger.IntentSource
	Plans       ledger.PlanSource
	StepParams  controller.StepParamPolicy // the pack's outcome_bindings read by stepParamPolicyFromPack (A774)
	Verifier    orchestrator.Verifier      // verifierport.Port, which needs slice 4's request reader
	Bindings    orchestrator.Bindings      // the Trust adapter
	Tripwires   map[string]tripwireRules   // what each tenant's packs say of the tripwire (EXE-13); a tenant with no entry has none
	Log         *slog.Logger               // optional; must run through the redactor
	// AgentKeys is the agent key list the E8 spend reads (BEN-39 P4, A1674, A1677): the composition's seeded Reloader, or nil when Mode 2 is not configured.
	AgentKeys controller.AgentKeys
	// Circuits are the limits of the served packs' circuits (CAP-01, A1580): with them every Controller gates E6 with one circuit per tenant and capability, recorded as core-execution.
	// Nil, when no served pack gives circuit limits, consults no circuit, as before.
	Circuits *circuitLimits
	// Obs, when set, times each Execute, counts noema_grant_reuse_total from the Controller's own answer and times the Record appends of the Execution side (OBS-06). Nil observes nothing.
	Obs *obsMetrics
}

// executionSide is what was built: a Controller for each tenant, the Executor over them, the two pass-through ports, and the gap lines of what is missing.
type executionSide struct {
	Controllers map[string]*controller.Controller
	// Metrics are the counters every Controller of the side shares (A1734: noema_agent_key_list_spend_refusals_total); a registry reads them here when one exists (A722).
	Metrics  *controller.Metrics
	Executor orchestrator.Executor
	Verifier orchestrator.Verifier
	Bindings orchestrator.Bindings
	// ExecuteTimeout is the required bound of one Execute (EnvExecutionExecuteTimeout), set once the side is built. A live Execute cannot hold an attempt longer, so it is the minimum age of
	// the sweeper (A2030).
	ExecuteTimeout time.Duration
	// Slots is each tenant's read-only view of its effect slots, over the tenant's own execution login (RCV-06, A1437): the governed gate asks it whether an earlier dispatch is unresolved.
	Slots map[string]slotReader
	// Tripwires is the tripwire of each tenant that has rules, or refused ones (EXE-13); startTripwires starts them.
	Tripwires []*tenantTripwire
	Gaps      []string
}

// slotReader is the read-only slot view the Execution side's binder gives (A1437, EXE-05). It writes nothing.
type slotReader interface {
	SlotUnresolved(ctx context.Context, tenantID, slotKey string) (bool, error)
	SlotHeld(ctx context.Context, tenantID, slotKey string) (bool, error)
}

// millis reads a required setting of whole milliseconds. Absent is (0, false, nil). Present and not a positive whole number that fits a duration is an error that names the setting
// and never the value (AGENT-13).
func millis(env Env, name string) (time.Duration, bool, error) {
	raw := env.Getenv(name)
	if raw == "" {
		return 0, false, nil
	}
	n, err := strconv.ParseInt(raw, 10, 64)
	if !millisRe.MatchString(raw) || err != nil || n > math.MaxInt64/int64(time.Millisecond) {
		return 0, false, fmt.Errorf("cmd/core: %s must be a positive whole number of milliseconds", name)
	}
	return time.Duration(n) * time.Millisecond, true, nil
}

// buildExecutionSide builds the side. With no parts it is the one gap "execution: not configured" and no error. A setting that is present and invalid is an error naming it; one that is
// absent, like a missing seam, is a gap line. Gaps come in a fixed order and carry no value. Only a complete set of parts builds the Controllers and the Executor.
func buildExecutionSide(env Env, parts *executionParts, s executionSeams) (*executionSide, error) {
	side := &executionSide{Verifier: s.Verifier, Bindings: s.Bindings}
	if parts == nil {
		side.Gaps = []string{"execution: not configured"}
		return side, nil
	}
	rollback, haveRollback, err := millis(env, EnvExecutionRollbackTimeout)
	if err != nil {
		return nil, err
	}
	execute, haveExecute, err := millis(env, EnvExecutionExecuteTimeout)
	if err != nil {
		return nil, err
	}
	attempts, haveAttempts := 0, env.Getenv(ledger.EnvSerializationAttempts) != ""
	if haveAttempts {
		if attempts, err = ledger.ParseSerializationAttempts(env.Getenv(ledger.EnvSerializationAttempts)); err != nil {
			return nil, fmt.Errorf("cmd/core: %s must be a whole number of at least 1", ledger.EnvSerializationAttempts) // the ledger's cause can quote the value
		}
	}
	for _, c := range []struct {
		missing bool
		gap     string
	}{
		{s.Clock == nil, "execution: clock missing"},
		{s.IDs == nil, "execution: ids missing"},
		{s.Keys == nil, "execution: grant keys missing"},
		{s.QualKeys == nil, "execution: qualification keys missing"},
		{s.Dispatcher == nil, "execution: dispatcher missing"},
		{s.Revalidator == nil, "execution: revalidator missing"},
		{s.Intents == nil, "execution: intent source missing"},
		{s.Plans == nil, "execution: plan source missing"},
		{s.StepParams == nil, "execution: step param policy missing"},
		{!haveRollback, "execution: " + EnvExecutionRollbackTimeout + " missing"},
		{!haveExecute, "execution: " + EnvExecutionExecuteTimeout + " missing"},
		{!haveAttempts, "execution: " + ledger.EnvSerializationAttempts + " missing"},
	} {
		if c.missing {
			side.Gaps = append(side.Gaps, c.gap)
		}
	}
	if len(side.Gaps) > 0 {
		return side, nil
	}
	rec := s.Obs.appender(&chain.Appender{Clock: s.Clock, IDs: s.IDs, Signers: map[string]chain.Signer{executionWriter: parts.Receipts}})
	tenants := make([]string, 0, len(parts.ExecutionPools))
	for t := range parts.ExecutionPools {
		tenants = append(tenants, t)
	}
	sort.Strings(tenants)
	side.Metrics = &controller.Metrics{} // A1734: one set of counters for every tenant's Controller
	var gate controller.Circuits
	if s.Circuits != nil {
		pools := parts.ExecutionPools
		set, err := newCircuitSet(s.Clock, s.Circuits, circuitRecorder{login: func(t string) (*pgxpool.Pool, bool) { p, ok := pools[t]; return p, ok }, app: rec, writer: executionWriter, timeout: execute})
		if err != nil {
			return nil, fmt.Errorf("cmd/core: the write circuits: %w", err)
		}
		gate = writeCircuits{set: set}
	}
	ctls := make(map[string]*controller.Controller, len(tenants))
	byTenant := make(map[string]orchestrator.Executor, len(tenants))
	slots := make(map[string]slotReader, len(tenants))
	for _, t := range tenants {
		pool := parts.ExecutionPools[t]
		modeGate, err := modegate.NewExecutionGate(pool, s.Clock) // TRU-21, E6b: the setting a grant was bound to must still be the one in force, there and at the spend
		if err != nil {
			return side, fmt.Errorf("cmd/core: the mode gate of tenant %s: %w", t, err)
		}
		quals := &qualstore.Reader{Pool: pool, Verifier: s.QualKeys} // REQ-EXE-010: read at bind, at E7 and once more in the spend
		l := &ledger.Ledger{Pool: pool, Clock: s.Clock, IDs: s.IDs, Rec: rec, RollbackTimeout: rollback, SerializationAttempts: attempts, Log: s.Log, Modes: modeGate, Quals: quals, AgentKeys: s.AgentKeys}
		store := &ledger.StoreBinder{Pool: pool, Ledger: l, Intents: s.Intents, Plans: s.Plans}
		slots[t] = store
		var binder controller.Binder = store
		if w := newTenantTripwire(t, s.Tripwires[t], pool, &tripwire.PGRecorder{TenantID: t, DB: pool, Appender: rec, Timeout: execute}, s.Clock, execute, s.Log); w != nil {
			side.Tripwires = append(side.Tripwires, w)
			l.Observe, l.ObserveTimeout = w, execute
			if w.refused != "" {
				binder = blockedWrites{store} // A1960
			}
		}
		if s.Log != nil {
			binder = reportingBinder{Binder: binder, log: s.Log} // A1405: log only
		}
		var reval controller.Revalidator = s.Revalidator
		if s.Log != nil {
			reval = reportingRevalidator{inner: reval, log: s.Log} // A1405: log only
		}
		ctl := &controller.Controller{Clock: s.Clock, Keys: s.Keys, Receipts: parts.Receipts, ReceiptDigestForm: signer.HasManagedBackend(parts.Receipts), Grants: l, Bind: binder,
			Reval: reval, Ledger: l, Out: s.Dispatcher, IDs: s.IDs, StepParams: s.StepParams, Modes: modeGate, Circuits: gate,
			Quals: quals, Metrics: side.Metrics}
		ctls[t] = ctl
		var observed executorport.Controller = reportingController{inner: ctl, log: s.Log}
		if observed, err = s.Obs.controller(observed); err != nil { // OBS-06: the timing and the grant-reuse source; a nil Obs returns the controller as it was
			return nil, err
		}
		byTenant[t] = executorport.Port{Controller: observed, Timeout: execute}
	}
	side.Controllers, side.Executor, side.Slots, side.ExecuteTimeout = ctls, &tenantExecutor{byTenant: byTenant}, slots, execute
	return side, nil
}

// WritePorts gives the write path's ports: the Executor of this side, the Verifier and Bindings it was given, and the Journal EL passes in. If any is missing it returns the zero
// WritePorts, never a part-built one (NewWriteRunner refuses it anyway), and the gap lines: this side's own and one for each of the three that is not built.
func (e *executionSide) WritePorts(journal orchestrator.Journal) (orchestrator.WritePorts, []string) {
	gaps := append([]string(nil), e.Gaps...)
	if e.Verifier == nil {
		gaps = append(gaps, "execution: verifier not built")
	}
	if e.Bindings == nil {
		gaps = append(gaps, "execution: bindings not built")
	}
	if journal == nil {
		gaps = append(gaps, "execution: journal not built")
	}
	if len(gaps) > 0 || e.Executor == nil {
		return orchestrator.WritePorts{}, gaps
	}
	return orchestrator.WritePorts{Executor: e.Executor, Verifier: e.Verifier, Journal: journal, Bindings: e.Bindings}, nil
}

// tenantExecutor sends a grant to the Executor of the tenant of the session, and to no other (INV-12: the tenant is the verified session's, never an argument of the grant).
type tenantExecutor struct {
	byTenant map[string]orchestrator.Executor
}

var _ orchestrator.Executor = (*tenantExecutor)(nil)

// Execute implements orchestrator.Executor. A session with no tenant or no principal, or a tenant with no Controller, is refused before any call.
func (x *tenantExecutor) Execute(ctx context.Context, s orchestrator.Session, grantID string) (orchestrator.Receipt, error) {
	if x == nil || s.TenantID == "" || s.PrincipalID == "" {
		return orchestrator.Receipt{}, ErrNoExecutionForTenant
	}
	ex, ok := x.byTenant[s.TenantID]
	if !ok {
		return orchestrator.Receipt{}, ErrNoExecutionForTenant
	}
	return ex.Execute(ctx, s, grantID)
}
