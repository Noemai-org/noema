// The deterministic simulation for the spend-and-dispatch protocol (D7, PERD section 27.3). It is test support:
// World implements the controller's ports in memory, with the guarantees the real ledger gets from a SERIALIZABLE
// Postgres transaction. It is NOT a substitute for the real Postgres and target runs. Everything is SYNTHETIC.
package controller_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/Noemai-org/noema/services/core/execution/connector"
	"github.com/Noemai-org/noema/services/core/execution/controller"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/crypto"
	"github.com/Noemai-org/noema/services/core/platform/sigverify"
	"github.com/Noemai-org/noema/services/core/platform/sigverify/sigtest"
)

// Fixed synthetic identifiers: one logical action on one transaction.
const (
	TenantID    = "ten_sim"
	PrincipalID = "usr_sim"
	KeyID       = "trust.ed25519.1" // Trust's key ID: the simulation signs the way Trust signs (SEC-20)
	Capability  = "sim.cap.create_case"
	TargetRef   = "sim.transaction:TX1"
)

// RecordEntry is one appended Record event, hash-chained to the one before.
type RecordEntry struct {
	Seq     int
	Type    string
	GrantID string
	Detail  string
	// Reason and CapabilityID are the contract-defined members of a refusal (record-event.v4 minor 4.5, A1154): the errors.v4 code and the capability of the refused step.
	Reason       string
	CapabilityID string
	// ChangedFact is the name of the fact kind that changed (A1193(c), A1202): a name, never a value.
	ChangedFact string
	Hash        string
}

// Dispatch is one write attempt as the target saw it.
type Dispatch struct {
	Key     string
	GrantID string
	Attempt int64
	// RecordedFirst is true when the idempotency record and DISPATCH_ATTEMPTED existed before the call.
	RecordedFirst bool
	AtSeq         int
}

// QualRead is one read of a connector's qualification, as the tier gate made it (EXE-15).
type QualRead struct{ Tenant, Connector, Command string }

type idemRecord struct {
	Key      string
	Action   string
	Attempts []attempt
}

type attempt struct {
	GrantID string
	Number  int64
}

// FaultMode is what the network does to one dispatch.
type FaultMode int

// The modes. Only some apply the effect at the target.
const (
	FaultNone            FaultMode = iota // delivered, acknowledged
	FaultLostResponse                     // delivered and applied, response lost: timeout
	FaultDroppedRequest                   // never delivered: timeout
	FaultServerErrBefore                  // 5xx, not applied
	FaultServerErrAfter                   // applied, then 5xx
	FaultRejected                         // 4xx, not applied
	FaultConnReset                        // applied or not, the caller sees a reset (applied)
	faultCount
)

// World is the whole simulated environment.
type World struct {
	mu    sync.Mutex
	Clock *clock.Manual
	Keys  *sigtest.Ring

	// Authoritative state read by E3 to E7 (the test mutates these).
	IntentHash      string
	DecisionAllowed bool
	ActivePolicies  map[string]string // policy_id -> the version that is ACTIVE now
	KillSwitch      bool
	// AgentSpend, when set, is the spend's answer for the agent key list (BEN-39 P4): the transaction rolled back and nothing was spent.
	AgentSpend    *controller.SpendResult
	TargetVersion string
	RevalChanged  []string
	// PlanReads are the capability's revalidation_reads in the pack's declared order (A1207 (5)); the plan step carries them.
	PlanReads []string
	// FailAppend, when set, refuses an Append of an event: the Record cannot be written (EC-E16).
	FailAppend func(controller.Event) error
	// GovernedWrite makes the stored plan step declare a governed write (capability-descriptor.v3, A943). SlotAnswer, when set, is what the Ledger answers to the slot reservation
	// of a governed write (A888) instead of spending. SpendCmds are the commands the Ledger received.
	GovernedWrite bool
	SlotAnswer    string
	SpendCmds     []controller.SpendCommand
	// Qual is what the signed qualification record gives now (nil: no qualification); QualErr makes the read fail; QualReads are the reads made (EXE-15, REQ-EXE-010). MinTier is the minimum connector
	// tier of the governed write's descriptor; empty reads as "A".
	Qual      *connector.Qualification
	QualErr   error
	QualReads []QualRead
	MinTier   string
	// PlanTweak, when set, edits the stored plan step before it is read (TST-03: the registered, prohibited and adapter facts of INV-17).
	PlanTweak func(*controller.PlanStep)

	// Ledger state.
	spentGrants map[string]bool
	spentNonces map[string]bool
	voids       map[string]controller.VoidReason
	status      map[string]string // decision_grant.status; absent means ISSUED
	idem        map[string]*idemRecord
	receipts    map[string]controller.Receipt // grantID#attempt
	Record      []RecordEntry
	Dispatches  []Dispatch
	Recovery    []string // grants that produced a RecoveryRequest

	// Target (the case system): effects per key.
	Effects map[string]int
	Refs    map[string]string

	// Network.
	faults func() FaultMode // next fault for each dispatch
	nextID int
	// SpentAtOverride, when set, is the spent time that Dispatching reports for every attempt (A2030's age tests); nil: the clock's now.
	SpentAtOverride *time.Time
	// IDErr, when set, makes the ID source fail (the entropy source is unavailable).
	IDErr  error
	stored map[string]controller.SignedGrant
}

