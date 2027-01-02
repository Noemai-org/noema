package controller

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/Noemai-org/noema/services/core/execution/connector"
	"github.com/Noemai-org/noema/services/core/platform/crypto"
	"github.com/Noemai-org/noema/services/core/platform/signoutage"
	"github.com/Noemai-org/noema/services/core/platform/sigverify"
)

// Controller runs the spend-and-dispatch protocol of PERD section 27.1, steps E1 to E11, for one grant.
//
// It dispatches at most once per Execute call, exactly at E9, and only after E8 has committed the spend,
// the idempotency record and the Record events in one transaction. It has no retry loop and no code path
// that reports success: silence is OUTCOME_UNKNOWN, and "succeeded" belongs to Outcome.
type Controller struct {
	Clock    Clock
	Keys     KeyVerifier
	Receipts ReceiptSigner // required: a Controller with no receipt signer signs nothing and so dispatches nothing that can be receipted
	Grants   GrantSource
	Bind     Binder
	Reval    Revalidator
	Ledger   Ledger
	Out      Dispatcher
	IDs      IDs
	// Modes is the mode gate of E6b (TRU-21, REQ-TRU-017): the setting a grant was bound to must still be the one in force before it is revalidated and spent. The composition always sets it. A Controller
	// built without one has no mode check, which only a test of another rule does; nothing in a deployment is composed that way (cmd/core refuses to build one).
	Modes ModeGate
	// Quals is the tier gate's source (REQ-EXE-010): the current signed qualification of the plan step's connector command. Required for a governed write: with none, a governed write is refused at bind.
	Quals Qualifier
	// StepParams says which params of the plan step the receipt carries (A709). Nil: no receipt carries step_params.
	StepParams StepParamPolicy
	// Circuits is the E6 circuit gate (CAP-01). Nil: no circuit is consulted; the composition sets it for every tenant (cmd/core).
	Circuits Circuits
	// Boundary is called at every step boundary. Production leaves it nil; the crash harness returns ErrCrash.
	Boundary func(Point) error
	// Alerts is told when the recovery sweeper closed an attempt that had no receipt (a process died, or the receipt could not be signed because the key service was down: SEC-24, A2018). Nil: no alert.
	Alerts RecoveryAlerter
	// Metrics are the Controller's counters (A1734). The composition wires one; nil counts nothing (a test's Controller, which reads no metric).
	Metrics *Metrics
	// Outage is told when a receipt cannot be signed and when signing works again (SEC-24, A2133); the sweeper settles it after each pass. Optional: nil reports nothing. Its failure is joined to the signing
	// failure and never changes what the controller did.
	Outage signoutage.Port
}

// RecoveryAlerter is the alert of A2018: one call for each attempt the sweeper closed with OUTCOME_UNKNOWN, made after the receipt is stored. It receives identifiers and nothing else.
type RecoveryAlerter interface {
	AttemptRecovered(tenantID, grantID string)
}

func (c *Controller) at(p Point) error {
	if c.Boundary == nil {
		return nil
	}
	return c.Boundary(p)
}

