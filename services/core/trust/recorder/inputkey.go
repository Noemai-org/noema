package recorder

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/trust/decide"
)

// inputKey is the full input tuple of a decision (ruling A186): the tenant, the intent ID, the intent hash, the sealed context snapshot and the policy version.
// The same tuple is the same input and has one decision; a new snapshot or another policy version is another input. In the database the tenant and the intent
// hash are columns and the other three are members of the signed document: the unique index decision_record_input_state_key (migration 0034, which replaced 0027's state-blind
// decision_record_input_key) is over exactly these and the confirmation state.
type inputKey struct {
	tenant, intentID, intentHash, snapshot, policy string
	// turn and principal are the key of an early decision (A581, A590; migration 0040): the client's request ID of the turn (or the UUID version 8 the intake made of a later step, A1955) and the verified principal, with an empty snapshot and policy. They are empty for every other decision.
	turn, principal string
}

// confirmation state (A366, migration 0034): the unique key decision_record_input_state_key is the tuple above and the state, the confirmation request the decision rests on ("" for none).

// lockName is the text the advisory lock is taken on. Every member matches a contract pattern that has no "|", so two different tuples never give one name.
func (k inputKey) lockName() string {
	return strings.Join([]string{k.tenant, k.intentID, k.intentHash, k.snapshot, k.policy, k.turn, k.principal}, "|")
}

// lookup reads the decision stored for the tuple, in the caller's transaction and as the caller's tenant login (forced row security; the tenant is also in the
// predicate). It returns the stored record and its grants in plan-step order, or found == false when there is none. It never writes.
//
// A stored decision that the new evaluation contradicts is not returned: ErrDecisionConflict (INV-21). What is compared is what the writer would have recorded
// from this request: the outcome, the disposition, the exact list of rule versions, and for each grant its plan step, capability, target, params hash and plan hash.
func (w *Writer) lookup(ctx context.Context, tx pgx.Tx, k inputKey, state string, r Request, basis decide.Basis) (Result, bool, error) {
	versions, err := json.Marshal(policyVersions(basis))
	if err != nil {
		return Result{}, false, fmt.Errorf("%smarshal the rule versions: %w", errPrefix, err)
	}
	var raw string
	var outcome string
	var sameVersions bool
	err = tx.QueryRow(ctx, `SELECT json::text, outcome, policy_versions_json = $6::jsonb FROM decision_record
		WHERE tenant_id = $1 AND (json ->> 'intent_id') = $2 AND intent_hash = $3 AND COALESCE(json ->> 'evidence_snapshot_id', '') = $4 AND COALESCE(json ->> 'policy_version', '') = $5
		AND COALESCE(confirmation_request_id, '') = $7
		AND COALESCE(turn_id, '') = $8 AND COALESCE(principal_id, '') = $9`,
		k.tenant, k.intentID, k.intentHash, k.snapshot, k.policy, string(versions), state, k.turn, k.principal).Scan(&raw, &outcome, &sameVersions)
	if errors.Is(err, pgx.ErrNoRows) {
		return Result{}, false, w.otherState(ctx, tx, k, r.Decision.Outcome(), state)
	}
	if err != nil {
		return Result{}, false, fmt.Errorf("%sread the stored decision: %w", errPrefix, err)
	}
	rec, err := readStoredRecord([]byte(raw))
	if err != nil {
		return Result{}, false, err
	}
	if outcome != string(r.Decision.Outcome()) || !sameVersions || rec.disposition != "" { // a record that says it followed a handoff is not the answer to a decision made now (A2309)
		return Result{}, false, ErrDecisionConflict
	}
	if k.turn != "" && (rec.packVersion != basis.PackVersion || !sameReasons(rec.reasons, r.Decision)) {
		// A581: a replay of an early decision returns the stored record only when the pack version and the reasons are the same too (the outcome is compared above).
		return Result{}, false, ErrDecisionConflict
	}
	rows, err := tx.Query(ctx, `SELECT json::text, sig_key_id, sig_value FROM decision_grant WHERE tenant_id = $1 AND decision_id = $2 ORDER BY (json ->> 'plan_step')::bigint, grant_id`, k.tenant, rec.decisionID)
	if err != nil {
		return Result{}, false, fmt.Errorf("%sread the stored grants: %w", errPrefix, err)
	}
	defer rows.Close()
	res := Result{Record: rec.v2, RecordV4: rec.v4}
	for rows.Next() {
		var graw, keyID, sigValue string
		if err := rows.Scan(&graw, &keyID, &sigValue); err != nil {
			return Result{}, false, fmt.Errorf("%sread a stored grant: %w", errPrefix, err)
		}
		signed, err := withSig(graw, contracts.CommonV1Sig{KeyId: keyID, Value: sigValue})
		if err != nil {
			return Result{}, false, fmt.Errorf("%sa stored grant is not a document: %w", errPrefix, err)
		}
		var head struct {
			SchemaVersion string `json:"schema_version"`
		}
		if err := json.Unmarshal(signed, &head); err != nil {
			return Result{}, false, fmt.Errorf("%sa stored grant is not a document: %w", errPrefix, err)
		}
		switch major, _, _ := strings.Cut(head.SchemaVersion, "."); major { // the version the document names decides how it is read, never the column
		case "2": // a governed step's grant (A1116)
			var g contracts.DecisionGrantV2
			if err := g.UnmarshalJSON(signed); err != nil {
				return Result{}, false, fmt.Errorf("%sa stored grant is not a decision-grant.v2 document: %w", errPrefix, err)
			}
			res.GrantsV2 = append(res.GrantsV2, g)
			continue
		case "3": // a grant signed in the fixed-size digest form (A2130)
			var g contracts.DecisionGrantV3
			if err := g.UnmarshalJSON(signed); err != nil {
				return Result{}, false, fmt.Errorf("%sa stored grant is not a decision-grant.v3 document: %w", errPrefix, err)
			}
			res.GrantsV3 = append(res.GrantsV3, g)
			continue
		}
		var g contracts.DecisionGrantV1
		if err := g.UnmarshalJSON(signed); err != nil {
			return Result{}, false, fmt.Errorf("%sa stored grant is not a decision-grant.v1 document: %w", errPrefix, err)
		}
		res.Grants = append(res.Grants, g)
	}
	if err := rows.Err(); err != nil {
		return Result{}, false, fmt.Errorf("%sread the stored grants: %w", errPrefix, err)
	}
	if !sameGrants(res, r) {
		return Result{}, false, ErrDecisionConflict
	}
	if r.Decision.Outcome() == decide.Allow {
		// A233: the stored ALLOW followed the confirmation it spent (or none). A retry that names another is not the same input: a typed conflict, nothing spent or written.
		var spent string
		err := tx.QueryRow(ctx, `SELECT confirmation_event_id FROM confirmation_spend WHERE tenant_id = $1 AND decision_id = $2`, k.tenant, rec.decisionID).Scan(&spent)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return Result{}, false, fmt.Errorf("%sread the stored confirmation spend: %w", errPrefix, err)
		}
		if spent != r.ConfirmationEventID {
			return Result{}, false, ErrDecisionConflict
		}
	}
	return res, true, nil
}