// NewWorld builds a world with a reliable network. SetFaults changes it.
func NewWorld(secret []byte) *World {
	w := &World{
		Clock:           clock.NewManual(time.Date(2026, 10, 1, 9, 50, 0, 0, time.UTC)),
		Keys:            sigtest.Synthetic(string(secret), KeyID, "trust.ed25519.2"),
		IntentHash:      hashOf("intent-1"),
		DecisionAllowed: true,
		ActivePolicies:  map[string]string{"sim.pol": "1.0"},
		TargetVersion:   "v_1",
		spentGrants:     map[string]bool{}, spentNonces: map[string]bool{}, voids: map[string]controller.VoidReason{}, status: map[string]string{},
		idem: map[string]*idemRecord{}, receipts: map[string]controller.Receipt{}, Effects: map[string]int{}, Refs: map[string]string{},
	}
	w.Qual = &connector.Qualification{Tier: connector.TierA, ExpiresAt: w.Clock.Now().Add(365 * 24 * time.Hour)} // SYNTHETIC: every write needs a current qualification (EXE-16)
	w.faults = func() FaultMode { return FaultNone }
	return w
}

// SetFaults installs the function that picks the fault of each dispatch.
func (w *World) SetFaults(f func() FaultMode) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.faults = f
}

// Registry is what the Controller holds of Trust's keys: the verifying registry of the world's ring, public keys only.
func (w *World) Registry() *sigverify.Registry {
	reg, err := w.Keys.RegistryOf(nil)
	if err != nil {
		panic(err)
	}
	return reg
}

func hashOf(s string) string {
	sum := sha256.Sum256([]byte(s))
	return "sha256:" + hex.EncodeToString(sum[:])
}

// PlanParams are the parameters of the one write; its hash is bound into every grant.
func PlanParams() map[string]any {
	return map[string]any{"subject": TargetRef, "reason": "CREDIT_MISSING", "queue": "SYNTH_QUEUE"}
}

// PlanFor is the stored plan step every grant of the simulation names.
func (w *World) PlanFor() controller.PlanStep {
	step := controller.PlanStep{PlanHash: hashOf("plan-1"), Step: 1, CapabilityID: Capability, Registered: true, AdapterExists: true,
		Params: PlanParams(), TimeoutMS: 3000, Conditional: true, GovernedWrite: w.GovernedWrite,
		ConnectorRef: "sim-conn", ConnectorCommand: "sim.cmd.create_case", MinConnectorTier: tierOrA(w.MinTier),
		KeyFields: controller.KeyFields{SubjectRef: "TX1", LogicalAction: "sim.action.create_case", ReasonCode: "CREDIT_MISSING", PolicyScope: "sim.pol", LogicalResolutionEpoch: "0"}}
	step.RevalidationReads = w.PlanReads
	if w.PlanTweak != nil {
		w.PlanTweak(&step)
	}
	return step
}