// Execute runs E1 to E11. A grant that fails a check is voided and Execute returns the reason in the
// Outcome with a nil error. An error means the protocol could not complete (a read or an append failed, or a
// crash was injected): nothing was dispatched unless the error comes after E9.
func (c *Controller) Execute(ctx context.Context, tenantID, grantID string) (Outcome, error) {
	if _, ok := ctx.Deadline(); !ok {
		return Outcome{}, errors.New(errPrefix + "the context needs a deadline")
	}
	if err := c.at(PointBeforeE1); err != nil {
		return Outcome{}, err
	}
	sg, err := c.Grants.Load(ctx, tenantID, grantID)
	if err != nil {
		return Outcome{}, fmt.Errorf("%sload grant: %w", errPrefix, err)
	}
	g := sg.Grant

	// E1: the signature, as Trust's public keys verify it to authorise (SEC-20): an Ed25519 key of Trust that is ACTIVE, the label of the grant's own major (A889: a v1 signature never
	// verifies as v2 and the reverse), and a signed body that names a tenant (the one it carries). Anything else, and a controller with no verifier, voids the grant: it fails closed.
	// Whether that tenant is the caller's is E2's check, so that a grant that is signed and addressed to another tenant is a BINDING_MISMATCH, not a bad signature (REQ-SEC-004).
	if !c.signatureAuthorises(sg, g) {
		return c.void(ctx, g, VoidSignatureInvalid)
	}
	if err := c.at(PointAfterE1); err != nil {
		return Outcome{}, err
	}

	// E2: not_before <= now < expires_at, by the clock interface.
	notBefore, err1 := time.Parse(time.RFC3339, g.NotBefore)
	expires, err2 := time.Parse(time.RFC3339, g.ExpiresAt)
	if err1 != nil || err2 != nil || !g.SingleUse || g.CorrelationID == "" || g.TenantID != tenantID {
		return c.void(ctx, g, VoidBindingMismatch)
	}
	if now := c.Clock.Now(); now.Before(notBefore) || !now.Before(expires) {
		return c.void(ctx, g, VoidExpired)
	}
	if err := c.at(PointAfterE2); err != nil {
		return Outcome{}, err
	}

	// E3: the intent is still the latest admitted one.
	latest, err := c.Bind.LatestIntentHash(ctx, g)
	if err != nil {
		return Outcome{}, fmt.Errorf("%sread intent: %w", errPrefix, err)
	}
	if latest != g.IntentHash {
		return c.void(ctx, g, VoidIntentSuperseded)
	}
	if err := c.at(PointAfterE3); err != nil {
		return Outcome{}, err
	}

	// E4: the decision is ALLOW and its policy version is still active.
	allowed, err := c.Bind.DecisionStillAllowed(ctx, g)
	if err != nil {
		return Outcome{}, fmt.Errorf("%sread decision: %w", errPrefix, err)
	}
	if !allowed {
		return c.void(ctx, g, VoidPolicySuperseded)
	}
	// A grant binds the exact policy_id and version it was decided under: if the active version of that policy_id is not the grant's, or the
	// grant names none, or the policy has none, the grant is refused and the case goes back to Trust (a recovery request), never executed.
	active, err := c.Bind.ActivePolicyVersion(ctx, g)
	if err != nil {
		return Outcome{}, fmt.Errorf("%sread active policy: %w", errPrefix, err)
	}
	if !policyBound(g.PolicyVersion) || active != g.PolicyVersion {
		return c.void(ctx, g, VoidPolicySuperseded)
	}
	if err := c.at(PointAfterE4); err != nil {
		return Outcome{}, err
	}

	// E5: the grant binds to the stored plan, a registered non-prohibited capability with an adapter, and the parameters.
	step, err := c.Bind.Plan(ctx, g)
	if err != nil {
		return Outcome{}, fmt.Errorf("%sread plan: %w", errPrefix, err)
	}
	if !bound(g, step) {
		return c.void(ctx, g, VoidBindingMismatch)
	}
	// REQ-EXE-010, EXE-16 (A2312): every write dispatches only through a connector whose current qualification places the command at a tier the write may use. A shortfall is a refusal that goes back to Trust.
	v, err := c.tierVerdict(ctx, tenantID, g, step)
	switch {
	case errors.Is(err, errTierUnbound):
		return c.void(ctx, g, VoidBindingMismatch)
	case err != nil:
		return Outcome{}, fmt.Errorf("%sread qualification: %w", errPrefix, err)
	case v.Action != connector.ActionDispatch:
		return c.voidTier(ctx, g, VoidBindingMismatch, v, &Refusal{Reason: tierRefusalCode, CapabilityID: step.CapabilityID})
	}
	// A709: the receipt's step_params are settled before the spend, so a policy or a param that cannot be disclosed stops the run with nothing spent or dispatched.
	stepParams, err := c.stepParams(step)
	if err != nil {
		return Outcome{}, err
	}
	if err := c.at(PointAfterE5); err != nil {
		return Outcome{}, err
	}

	// E6: the tenant kill switch is off and the circuit is closed. An unreadable switch counts as on.
	if on, err := c.Bind.WritesEnabled(ctx, tenantID); err != nil || !on {
		return c.void(ctx, g, VoidWritesDisabled)
	}
	// E6b: the capability's mode setting is the one the grant was bound to (TRU-21). A setting that changed, is gone or cannot be read refuses the grant; nothing is spent.
	if c.Modes != nil {
		if r := c.modeVoid(ctx, g); r != "" {
			return c.void(ctx, g, r)
		}
	}
	permit, refused := c.circuitAllow(tenantID, step.CapabilityID)
	if refused != "" {
		return c.void(ctx, g, refused)
	}
	defer permit.release() // a grant voided before the dispatch gives its call back unsettled; after the dispatch this does nothing
	if err := c.at(PointAfterE6); err != nil {
		return Outcome{}, err
	}

	// E7: revalidate. A read that cannot be made voids the grant.
	rev, err := c.Reval.Revalidate(ctx, g, step)
	if err != nil {
		return c.void(ctx, g, VoidRevalidationFailed)
	}
	if !rev.Passed {
		if err := c.Ledger.Append(ctx, tenantID, Event{Type: eventRevalidationFailed, GrantID: g.GrantID, Reason: changedFactCode, CapabilityID: step.CapabilityID, ChangedFact: firstFact(step.RevalidationReads, rev.ChangedFacts), PolicyVersion: g.PolicyVersion}); err != nil {
			return Outcome{}, fmt.Errorf("%sappend: %w", errPrefix, err)
		}
		return c.void(ctx, g, VoidStateChanged)
	}
	// A conditional write is dispatched only with the version it is conditional on, the grant's own. Without one, nothing is spent or sent.
	if step.Conditional && len(g.TargetVersions) == 0 {
		return c.void(ctx, g, VoidRevalidationFailed)
	}
	// E7 also reads the qualification again, fresh (REQ-EXE-010; PERD 27.1): a connector re-qualified lower, or whose record lapsed, after bind refuses the write here. A read that cannot be made voids the grant.
	check := tierCheck(g, step) // the spend asks it once more, in its own transaction
	v, read, err := c.tierGate(ctx, tenantID, g, step)
	if err != nil {
		return c.void(ctx, g, VoidRevalidationFailed)
	}
	if v.Action != connector.ActionDispatch {
		if err := c.Ledger.Append(ctx, tenantID, Event{Type: eventRevalidationFailed, GrantID: g.GrantID, Reason: tierRefusalCode, CapabilityID: step.CapabilityID, PolicyVersion: g.PolicyVersion}); err != nil {
			return Outcome{}, fmt.Errorf("%sappend: %w", errPrefix, err)
		}
		return c.voidTier(ctx, g, VoidStateChanged, v, nil) // the refusal is on the Record once, in REVALIDATION_FAILED above
	}
	var facts *DispatchFacts
	if step.GovernedWrite {
		facts = &read // recorded with the effect slot, which only a governed write reserves
	}
	if err := c.Ledger.Append(ctx, tenantID, Event{Type: eventRevalidationPassed, GrantID: g.GrantID, PolicyVersion: g.PolicyVersion}); err != nil {
		return Outcome{}, fmt.Errorf("%sappend: %w", errPrefix, err)
	}
	if err := c.at(PointAfterE7); err != nil {
		return Outcome{}, err
	}

	// N4 (EXE-11): what leaves this controller is the params the grant is bound to. E5 hashed the stored step, but the step was then handed to E7; the params are copied
	// now, so no other component holds the map that is sent, and the copy is hashed again before anything is spent. A change after E5 voids the grant as a binding mismatch.
	sent, ok := boundParams(g, step.Params)
	if !ok {
		return c.void(ctx, g, VoidBindingMismatch)
	}
	step.Params = sent

	// The receipt ID is minted before anything is spent or sent. If the source fails, the presentation is refused here:
	// the grant stays unspent and nothing is dispatched.
	receiptID, err := c.IDs.ReceiptID()
	if err != nil {
		return Outcome{}, fmt.Errorf("%smint receipt ID: %w: %v", errPrefix, ErrIDSource, err)
	}

	// E8: one transaction spends the grant, records the idempotency key and appends the Record events. If it
	// fails, nothing is dispatched.
	key := crypto.IdempotencyKey(crypto.IdempotencyKeyFields{TenantID: tenantID, PrincipalID: g.PrincipalID,
		SubjectRef: step.KeyFields.SubjectRef, LogicalAction: step.KeyFields.LogicalAction, ReasonCode: step.KeyFields.ReasonCode,
		PolicyScope: step.KeyFields.PolicyScope, LogicalResolutionEpoch: step.KeyFields.LogicalResolutionEpoch})
	if err := c.at(PointInSpendBeforeCommit); err != nil {
		return Outcome{}, err
	}
	spend, err := c.Ledger.Spend(ctx, SpendCommand{Grant: g, IdempotencyKey: key, LogicalAction: step.KeyFields.LogicalAction, GovernedWrite: step.GovernedWrite, Facts: facts, Tier: check})
	if errors.Is(err, ErrKeyCollision) {
		// The same key with other parameters is never dispatched (EC-E06): the grant is void and the Ledger
		// has already raised the security event.
		return c.void(ctx, g, VoidBindingMismatch)
	}
	if err != nil {
		return Outcome{}, fmt.Errorf("%sspend: %w", errPrefix, err)
	}
	switch {
	case spend.Replay:
		return Outcome{Replayed: true}, nil
	case spend.Expired:
		return c.void(ctx, g, VoidExpired) // the grant expired between E2 and its commitment (A2079): nothing was spent or sent
	case spend.WritesDisabled:
		return c.void(ctx, g, VoidWritesDisabled)
	case spend.PolicySuperseded:
		return c.void(ctx, g, VoidPolicySuperseded) // a newer policy version was published between E4 and the spend (D8, A297)
	case spend.ModeVoid != "":
		return c.void(ctx, g, spend.ModeVoid) // the capability's mode changed between E6b and the spend (REQ-TRU-017, INV-17)
	case spend.TierRefusal != (connector.Verdict{}):
		// The connector's qualification changed between E7 and the spend (REQ-EXE-010, INV-34): the same refusal as at bind, on the Record once, in GRANT_VOIDED.
		return c.voidTier(ctx, g, VoidStateChanged, spend.TierRefusal, &Refusal{Reason: tierRefusalCode, CapabilityID: step.CapabilityID})
	case spend.AgentKeysInvalid:
		// OD-P-228 point 4: nothing was written; the grant stays ISSUED; no retry (Q7). A1734, A1510: the refusal is not recorded, and the metric counts it.
		c.Metrics.countAgentKeyListSpendRefusal()
		return Outcome{AgentKeysInvalid: true}, nil
	case spend.AgentCredentialRevoked:
		return c.voidRevoked(ctx, g)
	case spend.IntentSuperseded:
		return c.void(ctx, g, VoidIntentSuperseded) // the person said something else between E3 and the spend (INP-01, A404)
	case spend.BudgetSpent:
		return Outcome{BudgetSpent: true}, nil // nothing was written; the grant stays ISSUED and the database refuses it again each time
	case spend.SlotAnswer != "":
		return Outcome{SlotHeld: spend.SlotAnswer}, nil // A888, INV-37: the slot is not free; nothing was written, nothing is dispatched, and the grant stays ISSUED
	case !spend.Spent:
		return Outcome{}, errors.New(errPrefix + "the grant store neither spent nor refused the grant")
	}
	if err := c.at(PointAfterSpend); err != nil {
		return Outcome{}, err
	}

	// E9: the one write, with the key and, for a conditional write, the expected versions.
	req := DispatchRequest{TenantID: tenantID, GrantID: g.GrantID, PrincipalID: g.PrincipalID, IdempotencyKey: key, Attempt: spend.Attempt, CapabilityID: g.CapabilityID, TargetRef: g.TargetRef,
		Params: step.Params, SlotKey: g.SlotKey, TimeoutMS: step.TimeoutMS}
	if step.Conditional {
		req.ExpectedFrom = g.TargetVersions
	}
	dispatchedAt := c.Clock.Now()
	result, callerLeft := c.send(ctx, req, expires, dispatchedAt, time.Duration(step.TimeoutMS)*time.Millisecond)
	permit.settle(result, callerLeft)
	if err := c.at(PointAfterDispatch); err != nil {
		return Outcome{}, err
	}

	// E10: classify. Silence is OUTCOME_UNKNOWN.
	state := Classify(result)
	if result.KeyCollision {
		// The target refused the same key with another payload (EC-E06): a security event, then the receipt.
		if err := c.Ledger.Append(ctx, tenantID, Event{Type: eventSecurity, Kind: kindIdempotencyCollision, GrantID: g.GrantID}); err != nil {
			return Outcome{}, fmt.Errorf("%sappend: %w", errPrefix, err)
		}
	}
	if err := c.at(PointAfterClassify); err != nil {
		return Outcome{}, err
	}

	// E11: the signed receipt, the idempotency record and the Record event in one transaction.
	rc, err := c.receipt(ctx, g, receiptID, tenantID, key, g.CapabilityID, spend.Attempt, dispatchedAt, result, state, stepParams) // logical_action of the receipt is a pack ID (execution-receipt.v1), not the key's action
	if err != nil {
		return Outcome{}, err
	}
	if err := c.at(PointInCompleteBeforeCommit); err != nil {
		return Outcome{}, err
	}
	written, err := c.completeReceipt(ctx, rc)
	if err != nil {
		return Outcome{}, fmt.Errorf("%scomplete: %w", errPrefix, err)
	}
	if err := c.at(PointAfterComplete); err != nil {
		return Outcome{}, err
	}
	if !written {
		return Outcome{Raced: true}, nil
	}
	return Outcome{Receipt: &rc}, nil
}