// withSig puts the signature the columns hold back into the stored signed part, so the grant that a retry returns is the one that was issued.
func withSig(stored string, sig contracts.CommonV1Sig) ([]byte, error) {
	var doc map[string]json.RawMessage
	if err := json.Unmarshal([]byte(stored), &doc); err != nil {
		return nil, err
	}
	raw, err := json.Marshal(sig)
	if err != nil {
		return nil, err
	}
	doc["sig"] = raw
	return json.Marshal(doc)
}

// storedRecord is a stored Decision Record read in the form its own schema_version names: the members the replay check compares, and the typed record the Result returns.
type storedRecord struct {
	decisionID, disposition, packVersion string
	reasons                              []string
	v2                                   contracts.DecisionRecordV2
	v4                                   *contracts.DecisionRecordV4
}

// readStoredRecord reads a stored record through the generated type of the major the document itself names (never the column): major 4 is a record signed in the fixed-size digest form (A2130),
// every other major is read as the decision-record.v2 the Writer has always stored.
func readStoredRecord(raw []byte) (storedRecord, error) {
	var head struct {
		SchemaVersion string `json:"schema_version"`
	}
	if err := json.Unmarshal(raw, &head); err != nil {
		return storedRecord{}, fmt.Errorf("%sthe stored decision is not a document: %w", errPrefix, err)
	}
	if major, _, _ := strings.Cut(head.SchemaVersion, "."); major == "4" {
		var rec contracts.DecisionRecordV4
		if err := rec.UnmarshalJSON(raw); err != nil {
			return storedRecord{}, fmt.Errorf("%sthe stored decision is not a decision-record.v4 document: %w", errPrefix, err)
		}
		out := storedRecord{decisionID: string(rec.DecisionId), packVersion: rec.PackVersion, v4: &rec}
		if rec.DispositionDecisionId.Set && !rec.DispositionDecisionId.Null {
			out.disposition = string(rec.DispositionDecisionId.Value)
		}
		for _, c := range rec.ReasonCodes {
			out.reasons = append(out.reasons, string(c))
		}
		return out, nil
	}
	var rec contracts.DecisionRecordV2
	if err := rec.UnmarshalJSON(raw); err != nil {
		return storedRecord{}, fmt.Errorf("%sthe stored decision is not a decision-record.v2 document: %w", errPrefix, err)
	}
	out := storedRecord{decisionID: string(rec.DecisionId), packVersion: rec.PackVersion, v2: rec}
	if rec.DispositionDecisionId.Set && !rec.DispositionDecisionId.Null {
		out.disposition = string(rec.DispositionDecisionId.Value)
	}
	for _, c := range rec.ReasonCodes {
		out.reasons = append(out.reasons, string(c))
	}
	return out, nil
}