func tierOrA(v string) string {
	if v == "" {
		return "A"
	}
	return v
}

// Qualification implements controller.Qualifier: the latest signed record's qualification, as the Postgres reader gives it, or nil.
func (w *World) Qualification(_ context.Context, tenantID, connectorRef, command string) (*connector.Qualification, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.QualReads = append(w.QualReads, QualRead{Tenant: tenantID, Connector: connectorRef, Command: command})
	if w.QualErr != nil {
		return nil, w.QualErr
	}
	return w.Qual, nil
}

// IssueGrant stands in for Trust: it signs a fresh grant for the plan. n makes the grant ID and nonce unique.
func (w *World) IssueGrant(n int, notBefore, expires time.Time) controller.SignedGrant {
	return w.IssueGrantWithPolicy(n, notBefore, expires, "sim.pol@1.0")
}

// IssueGrantWithPolicy issues a grant that names the given policy_version.
func (w *World) IssueGrantWithPolicy(n int, notBefore, expires time.Time, policyVersion string) controller.SignedGrant {
	ph, err := crypto.HashOf(PlanParams())
	if err != nil {
		panic(err)
	}
	g := controller.Grant{SchemaVersion: "1.0", GrantID: fmt.Sprintf("grt_%d", n), DecisionID: "dec_1", PrincipalID: PrincipalID,
		IntentHash: w.IntentHash, CapabilityID: Capability, TargetRef: TargetRef, ParamsHash: ph, EvidenceSetHash: hashOf("evidence-1"),
		PlanHash: hashOf("plan-1"), PlanStep: 1, TargetVersions: []controller.TargetVersion{{ResourceRef: "sim.case_scope:TX1", Source: "sim.src.case", VersionToken: "v_1"}},
		PolicyVersion: policyVersion, PackVersion: "sim@1.0.0", NotBefore: notBefore.UTC().Format(time.RFC3339), ExpiresAt: expires.UTC().Format(time.RFC3339),
		Nonce: fmt.Sprintf("n_%04x", n), SingleUse: true, CorrelationID: "corr_sim01", TenantID: TenantID}
	canon, err := crypto.CanonicalJSON(g)
	if err != nil {
		panic(err)
	}
	sig, err := w.Keys.SignWith(KeyID, crypto.GrantSigningMessage(canon))
	if err != nil {
		panic(err)
	}
	return controller.SignedGrant{Grant: g, Sig: controller.Sig{KeyID: KeyID, Value: sig}}
}

// IssueSlotGrant stands in for Trust issuing a decision-grant.v2 for a governed write: schema major 2, the slot key and epoch given (empty and zero leave them out), signed under the v2 label.
func (w *World) IssueSlotGrant(n int, notBefore, expires time.Time, slotKey string, slotEpoch int64) controller.SignedGrant {
	g := w.IssueGrant(n, notBefore, expires)
	g.Grant.SchemaVersion, g.Grant.SlotKey, g.Grant.SlotEpoch = "2.0", slotKey, slotEpoch
	return w.SignWithMessage(g, crypto.GrantV2SigningMessage)
}

// SignWithMessage signs g's grant again with a message built by msg from the grant's JCS bytes; a nil msg signs the bare JCS bytes. It is how a test makes
// a signature that is not a grant signature (ruling of 8 Nov 2026 on noema#292).
func (w *World) SignWithMessage(g controller.SignedGrant, msg func([]byte) []byte) controller.SignedGrant {
	canon, err := crypto.CanonicalJSON(g.Grant)
	if err != nil {
		panic(err)
	}
	if msg != nil {
		canon = msg(canon)
	}
	sig, err := w.Keys.SignWith(KeyID, canon)
	if err != nil {
		panic(err)
	}
	g.Sig = controller.Sig{KeyID: KeyID, Value: sig}
	return g
}

// Resign signs g's grant again after a test changed it.
func (w *World) Resign(g controller.SignedGrant) controller.SignedGrant {
	canon, err := crypto.CanonicalJSON(g.Grant)
	if err != nil {
		panic(err)
	}
	sig, err := w.Keys.SignWith(KeyID, crypto.GrantSigningMessage(canon))
	if err != nil {
		panic(err)
	}
	g.Sig = controller.Sig{KeyID: KeyID, Value: sig}
	return g
}