// grantKind is the signed kind of a grant, by the major of its schema_version (A889); false for a major this controller does not know, which verifies as nothing.
func grantKind(schemaVersion string) (sigverify.Kind, bool) {
	switch major, _, _ := strings.Cut(schemaVersion, "."); major {
	case "1":
		return sigverify.GrantV1, true
	case "2":
		return sigverify.GrantV2, true
	}
	return "", false
}

// signatureAuthorises is E1: the grant's signature verifies, through the public keys of Trust, to authorise this tenant's write. The signed bytes are the JCS form of the grant as read, without
// its sig, so a member the grant carries that Trust did not sign breaks the signature.
func (c *Controller) signatureAuthorises(sg SignedGrant, g Grant) bool {
	kind, ok := grantKind(g.SchemaVersion)
	if !ok || c.Keys == nil {
		return false
	}
	canon, err := crypto.CanonicalJSON(g)
	if err != nil {
		return false
	}
	return c.Keys.Authorise(sigverify.Signed{Kind: kind, Tenant: g.TenantID, KeyID: sg.Sig.KeyID, Value: sg.Sig.Value, Canon: canon}) == nil
}

// slotBound is the slot rule of E5 (A943, A890): the slot members exist only on a grant of major 2, and a step that declares `governed_write` needs both, a slot key and an epoch of at least 1.
func slotBound(g Grant, s PlanStep) bool {
	hasSlot := g.SlotKey != "" || g.SlotEpoch != 0
	if hasSlot && !strings.HasPrefix(g.SchemaVersion, "2.") {
		return false
	}
	return !s.GovernedWrite || (g.SlotKey != "" && g.SlotEpoch >= 1)
}