// sameGrants reports whether the stored grants are the ones this request asks for: the same number, and for each plan step the same capability, target, params
// hash and plan hash. Nothing else of a grant (its nonce, window, signature) is compared: those are the stored grant's own.
func sameGrants(res Result, r Request) bool {
	type stored struct {
		capabilityID, targetRef string
		paramsHash, planHash    contracts.CommonV1Hash
		planStep                int64
		v2, slot                bool
		delegation              string // the agent's delegation a v2 or v3 grant signs (actor kind AGENT); "" for a person's grant
		anyStep                 bool   // a v3 grant (A2130) is issued for every kind of step, so its form says nothing of whether the step is governed or an agent's
	}
	var all []stored
	for _, g := range res.Grants {
		all = append(all, stored{string(g.CapabilityId), string(g.TargetRef), g.ParamsHash, g.PlanHash, g.PlanStep, false, false, "", false})
	}
	for _, g := range res.GrantsV2 {
		all = append(all, stored{string(g.CapabilityId), string(g.TargetRef), g.ParamsHash, g.PlanHash, g.PlanStep, true, g.SlotKey != nil,
			delegationOf(g.ActorKind != nil && *g.ActorKind == contracts.EnumsV2ActorKindAGENT, g.DelegationRef), false})
	}
	for _, g := range res.GrantsV3 {
		all = append(all, stored{string(g.CapabilityId), string(g.TargetRef), contracts.CommonV1Hash(g.ParamsHash), contracts.CommonV1Hash(g.PlanHash), g.PlanStep, false, g.SlotKey != nil,
			delegationOf(g.ActorKind != nil && *g.ActorKind == contracts.EnumsV3ActorKindAGENT, g.DelegationRef), true})
	}
	if len(all) != len(r.Steps) {
		return false
	}
	want := make(map[int64]int, len(r.Steps))
	for i, s := range r.Steps {
		if _, dup := want[s.PlanStep]; dup {
			return false
		}
		want[s.PlanStep] = i
	}
	for _, g := range all {
		i, ok := want[g.planStep]
		if !ok {
			return false
		}
		s := r.Steps[i]
		// issue's rule (issue.go): a governed step or an agent's step was issued a v2 grant, any other step a v1 grant, and under a signer that needs the digest form every step a v3 grant. A retry that
		// changes whether the step is governed, whose agent it is, or under which delegation (BEN-39 P5b, A1677) is not the same input.
		stepDlg := ""
		if s.Agent != nil {
			stepDlg = s.Agent.DelegationRef
		}
		if g.capabilityID != s.CapabilityID || g.targetRef != s.TargetRef || g.paramsHash != s.ParamsHash || g.planHash != s.PlanHash ||
			(!g.anyStep && g.v2 != (s.Slot != nil || s.Agent != nil)) || g.slot != (s.Slot != nil) || g.delegation != stepDlg {
			return false
		}
		delete(want, g.planStep)
	}
	return len(want) == 0
}

// delegationOf is the delegation a stored grant signs for the comparison with a step: the agent's delegation, "" for a person's grant, and a text that matches no step for a grant that is neither (A1677: missing means refuse, not human).
func delegationOf(isAgent bool, ref *contracts.CommonV2DelegationId) string {
	switch {
	case isAgent && ref != nil:
		return string(*ref)
	case isAgent:
		return "\x00an agent grant with no delegation" // matches no step: every agent step names its delegation (grants.Step validation)
	case ref != nil:
		// EL on #1586 (A1677): a delegation with no AGENT kind is never read as a person's grant; it matches no step.
		return "\x00a delegation with no agent kind"
	}
	return ""
}

// errUnresolved is resolveState's answer for an ALLOW that names a confirmation that is not recorded for the tenant. It is internal: the writer turns it into ErrConfirmationNotValid,
// or into ErrDecisionConflict when the input already has an ALLOW.
var errUnresolved = errors.New(errPrefix + "the confirmation is not recorded")