// ---- GrantSource ----

// Stored grants, by ID.
var _ controller.GrantSource = (*World)(nil)

// Store registers a grant so Load finds it.
func (w *World) Store(g controller.SignedGrant) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.stored == nil {
		w.stored = map[string]controller.SignedGrant{}
	}
	w.stored[g.Grant.GrantID] = g
}

// Load implements controller.GrantSource.
func (w *World) Load(_ context.Context, _, grantID string) (controller.SignedGrant, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	g, ok := w.stored[grantID]
	if !ok {
		return controller.SignedGrant{}, fmt.Errorf("grant %s not found", grantID)
	}
	return g, nil
}

// ---- Binder and Revalidator ----

// LatestIntentHash implements controller.Binder.
func (w *World) LatestIntentHash(context.Context, controller.Grant) (string, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.IntentHash, nil
}

// DecisionStillAllowed implements controller.Binder.
func (w *World) DecisionStillAllowed(context.Context, controller.Grant) (bool, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.DecisionAllowed, nil
}

// ActivePolicyVersion implements controller.Binder: policy_id@version of the grant's policy as it is ACTIVE now, or "" when it has none.
func (w *World) ActivePolicyVersion(_ context.Context, g controller.Grant) (string, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	id, _, ok := strings.Cut(g.PolicyVersion, "@")
	if !ok {
		return "", nil
	}
	if v, active := w.ActivePolicies[id]; active {
		return id + "@" + v, nil
	}
	return "", nil
}

// Plan implements controller.Binder.
func (w *World) Plan(context.Context, controller.Grant) (controller.PlanStep, error) {
	return w.PlanFor(), nil
}

// WritesEnabled implements controller.Binder.
func (w *World) WritesEnabled(context.Context, string) (bool, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return !w.KillSwitch, nil
}

// Revalidate implements controller.Revalidator: it fails when the target version moved or a fact changed.
func (w *World) Revalidate(_ context.Context, g controller.Grant, _ controller.PlanStep) (controller.Revalidation, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	changed := append([]string(nil), w.RevalChanged...)
	if len(g.TargetVersions) > 0 && g.TargetVersions[0].VersionToken != w.TargetVersion {
		changed = append(changed, "target_version")
	}
	return controller.Revalidation{Passed: len(changed) == 0, ChangedFacts: changed}, nil
}

// ---- IDs ----

// ReceiptID implements controller.IDs with a counter (the simulation is deterministic).
func (w *World) ReceiptID() (string, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.IDErr != nil {
		return "", w.IDErr
	}
	w.nextID++
	return fmt.Sprintf("rcp_%d", w.nextID), nil
}

// ---- Ledger ----

func (w *World) appendLocked(typ, grantID, detail string) {
	w.appendReasonLocked(typ, grantID, detail, "", "", "")
}

func (w *World) appendReasonLocked(typ, grantID, detail, reason, capabilityID, changedFact string) {
	prev := ""
	if n := len(w.Record); n > 0 {
		prev = w.Record[n-1].Hash
	}
	sum := sha256.Sum256([]byte(prev + "|" + typ + "|" + grantID + "|" + detail))
	w.Record = append(w.Record, RecordEntry{Seq: len(w.Record) + 1, Type: typ, GrantID: grantID, Detail: detail, Reason: reason, CapabilityID: capabilityID, ChangedFact: changedFact, Hash: hex.EncodeToString(sum[:])})
}

// Append implements controller.Ledger.
func (w *World) Append(_ context.Context, _ string, events ...controller.Event) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.FailAppend != nil {
		for _, e := range events {
			if err := w.FailAppend(e); err != nil {
				return err
			}
		}
	}
	for _, e := range events {
		w.appendReasonLocked(e.Type, e.GrantID, e.Detail, e.Reason, e.CapabilityID, e.ChangedFact)
	}
	return nil
}