// bound is E5: every binding of the grant matches the stored plan step and the registry.
func bound(g Grant, s PlanStep) bool {
	if s.PlanHash != g.PlanHash || s.Step != g.PlanStep || s.CapabilityID != g.CapabilityID {
		return false
	}
	if !s.Registered || s.Prohibited || !s.AdapterExists || !slotBound(g, s) {
		return false
	}
	h, err := crypto.HashOf(s.Params)
	return err == nil && h == g.ParamsHash
}

// boundParams copies params and reports whether the copy still hashes to the grant's params_hash (EXE-11, N4; INV-03, INV-17). A value the copy cannot
// represent, or a hash that cannot be computed, is a mismatch: it fails closed.
func boundParams(g Grant, params map[string]any) (map[string]any, bool) {
	var cp map[string]any // a nil map stays nil: it hashes as it did at E5
	if params != nil {
		var ok bool
		if cp, ok = cloneValue(params).(map[string]any); !ok {
			return nil, false
		}
	}
	h, err := crypto.HashOf(cp)
	if err != nil || h != g.ParamsHash {
		return nil, false
	}
	return cp, true
}

// cloneValue deep-copies the JSON-shaped values a plan step's params hold. Any other type returns nil, which hashes differently from the grant's params.
func cloneValue(v any) any {
	switch x := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(x))
		for k, e := range x {
			out[k] = cloneValue(e)
		}
		return out
	case []any:
		out := make([]any, len(x))
		for i, e := range x {
			out[i] = cloneValue(e)
		}
		return out
	case nil, string, bool, int, int32, int64, uint, uint32, uint64, json.Number:
		return x
	default:
		return nil
	}
}