// errDeclinedUnowned is resolveState's answer for a REJECT that names a declined request which is not a request of the tenant and of the decision's intent (A507). It is internal: the
// writer turns it into ErrDeclinedRequestNotValid.
var errDeclinedUnowned = errors.New(errPrefix + "the declined request is not recorded for this tenant and intent")

// noState is a state that no stored decision has (a stored state is NULL or a cfr_ ID): with it otherState reports every decision of the outcome on the tuple.
const noState = "?"

// resolveState is the confirmation state of the decision a request asks for (A366): the confirmation request it rests on, or "" for none. An ALLOW that follows a confirmation rests on the
// request that confirmation resolved, read from confirmation_resolution as the caller's tenant login (row security hides another tenant's; the tenant is also in the predicate); a
// confirmation that is not recorded for the tenant is errUnresolved. A REJECT DECLINED_BY_APPROVER rests on the declined request it names, which must be a request of the tenant and of the
// decision's intent (errDeclinedUnowned, A507). Every other decision rests on none.
func resolveState(ctx context.Context, tx pgx.Tx, r Request) (string, error) {
	switch {
	case r.Decision.Outcome() == decide.Allow && r.ConfirmationEventID != "":
		var request string
		err := tx.QueryRow(ctx, `SELECT confirmation_request_id FROM confirmation_resolution WHERE tenant_id = $1 AND confirmation_event_id = $2`, r.TenantID, r.ConfirmationEventID).Scan(&request)
		if errors.Is(err, pgx.ErrNoRows) {
			return "", errUnresolved
		}
		if err != nil {
			return "", fmt.Errorf("%sread the confirmation the decision follows: %w", errPrefix, err)
		}
		return request, nil
	case r.Decision.Outcome() == decide.Reject:
		rests := r.DeclinedRequestID
		if rests == "" {
			rests = r.RefusedRequestID
		}
		if rests == "" {
			return "", nil
		}
		// A507: the request a decline rests on is a request of this tenant (row security hides another tenant's; the tenant is in the predicate too) and of this decision's intent.
		// A request is never updated or deleted, so a stored decline stays valid on a retry.
		var intent string
		err := tx.QueryRow(ctx, `SELECT intent_id FROM confirmation_request WHERE tenant_id = $1 AND confirmation_request_id = $2`, r.TenantID, rests).Scan(&intent)
		if errors.Is(err, pgx.ErrNoRows) || err == nil && intent != r.IntentID {
			return "", errDeclinedUnowned
		}
		if err != nil {
			return "", fmt.Errorf("%sread the declined request: %w", errPrefix, err)
		}
		return rests, nil
	}
	return "", nil
}

// otherState is the answer when no decision of the tuple has this state: nil, unless another decision of the tuple, of the same outcome, rests on another state, which is
// ErrDecisionConflict (A366, INV-21): a tuple has one decision of an outcome, so two accepted confirmations of one binding, or a confirmation and none, cannot give two grants on one
// input, and a CONFIRM and the ALLOW that follows its ACCEPT (two outcomes) are the two decisions the state makes possible. The caller holds the tuple's advisory lock (the lock name has no
// state in it), so no writer of the tuple can add one between this read and its insert.
func (w *Writer) otherState(ctx context.Context, tx pgx.Tx, k inputKey, outcome decide.Outcome, state string) error {
	var n int
	err := tx.QueryRow(ctx, `SELECT count(*) FROM decision_record
		WHERE tenant_id = $1 AND (json ->> 'intent_id') = $2 AND intent_hash = $3 AND COALESCE(json ->> 'evidence_snapshot_id', '') = $4 AND COALESCE(json ->> 'policy_version', '') = $5
		AND outcome = $6 AND COALESCE(confirmation_request_id, '') <> $7
		AND COALESCE(turn_id, '') = $8 AND COALESCE(principal_id, '') = $9`, k.tenant, k.intentID, k.intentHash, k.snapshot, k.policy, string(outcome), state, k.turn, k.principal).Scan(&n)
	if err != nil {
		return fmt.Errorf("%sread the decisions of the input: %w", errPrefix, err)
	}
	if n > 0 {
		return ErrDecisionConflict
	}
	return nil
}

// sameReasons reports whether the stored record carries the reason codes of the decision, in the same order.
func sameReasons(stored []string, d decide.Decision) bool {
	want := reasonCodes(d)
	if len(stored) != len(want) {
		return false
	}
	for i := range want {
		if stored[i] != string(want[i]) {
			return false
		}
	}
	return true
}