// Spend implements controller.Ledger: all or nothing, under one lock.
func (w *World) Spend(_ context.Context, cmd controller.SpendCommand) (controller.SpendResult, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.SpendCmds = append(w.SpendCmds, cmd)
	if w.KillSwitch {
		return controller.SpendResult{WritesDisabled: true}, nil
	}
	if w.AgentSpend != nil {
		return *w.AgentSpend, nil
	}
	if cmd.GovernedWrite && w.SlotAnswer != "" {
		return controller.SpendResult{SlotAnswer: w.SlotAnswer}, nil
	}
	if w.spentGrants[cmd.Grant.GrantID] || w.spentNonces[cmd.Grant.Nonce] || w.voids[cmd.Grant.GrantID] != "" {
		return controller.SpendResult{Replay: true}, nil
	}
	rec := w.idem[cmd.IdempotencyKey]
	if rec == nil {
		rec = &idemRecord{Key: cmd.IdempotencyKey, Action: cmd.LogicalAction}
		w.idem[cmd.IdempotencyKey] = rec
	}
	n := int64(len(rec.Attempts) + 1)
	rec.Attempts = append(rec.Attempts, attempt{GrantID: cmd.Grant.GrantID, Number: n})
	w.spentGrants[cmd.Grant.GrantID], w.spentNonces[cmd.Grant.Nonce] = true, true
	_ = w.moveLocked(cmd.Grant.GrantID, "SPENT") // ISSUED -> SPENT: the replay check above made it legal
	w.appendLocked("GRANT_SPENT", cmd.Grant.GrantID, cmd.IdempotencyKey)
	w.appendLocked("DISPATCH_ATTEMPTED", cmd.Grant.GrantID, fmt.Sprintf("%s#%d", cmd.IdempotencyKey, n))
	return controller.SpendResult{Spent: true, Attempt: n}, nil
}

// Void implements controller.Ledger: once per grant.
func (w *World) Void(_ context.Context, g controller.Grant, reason controller.VoidReason, refusal *controller.Refusal) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.voids[g.GrantID] != "" || w.statusOf(g.GrantID) != "ISSUED" {
		return nil
	}
	if err := w.moveLocked(g.GrantID, "VOID"); err != nil {
		return err
	}
	w.voids[g.GrantID] = reason
	if refusal != nil {
		w.appendReasonLocked("GRANT_VOIDED", g.GrantID, string(reason), refusal.Reason, refusal.CapabilityID, "")
	} else {
		w.appendLocked("GRANT_VOIDED", g.GrantID, string(reason))
	}
	w.Recovery = append(w.Recovery, g.GrantID)
	return nil
}

// Complete implements controller.Ledger: the first receipt for a grant and attempt wins.
func (w *World) Complete(_ context.Context, r controller.Receipt) (bool, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	id := fmt.Sprintf("%s#%d", r.GrantID, r.Attempt)
	if _, exists := w.receipts[id]; exists {
		return false, nil
	}
	w.receipts[id] = r
	voided := false
	if r.State == controller.StateRejectedStaleVersion {
		// REQ-EXE-004: the receipt of a refused version voids the spent grant in the same step, as migration 0002's guard
		// allows; if the guard refuses, the receipt is not kept either.
		err := fmt.Errorf("decision_grant: %s is not SPENT", w.statusOf(r.GrantID))
		if w.statusOf(r.GrantID) == "SPENT" {
			err = w.moveLocked(r.GrantID, "VOID")
		}
		if err != nil {
			delete(w.receipts, id)
			return false, err
		}
		voided = true
	}
	w.appendLocked("RECEIPT", r.GrantID, string(r.State))
	if voided {
		w.voids[r.GrantID] = controller.VoidTargetVersionStale
		w.appendLocked("GRANT_VOIDED", r.GrantID, string(controller.VoidTargetVersionStale))
		w.Recovery = append(w.Recovery, r.GrantID)
	}
	return true, nil
}

func (w *World) statusOf(grant string) string {
	if st := w.status[grant]; st != "" {
		return st
	}
	return "ISSUED"
}