// voidRevoked voids a grant whose agent key or delegation was revoked at the spend (OD-P-228 point 4), as a brake hit is voided, and records SECURITY_EVENT CREDENTIAL_REVOKED (record-event.v6)
// with ids only (AGENT-13). The void comes first: if the event cannot be appended the grant is void all the same, and the error says so.
func (c *Controller) voidRevoked(ctx context.Context, g Grant) (Outcome, error) {
	// The void names the revocation (A2283): STATE_CHANGED, the authority the grant was issued on changed, with the refusal UNAUTHENTICATED for the capability on
	// GRANT_VOIDED itself, both existing contract values (record-event GrantVoidReason, errors.v4). The cause is on the Record even if the SECURITY_EVENT below fails.
	out, err := c.voidWith(ctx, g, VoidStateChanged, &Refusal{Reason: reasonUnauthenticated, CapabilityID: g.CapabilityID})
	if err != nil {
		return out, err
	}
	payload := map[string]any{"grant_id": g.GrantID, "capability_id": g.CapabilityID}
	if g.DelegationRef != nil {
		payload["delegation_ref"] = string(*g.DelegationRef)
	}
	if err := c.Ledger.Append(ctx, g.TenantID, Event{Type: eventSecurity, Kind: kindCredentialRevoked, GrantID: g.GrantID, Payload: payload}); err != nil {
		return out, fmt.Errorf("%sthe grant is void; its SECURITY_EVENT CREDENTIAL_REVOKED could not be recorded: %w", errPrefix, err)
	}
	return out, nil
}

func (c *Controller) void(ctx context.Context, g Grant, reason VoidReason) (Outcome, error) {
	return c.voidWith(ctx, g, reason, nil)
}

// voidWith is void for a refusal of a capability: the refusal's reason and capability go on the GRANT_VOIDED event (A1154).
func (c *Controller) voidWith(ctx context.Context, g Grant, reason VoidReason, refusal *Refusal) (Outcome, error) {
	if err := c.Ledger.Void(ctx, g, reason, refusal); err != nil {
		return Outcome{}, fmt.Errorf("%svoid: %w", errPrefix, err)
	}
	return Outcome{Void: reason}, nil
}

// receipt builds and signs the Execution Receipt. The receipt never says succeeded.
func (c *Controller) receipt(ctx context.Context, g Grant, receiptID, tenantID, key, action string, attempt int64, at time.Time, r TransportResult, state ExecutionState, stepParams map[string]any) (Receipt, error) {
	rc := Receipt{ReceiptID: receiptID, GrantID: g.GrantID, TenantID: tenantID, CorrelationID: g.CorrelationID, IdempotencyKey: key,
		LogicalAction: action, Attempt: attempt, DispatchedAt: at.UTC().Format(time.RFC3339Nano), TransportResult: string(r.Class), RawCode: r.RawCode, State: state, StepParams: stepParams}
	if state == StateAcknowledged {
		ack := r.ExternalAck
		rc.ExternalAck = &ack
	}
	return c.sign(ctx, rc)
}