// moveLocked models decision_grant_guard (PERD v1.18 section 38.2, migration 0002): ISSUED -> SPENT, VOID or EXPIRED;
// SPENT -> VOID only on a confirmed REJECTED_STALE_VERSION refusal; every other change is refused. A move to the same
// status changes nothing.
func (w *World) moveLocked(grant, to string) error {
	from := w.statusOf(grant)
	switch {
	case from == to:
		return nil
	case from == "ISSUED" && (to == "SPENT" || to == "VOID" || to == "EXPIRED"):
	case from == "SPENT" && to == "VOID" && w.confirmedRefusalLocked(grant):
	default:
		return fmt.Errorf("decision_grant: %s is final (to %s)", from, to)
	}
	w.status[grant] = to
	return nil
}

// confirmedRefusalLocked is the guard's confirmation for the simulated ledger: the grant has exactly one receipt, it is the
// receipt of the spent attempt, its state is REJECTED_STALE_VERSION, its signed transport result is the version conflict and
// it carries no acknowledgement.
func (w *World) confirmedRefusalLocked(grant string) bool {
	var only *controller.Receipt
	n := 0
	for _, r := range w.receipts {
		if r.GrantID == grant {
			r := r
			only, n = &r, n+1
		}
	}
	if n != 1 || only.State != controller.StateRejectedStaleVersion || only.TransportResult != string(controller.TransportVersionConflict) ||
		(only.ExternalAck != nil && *only.ExternalAck != "") {
		return false
	}
	for _, rec := range w.idem {
		for _, a := range rec.Attempts {
			if a.GrantID == grant {
				return a.Number == only.Attempt
			}
		}
	}
	return false
}

// spentAtOf is the spent time reported for an attempt; the caller holds w.mu.
func (w *World) spentAtOf() time.Time {
	if w.SpentAtOverride != nil {
		return *w.SpentAtOverride
	}
	return w.Clock.Now()
}

// Dispatching implements controller.Ledger.
func (w *World) Dispatching(context.Context, string) ([]controller.Pending, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	var out []controller.Pending
	for _, rec := range w.idem {
		for _, a := range rec.Attempts {
			if _, done := w.receipts[fmt.Sprintf("%s#%d", a.GrantID, a.Number)]; !done {
				out = append(out, controller.Pending{GrantID: a.GrantID, TenantID: TenantID, CorrelationID: "corr_sim01", IdempotencyKey: rec.Key, CapabilityID: Capability, SpentAt: w.spentAtOf(), Attempt: a.Number})
			}
		}
	}
	return out, nil
}

// ---- Dispatcher: the target and the network ----

// Dispatch implements controller.Dispatcher. The target applies a create once per idempotency key; a repeat
// returns the existing reference (a 409 duplicate or a 200 with the original, REQ-EXE-007).
func (w *World) Dispatch(_ context.Context, req controller.DispatchRequest) controller.TransportResult {
	w.mu.Lock()
	defer w.mu.Unlock()
	grantID := ""
	if rec := w.idem[req.IdempotencyKey]; rec != nil && req.Attempt >= 1 && int(req.Attempt) <= len(rec.Attempts) { // an attempt below 1 names no grant: a dispatch without a spend is for the test to count, not for the double to crash on
		grantID = rec.Attempts[req.Attempt-1].GrantID
	}
	recorded := false
	for _, e := range w.Record {
		if e.Type == "DISPATCH_ATTEMPTED" && e.GrantID == grantID {
			recorded = true
		}
	}
	w.Dispatches = append(w.Dispatches, Dispatch{Key: req.IdempotencyKey, GrantID: grantID, Attempt: req.Attempt, RecordedFirst: recorded && grantID != "", AtSeq: len(w.Record)})

	mode := w.faults()
	stale := len(req.ExpectedFrom) > 0 && req.ExpectedFrom[0].VersionToken != w.TargetVersion
	if stale {
		return controller.TransportResult{Class: controller.TransportVersionConflict, RawCode: "409"}
	}
	apply := func() string {
		if ref, ok := w.Refs[req.IdempotencyKey]; ok {
			return ref
		}
		w.Effects[req.IdempotencyKey]++
		ref := fmt.Sprintf("CMP-%d", len(w.Refs)+1)
		w.Refs[req.IdempotencyKey] = ref
		return ref
	}
	switch mode {
	case FaultDroppedRequest:
		return controller.TransportResult{Class: controller.TransportTimeout}
	case FaultServerErrBefore:
		return controller.TransportResult{Class: controller.TransportServer5xx, RawCode: "503"}
	case FaultRejected:
		return controller.TransportResult{Class: controller.TransportRejected4xx, RawCode: "422"}
	case FaultLostResponse:
		apply()
		return controller.TransportResult{Class: controller.TransportTimeout}
	case FaultServerErrAfter:
		apply()
		return controller.TransportResult{Class: controller.TransportServer5xx, RawCode: "500"}
	case FaultConnReset:
		apply()
		return controller.TransportResult{Class: controller.TransportConnectionReset}
	}
	existing := w.Refs[req.IdempotencyKey] != ""
	ref := apply()
	if existing {
		return controller.TransportResult{Class: controller.TransportDuplicate409, ExternalAck: ref, RawCode: "409"}
	}
	return controller.TransportResult{Class: controller.TransportAck2xx, ExternalAck: ref, RawCode: "201"}
}

// ---- inspection (the truth the tests check) ----

// Snapshot is a consistent copy of what the properties read.
type Snapshot struct {
	Effects    map[string]int
	Dispatches []Dispatch
	Record     []RecordEntry
	Receipts   map[string]controller.Receipt
	Spent      map[string]bool
	Pending    int
	Voids      map[string]controller.VoidReason
	Status     map[string]string
	Recovery   []string            // grants that produced a RecoveryRequest
	Attempts   map[string][]string // key -> grant IDs in attempt order
}

// Snapshot copies the state under the lock.
func (w *World) Snapshot() Snapshot {
	w.mu.Lock()
	defer w.mu.Unlock()
	s := Snapshot{Effects: map[string]int{}, Receipts: map[string]controller.Receipt{}, Spent: map[string]bool{}, Voids: map[string]controller.VoidReason{}, Status: map[string]string{}, Attempts: map[string][]string{}}
	for k, v := range w.Effects {
		s.Effects[k] = v
	}
	for k, v := range w.receipts {
		s.Receipts[k] = v
	}
	for k, v := range w.spentGrants {
		s.Spent[k] = v
	}
	for k, v := range w.voids {
		s.Voids[k] = v
	}
	for k, v := range w.status {
		s.Status[k] = v
	}
	for k, rec := range w.idem {
		for _, a := range rec.Attempts {
			s.Attempts[k] = append(s.Attempts[k], a.GrantID)
			if _, done := w.receipts[fmt.Sprintf("%s#%d", a.GrantID, a.Number)]; !done {
				s.Pending++
			}
		}
	}
	s.Dispatches = append(s.Dispatches, w.Dispatches...)
	s.Record = append(s.Record, w.Record...)
	s.Recovery = append(s.Recovery, w.Recovery...)
	return s
}

// RecordVerdict appends the stand-in for an Outcome verdict, which a second attempt must follow (REQ-EXE-006).
func (w *World) RecordVerdict(key, verdict string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.appendLocked("VERDICT_STANDIN", "", key+":"+verdict)
}

// Truth is the case-system effect count for the key, read without any fault (the oracle-free truth endpoint).
func (w *World) Truth(key string) int {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.Effects[key]
}

// Mutate runs f under the lock, for the test's changes to the authoritative state.
func (w *World) Mutate(f func(*World)) {
	w.mu.Lock()
	defer w.mu.Unlock()
	f(w)
}

// ChainValid recomputes the Record hash chain.
func ChainValid(rec []RecordEntry) bool {
	prev := ""
	for i, e := range rec {
		sum := sha256.Sum256([]byte(prev + "|" + e.Type + "|" + e.GrantID + "|" + e.Detail))
		if e.Seq != i+1 || e.Hash != hex.EncodeToString(sum[:]) {
			return false
		}
		prev = e.Hash
	}
	return true
}