// Document is the receipt as it is signed and stored, without the signature (contracts/schemas/execution-receipt.v1.json).
func (rc Receipt) Document() map[string]any {
	doc := map[string]any{"schema_version": receiptSchemaVersion, "correlation_id": rc.CorrelationID,
		"receipt_id": rc.ReceiptID, "grant_id": rc.GrantID, "tenant_id": rc.TenantID, "idempotency_key": rc.IdempotencyKey,
		"logical_action": rc.LogicalAction, "attempt": rc.Attempt, "dispatched_at": rc.DispatchedAt, "transport_result": rc.TransportResult,
		"execution_state": string(rc.State), "external_ack": nil}
	if rc.ExternalAck != nil {
		doc["external_ack"] = *rc.ExternalAck
	}
	if len(rc.StepParams) > 0 {
		doc["step_params"] = rc.StepParams
	}
	return doc
}

// stepParams reads the policy for the step's capability and discloses the bound params. With no policy there are none.
func (c *Controller) stepParams(step PlanStep) (map[string]any, error) {
	if c.StepParams == nil {
		return nil, nil
	}
	bound, err := c.StepParams.Bound(step.CapabilityID)
	if err != nil {
		return nil, fmt.Errorf("%sread the bound params: %w", errPrefix, err)
	}
	return DiscloseParams(step.Params, bound)
}

func (c *Controller) sign(ctx context.Context, rc Receipt) (Receipt, error) {
	if c.Receipts == nil {
		return rc, fmt.Errorf("%sno receipt signer", errPrefix)
	}
	keyID, sig, signed, err := c.Receipts.SignReceipt(ctx, rc.Document())
	if err != nil {
		err = fmt.Errorf("%ssign receipt: %w", errPrefix, err)
		if c.Outage != nil {
			err = signoutage.Join(err, c.Outage.Refused(ctx, rc.TenantID, signoutage.ReceiptSigning))
		}
		return rc, err
	}
	if c.Outage != nil {
		_ = c.Outage.Recovered(ctx, rc.TenantID, signoutage.ReceiptSigning) // the port records its own failure; it costs the accuracy of an end time, never a receipt
	}
	rc.Sig = Sig{KeyID: keyID, Value: sig}
	rc.SignedJCS = signed
	return rc, nil
}

// ErrReceiptSignature is returned when a receipt's signature is refused: no receipt is written.
var ErrReceiptSignature = errors.New(errPrefix + "the receipt's signature does not verify")

// ErrSignatureRefused is what a Ledger returns from Complete when the database refused the receipt's signature (SQLSTATE NS001,
// DEC-2026-11-01 D12). The database verifies every receipt (migration 0013); this controller does not verify it again.
var ErrSignatureRefused = errors.New(errPrefix + "the database refused the receipt's signature")

// completeReceipt hands the receipt to Complete (E11, and the sweeper's receipt). The database verifies the Ed25519
// signature before the row exists. If it refuses (a forged receipt, a revoked, retired or unregistered key, or a document that does
// not match what E8 recorded), no receipt is written, the attempt stays DISPATCHING and the sweeper takes it over; the one thing written
// is a SECURITY_EVENT SIGNATURE_INVALID, in its own transaction (rejectReceipt, DEC-2026-11-01 D12). If verification is
// unavailable the insert fails closed with another error, which is returned as it is (D13).
func (c *Controller) completeReceipt(ctx context.Context, rc Receipt) (bool, error) {
	written, err := c.Ledger.Complete(ctx, rc)
	if errors.Is(err, ErrSignatureRefused) {
		return false, c.rejectReceipt(ctx, rc, CauseSignatureNotVerified, nil)
	}
	return written, err
}

// rejectReceipt is the failure branch of completeReceipt (REQ-SEC-005: verification failures fail closed and raise an
// alert; EC-X09; DEC-2026-10-28 section 7). It appends exactly one SECURITY_EVENT SIGNATURE_INVALID, and nothing else, in a
// transaction of its own: there is no object write for it to share (REQ-AUD-001), and the receipt is never written. The
// event names the receipt, the attempt and the cause; it never holds the signature, the key ID the receipt claims or the
// document (all of them untrusted text). The result always wraps ErrReceiptSignature. If the event cannot be appended, the result also carries
// that failure, and nothing is written either.
func (c *Controller) rejectReceipt(ctx context.Context, rc Receipt, cause string, cerr error) error {
	ev := Event{Type: eventSecurity, Kind: kindSignatureInvalid, GrantID: rc.GrantID, Detail: cause,
		Payload: map[string]any{"cause": cause, "receipt_id": rc.ReceiptID, "attempt": rc.Attempt}}
	err := ErrReceiptSignature
	if cerr != nil {
		err = fmt.Errorf("%w: %v", ErrReceiptSignature, cerr)
	}
	if aerr := c.Ledger.Append(ctx, rc.TenantID, ev); aerr != nil {
		return errors.Join(err, fmt.Errorf("%sappend %s: %w", errPrefix, kindSignatureInvalid, aerr))
	}
	return err
}

// policyShape is the grant contract's pattern for policy_version (decision-grant.v1): a lower-case dotted policy ID, "@", and a numeric
// dotted version of two or three components.
var policyShape = regexp.MustCompile(`^[a-z][a-z0-9_]*(\.[a-z][a-z0-9_]*)*@[0-9]+\.[0-9]+(\.[0-9]+)?$`)

// policyBound reports whether v has the form the grant contract requires. Only then can it be compared; equality of two malformed values
// proves nothing, so it fails closed.
func policyBound(v string) bool { return policyShape.MatchString(v) }

// send is E9's one call to the target, bounded by the commitment's deadline (A2080; design v4.3 §11.2; INV-03, AGENT-08). The deadline a commitment carries is the grant's
// own expires_at, read at E2: no other send-by value exists in the product (A2101). The time left is measured on the clock interface, the same clock as E2 and the spend,
// so a process that froze after the commitment and wakes past the deadline before this check sends nothing; and the call's own time limit is the shorter of the step's
// timeout and the time left, so a request still in flight at the deadline is abandoned by its context.
//
// What this does not close (Codex on #1857): a process that freezes inside Dispatch, after its last look at the context and before the request's bytes leave, can still
// send them after the deadline. No check made in Noema's process can stop that. Only the target can, by refusing an expired or superseded request atomically with the effect,
// or by honouring the effect's idempotency key so that a late first send and a later attempt make one effect. Which of these the guarantee rests on is the Architect's decision
// (status/ING-17-commit-check.md).
//
// A send that is not made is recorded as the transport's timeout, which classifies as OUTCOME_UNKNOWN (Classify): the attempt is spent, the receipt says nothing is known,
// and Outcome settles it by the idempotency key, as it does after a crash between the spend and the send. Nothing is retried here (no retry without a new grant).
func (c *Controller) send(ctx context.Context, req DispatchRequest, deadline, now time.Time, stepTimeout time.Duration) (TransportResult, bool) {
	left := deadline.Sub(now)
	if left <= 0 {
		c.Metrics.countLateSendRefused()
		return unsentAfterDeadline(), true // nothing was sent, so the result says nothing about the target: the circuit's call is given back, not counted as its failure
	}
	if stepTimeout < left {
		left = stepTimeout
	}
	dctx, cancel := context.WithTimeout(ctx, left)
	defer cancel()
	result := c.Out.Dispatch(dctx, req)
	// Read before our own cancel: only the caller's context can have ended it this way; the step's own timeout (or the grant's deadline) ends it otherwise.
	return result, errors.Is(dctx.Err(), context.Canceled)
}
