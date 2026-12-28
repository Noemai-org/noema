package reconstruct

// REC-19 (A1110, A1114; REQ-AUD-003, REQ-AUD-004, REQ-VER-007; INV-14, AGENT-15; [REC], OD-P-184): the allow-list of the payload members the reconstruction view serves, one entry for each
// event type that record-event.v4.json gives a payload, and each entry is the contract's definition restated member by member (name, type, pattern, enum, bounds, items, the nested
// verdict document, and the members that are required). payload_allow_test.go reads the schema and fails when this table and the contract differ in either direction, so a change
// of a definition is a failing test here and a new minor of the contract, never a silent drift. The member names are the contract's own; nothing here names an industry (INV-14).

// reasonCodes is the list of reason codes of PolicyEvaluatedPayload: core codes and pack codes, at least one, each once.
var reasonCodes = reasonCodesOf()

// refusalReasonCodes is that of TrustRefusedPayload since minor 4.14 (A2285): one core code more, which a refusal may state and a policy never does.
var refusalReasonCodes = reasonCodesOf("CAPABILITY_MODE_NOT_SET")

func reasonCodesOf(more ...string) shape {
	return shape{kind: "array", minItems: 1, unique: true, items: &shape{kind: "string", pats: []string{`^[a-z][a-z0-9]*\.reason\.[a-z][a-z0-9_]*$`}, enum: append([]string{
		"PROHIBITED_CAPABILITY", "AMBIGUOUS_COUNTERPARTY", "DECLINED_BY_APPROVER", "POLICY_VERSION_MISMATCH", "INSUFFICIENT_EVIDENCE", "STALE_EVIDENCE", "INTENT_INVALID",
		"UNAUTHENTICATED", "WRITES_DISABLED", "OUT_OF_SCOPE", "NOT_AUTHORIZED", "NOT_FOUND_OR_NOT_AUTHORIZED", "PLAN_INVALID", "NO_PERMITTING_RULE", "RATE_LIMITED",
		"INTERNAL_ERROR", "MODE_NOT_ENABLED", "TARGET_FROZEN", "CLOCK_BREACHED_UNROUTED", "DISPATCH_BUDGET_EXHAUSTED", "NO_RUNNABLE_CAPABILITY", "MISSING_SLOT",
		"ROUNDS_EXHAUSTED",
	}, more...)}}
}

// reasonCodesOrNone is reasonCodes with no lower bound: a decision may state no reason (DecisionMadePayload, A2026).
var reasonCodesOrNone = func() shape { s := reasonCodes; s.minItems = 0; return s }()

// payloadTable is the static restatement; payloadAllow is it with its patterns compiled (see payload.go).
var payloadTable = map[string][]payloadForm{
	"PLAN_CREATED":          planCreated,
	"CONFIRMATION_RECEIVED": confirmationReceived,
	"EXPLANATION_RENDERED":  explanationRendered,
	"CIRCUIT_STATE_CHANGED": {
		{def: "CircuitStateChangedPayload",
			members: map[string]shape{
				"capability_id":   {kind: "string", pats: []string{`^[a-z][a-z0-9]*(\.[a-z][a-z0-9_]*)+$`}},
				"from_state":      {kind: "string", enum: []string{"CLOSED", "OPEN", "HALF_OPEN"}},
				"reason":          {kind: "string", enum: []string{"ERROR_RATE_REACHED", "COOLDOWN_ELAPSED", "PROBE_SUCCEEDED", "PROBE_FAILED", "CHANGE_NOT_RECORDED"}},
				"to_state":        {kind: "string", enum: []string{"CLOSED", "OPEN", "HALF_OPEN"}},
				"window_calls":    {kind: "integer", hi: maxSafeInt, hasHi: true},
				"window_failures": {kind: "integer", hi: maxSafeInt, hasHi: true},
			},
			required: []string{"capability_id", "from_state", "reason", "to_state", "window_calls", "window_failures"},
		},
	},
	"CONNECTOR_QUALIFIED": {
		{def: "ConnectorQualifiedPayload",
			members: map[string]shape{
				"command":            {kind: "string", pats: []string{`^[a-z][a-z0-9_.]{1,63}$`}},
				"connector_id":       {kind: "string", pats: []string{`^[a-z][a-z0-9_-]{1,63}$`}},
				"qualification_hash": {kind: "string", pats: []string{`^sha256:[0-9a-f]{64}$`}},
				"qualified_at":       {kind: "string", pats: []string{`^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}(\.[0-9]{1,9})?Z$`}},
				"tier":               {kind: "string", enum: []string{"A", "B", "C"}},
				"valid_until":        {kind: "string", pats: []string{`^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}(\.[0-9]{1,9})?Z$`}},
			},
			required: []string{"command", "connector_id", "qualification_hash", "qualified_at", "tier", "valid_until"},
		},
	},
	"DISPATCH_ATTEMPTED": {
		{def: "DispatchAttemptedServedPayload",
			members: map[string]shape{
				"attempt":         {kind: "integer", lo: 1, hi: maxSafeInt, hasHi: true},
				"capability":      {kind: "string", pats: []string{`^[a-z][a-z0-9]*(\.[a-z][a-z0-9_]*)+$`}},
				"idempotency_key": {kind: "string", pats: []string{`^idk_v1_[0-9a-f]{64}$`}},
				"params_hash":     {kind: "string", pats: []string{`^sha256:[0-9a-f]{64}$`}},
				"target_ref":      {kind: "string", pats: []string{`^[a-z][a-z0-9]*\.[a-z][a-z0-9_]*:[A-Za-z0-9_.-]{1,64}$`}},
			},
			required: []string{"attempt", "capability", "idempotency_key", "params_hash", "target_ref"},
		},
	},
	"EFFECT_SLOT_APPLIED": {
		{def: "EffectSlotAppliedPayload",
			members: map[string]shape{
				"capability_id": {kind: "string", pats: []string{`^[a-z][a-z0-9]*(\.[a-z][a-z0-9_]*)+$`}},
				"finding_id":    {kind: "string", pats: []string{`^[a-z]{2,6}_[0-9A-Za-z]{2,32}$`}},
				"grant_id":      {kind: "string", pats: []string{`^grt_[0-9A-Za-z]{2,32}$`}},
				"slot_epoch":    {kind: "integer", lo: 1, hi: maxSafeInt, hasHi: true},
				"slot_key":      {kind: "string", pats: []string{`^[A-Za-z0-9_.:|-]{1,200}$`}},
			},
			required: []string{"capability_id", "finding_id", "grant_id", "slot_epoch", "slot_key"},
		},
	},
	"EFFECT_SLOT_DISPATCHED": {
		{def: "EffectSlotDispatchedPayload",
			members: map[string]shape{
				"capability_id":         {kind: "string", pats: []string{`^[a-z][a-z0-9]*(\.[a-z][a-z0-9_]*)+$`}},
				"correction":            {kind: "boolean"},
				"decision_id":           {kind: "string", pats: []string{`^dec_[0-9A-Za-z]{2,32}$`}},
				"grant_id":              {kind: "string", pats: []string{`^grt_[0-9A-Za-z]{2,32}$`}},
				"mode":                  {kind: "string", enum: []string{"AUTONOMOUS", "APPROVED"}},
				"qualification_current": {kind: "boolean"},
				"qualified_tier":        {kind: "string", enum: []string{"A", "B", "C"}},
				"rests_on_absence":      {kind: "boolean"},
				"slot_epoch":            {kind: "integer", lo: 1, hi: maxSafeInt, hasHi: true},
				"slot_key":              {kind: "string", pats: []string{`^[A-Za-z0-9_.:|-]{1,200}$`}},
			},
			required: []string{"capability_id", "grant_id", "slot_epoch", "slot_key"},
		},
	},
	"EFFECT_SLOT_RELEASED": {
		{def: "EffectSlotReleasedPayload",
			members: map[string]shape{
				"capability_id": {kind: "string", pats: []string{`^[a-z][a-z0-9]*(\.[a-z][a-z0-9_]*)+$`}},
				"decision_id":   {kind: "string", pats: []string{`^dec_[0-9A-Za-z]{2,32}$`}},
				"finding_id":    {kind: "string", pats: []string{`^[a-z]{2,6}_[0-9A-Za-z]{2,32}$`}},
				"grant_id":      {kind: "string", pats: []string{`^grt_[0-9A-Za-z]{2,32}$`}},
				"slot_epoch":    {kind: "integer", lo: 1, hi: maxSafeInt, hasHi: true},
				"slot_key":      {kind: "string", pats: []string{`^[A-Za-z0-9_.:|-]{1,200}$`}},
			},
			required: []string{"capability_id", "decision_id", "finding_id", "grant_id", "slot_epoch", "slot_key"},
		},
	},
	"EFFECT_SLOT_RESERVED": {
		{def: "EffectSlotReservedPayload",
			members: map[string]shape{
				"capability_id": {kind: "string", pats: []string{`^[a-z][a-z0-9]*(\.[a-z][a-z0-9_]*)+$`}},
				"grant_id":      {kind: "string", pats: []string{`^grt_[0-9A-Za-z]{2,32}$`}},
				"slot_epoch":    {kind: "integer", lo: 1, hi: maxSafeInt, hasHi: true},
				"slot_key":      {kind: "string", pats: []string{`^[A-Za-z0-9_.:|-]{1,200}$`}},
			},
			required: []string{"capability_id", "grant_id", "slot_epoch", "slot_key"},
		},
	},
	"EFFECT_SLOT_UNKNOWN": {
		{def: "EffectSlotUnknownPayload",
			members: map[string]shape{
				"capability_id": {kind: "string", pats: []string{`^[a-z][a-z0-9]*(\.[a-z][a-z0-9_]*)+$`}},
				"grant_id":      {kind: "string", pats: []string{`^grt_[0-9A-Za-z]{2,32}$`}},
				"slot_epoch":    {kind: "integer", lo: 1, hi: maxSafeInt, hasHi: true},
				"slot_key":      {kind: "string", pats: []string{`^[A-Za-z0-9_.:|-]{1,200}$`}},
			},
			required: []string{"capability_id", "grant_id", "slot_epoch", "slot_key"},
		},
	},
	"EXPOSURE_RECORDED": {
		{def: "ExposureRecordedPayload",
			members: map[string]shape{
				"decision_id":     {kind: "string", pats: []string{`^dec_[0-9A-Za-z]{2,32}$`}},
				"incident_id":     {kind: "string", pats: []string{`^inc_[0-9A-Za-z]{2,32}$`}},
				"limit_magnitude": {kind: "integer", lo: 1, hi: maxSafeInt, hasHi: true},
				"magnitude":       {kind: "integer", lo: 1, hi: maxSafeInt, hasHi: true},
				"unit":            {kind: "string", pats: []string{`^[A-Z]{3}$`, `^[a-z][a-z0-9]*\.unit\.[a-z][a-z0-9_]*$`}},
				"used_magnitude":  {kind: "integer", hi: maxSafeInt, hasHi: true},
			},
			required: []string{"decision_id", "incident_id", "limit_magnitude", "magnitude", "unit", "used_magnitude"},
		},
	},
	"EXPOSURE_RELEASED": {
		{def: "ExposureReleasedPayload",
			members: map[string]shape{
				"decision_id":     {kind: "string", pats: []string{`^dec_[0-9A-Za-z]{2,32}$`}},
				"limit_magnitude": {kind: "integer", lo: 1, hi: maxSafeInt, hasHi: true},
				"magnitude":       {kind: "integer", lo: 1, hi: maxSafeInt, hasHi: true},
				"reason":          {kind: "string", enum: []string{"WATCH_CLOSED", "REMEDY_UNDONE", "GRANT_EXPIRED", "GRANT_VOIDED"}},
				"unit":            {kind: "string", pats: []string{`^[A-Z]{3}$`, `^[a-z][a-z0-9]*\.unit\.[a-z][a-z0-9_]*$`}},
				"used_magnitude":  {kind: "integer", hi: maxSafeInt, hasHi: true},
			},
			required: []string{"decision_id", "limit_magnitude", "magnitude", "reason", "unit", "used_magnitude"},
		},
	},
	"EXPOSURE_RESERVED": {
		{def: "ExposureReservedPayload",
			members: map[string]shape{
				"decision_id":     {kind: "string", pats: []string{`^dec_[0-9A-Za-z]{2,32}$`}},
				"limit_magnitude": {kind: "integer", lo: 1, hi: maxSafeInt, hasHi: true},
				"magnitude":       {kind: "integer", lo: 1, hi: maxSafeInt, hasHi: true},
				"unit":            {kind: "string", pats: []string{`^[A-Z]{3}$`, `^[a-z][a-z0-9]*\.unit\.[a-z][a-z0-9_]*$`}},
				"used_magnitude":  {kind: "integer", hi: maxSafeInt, hasHi: true},
			},
			required: []string{"decision_id", "limit_magnitude", "magnitude", "unit", "used_magnitude"},
		},
	},
	"GRANT_VOIDED": {
		{def: "GrantVoidedPayload",
			members: map[string]shape{
				"capability_id":  {kind: "string", pats: []string{`^[a-z][a-z0-9]*(\.[a-z][a-z0-9_]*)+$`}},
				"from_status":    {kind: "string", enum: []string{"ISSUED", "SPENT"}},
				"grant_id":       {kind: "string", pats: []string{`^grt_[0-9A-Za-z]{2,32}$`}},
				"policy_version": {kind: "string", pats: []string{`^[a-z][a-z0-9_]*(\.[a-z][a-z0-9_]*)*@[0-9]+\.[0-9]+(\.[0-9]+)?$`}},
				"principal_ref":  {kind: "string", pats: []string{`^usr_[0-9A-Za-z]{2,32}$`}},
				"reason":         {kind: "string", enum: []string{"INTENT_SUPERSEDED", "STATE_CHANGED", "POLICY_SUPERSEDED", "SIGNATURE_INVALID", "EXPIRED", "BINDING_MISMATCH", "WRITES_DISABLED", "REVALIDATION_UNAVAILABLE", "REJECTED_STALE_VERSION", "CIRCUIT_OPEN"}},
				"receipt_id":     {kind: "string", pats: []string{`^rcp_[0-9A-Za-z]{2,32}$`}},
				"refusal_reason": {kind: "string", enum: []string{"INPUT_INVALID", "SCHEMA_INVALID", "UNKNOWN_ENUM_VALUE", "SESSION_INVALID", "UNAUTHENTICATED", "NOT_FOUND_OR_NOT_AUTHORIZED", "REQUEST_ID_REUSED", "AMBIGUOUS_TARGET", "STALE_CANDIDATE_SET", "EVIDENCE_UNAVAILABLE", "EVIDENCE_STALE", "CONTRADICTORY_STATE", "POLICY_STALE", "GRANT_INVALID", "GRANT_EXPIRED", "GRANT_ALREADY_SPENT", "CONFIRMATION_EXPIRED", "CONFIRMATION_BINDING_MISMATCH", "APPROVER_NOT_ELIGIBLE", "CAPABILITY_PROHIBITED", "CAPABILITY_NOT_REGISTERED", "IDEMPOTENCY_CONFLICT", "DUPLICATE_CREATE", "REJECTED_STALE_VERSION", "TARGET_RATE_LIMITED", "TARGET_TIMEOUT", "OUTCOME_UNKNOWN", "POSTCONDITION_UNVERIFIED", "RECORD_INTEGRITY_FAILURE", "WRITES_DISABLED", "PROVIDER_UNAVAILABLE", "DEPENDENCY_UNAVAILABLE", "CALLBACK_DELIVERY_FAILED", "INTERNAL_SAFETY_BLOCK", "REMEDY_SLOT_TAKEN", "ORIGINAL_EFFECT_CONFIRMED", "ALREADY_CORRECTED", "FINALITY_NOT_ESTABLISHED", "EXPOSURE_ENVELOPE_FULL", "CONNECTOR_TIER_INSUFFICIENT", "CONTACT_OWNERSHIP_UNVERIFIED", "MAGNITUDE_EXCEEDS_BOUND", "AMBIGUOUS_SUBJECT"}},
				"to_status":      {kind: "string", enum: []string{"VOID"}},
			},
			required: []string{"from_status", "grant_id", "reason", "to_status"},
		},
	},
	"GRANT_SPENT": {
		{def: "GrantSpentServedPayload",
			members: map[string]shape{
				"attempt":         {kind: "integer", lo: 1, hi: maxSafeInt, hasHi: true},
				"grant_id":        {kind: "string", pats: []string{`^grt_[0-9A-Za-z]{2,32}$`}},
				"idempotency_key": {kind: "string", pats: []string{`^idk_v1_[0-9a-f]{64}$`}},
			},
			required: []string{"attempt", "grant_id", "idempotency_key"},
		},
	},
	"INCIDENT_OPENED": {
		{def: "IncidentOpenedPayload",
			members: map[string]shape{
				"decision_id": {kind: "string", pats: []string{`^dec_[0-9A-Za-z]{2,32}$`}},
				"incident_id": {kind: "string", pats: []string{`^inc_[0-9A-Za-z]{2,32}$`}},
				"kind":        {kind: "string", enum: []string{"LATE_SUCCESS"}},
				"magnitude":   {kind: "integer", lo: 1, hi: maxSafeInt, hasHi: true},
				"opened_at":   {kind: "string", pats: []string{`^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}(\.[0-9]{1,9})?Z$`}},
				"slot_key":    {kind: "string", pats: []string{`^[A-Za-z0-9_.:|-]{1,200}$`}},
				"unit":        {kind: "string", pats: []string{`^[A-Z]{3}$`, `^[a-z][a-z0-9]*\.unit\.[a-z][a-z0-9_]*$`}},
			},
			required: []string{"decision_id", "incident_id", "kind", "magnitude", "opened_at", "slot_key", "unit"},
		},
	},
	"POST_REMEDY_WATCH_CLOSED": {
		{def: "PostRemedyWatchClosedPayload",
			members: map[string]shape{
				"closed_at":            {kind: "string", pats: []string{`^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}(\.[0-9]{1,9})?Z$`}},
				"decision_id":          {kind: "string", pats: []string{`^dec_[0-9A-Za-z]{2,32}$`}},
				"evidence_hash":        {kind: "string", pats: []string{`^sha256:[0-9a-f]{64}$`}},
				"incident_id":          {kind: "string", pats: []string{`^inc_[0-9A-Za-z]{2,32}$`}},
				"post_remedy_watch_id": {kind: "string", pats: []string{`^prw_[0-9A-Za-z]{2,32}$`}},
				"result":               {kind: "string", enum: []string{"NO_LATE_SUCCESS", "LATE_SUCCESS"}},
				"slot_key":             {kind: "string", pats: []string{`^[A-Za-z0-9_.:|-]{1,200}$`}},
			},
			required: []string{"closed_at", "decision_id", "post_remedy_watch_id", "result", "slot_key"},
			cond:     &conditional{when: "result", value: "LATE_SUCCESS", members: []string{"evidence_hash", "incident_id"}},
		},
	},
	"POST_REMEDY_WATCH_OPENED": {
		{def: "PostRemedyWatchOpenedPayload",
			members: map[string]shape{
				"closes_at":            {kind: "string", pats: []string{`^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}(\.[0-9]{1,9})?Z$`}},
				"decision_id":          {kind: "string", pats: []string{`^dec_[0-9A-Za-z]{2,32}$`}},
				"grant_id":             {kind: "string", pats: []string{`^grt_[0-9A-Za-z]{2,32}$`}},
				"opens_at":             {kind: "string", pats: []string{`^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}(\.[0-9]{1,9})?Z$`}},
				"post_remedy_watch_id": {kind: "string", pats: []string{`^prw_[0-9A-Za-z]{2,32}$`}},
				"slot_key":             {kind: "string", pats: []string{`^[A-Za-z0-9_.:|-]{1,200}$`}},
			},
			required: []string{"closes_at", "decision_id", "grant_id", "opens_at", "post_remedy_watch_id", "slot_key"},
		},
	},
	"RECEIPT": {
		{def: "ReceiptServedPayload",
			members: map[string]shape{
				"attempt":         {kind: "integer", lo: 1, hi: maxSafeInt, hasHi: true},
				"grant_id":        {kind: "string", pats: []string{`^grt_[0-9A-Za-z]{2,32}$`}},
				"idempotency_key": {kind: "string", pats: []string{`^idk_v1_[0-9a-f]{64}$`}},
				"receipt_id":      {kind: "string", pats: []string{`^rcp_[0-9A-Za-z]{2,32}$`}},
			},
			required: []string{"attempt", "grant_id", "idempotency_key", "receipt_id"},
		},
	},
	"RECOVERY_REQUESTED": {
		{def: "RecoveryRequestedServedPayload",
			members: map[string]shape{
				"reason":              {kind: "string", enum: []string{"PREDICATE_TRUE", "VERIFIED_ABSENT", "PREDICATE_FALSE", "POSTCONDITION_UNVERIFIED", "PENDING_CONDITION", "READS_EXHAUSTED", "INCOMPLETE_READ", "MALFORMED_READ", "READ_REFUSED", "INCONSISTENT_EVIDENCE", "PREDICATE_UNKNOWN", "NOT_QUERYABLE_BY_KEY", "RECEIPT_UNVERIFIABLE", "WATCH_UNUSABLE"}},
				"recovery_request_id": {kind: "string", pats: []string{`^rrq_[0-9A-Za-z]{2,32}$`}},
				"verdict_id":          {kind: "string", pats: []string{`^ver_[0-9A-Za-z]{2,32}$`}},
			},
			required: []string{"reason", "recovery_request_id", "verdict_id"},
		},
	},
	"REVALIDATION_FAILED": {
		{def: "RevalidationFailedPayload",
			members: map[string]shape{
				"capability_id":  {kind: "string", pats: []string{`^[a-z][a-z0-9]*(\.[a-z][a-z0-9_]*)+$`}},
				"changed_fact":   {kind: "string", pats: []string{`^[a-z][a-z_.]{0,63}$`}, maxLen: 64},
				"policy_version": {kind: "string", pats: []string{`^[a-z][a-z0-9_]*(\.[a-z][a-z0-9_]*)*@[0-9]+\.[0-9]+(\.[0-9]+)?$`}},
				"reason":         {kind: "string", enum: []string{"INPUT_INVALID", "SCHEMA_INVALID", "UNKNOWN_ENUM_VALUE", "SESSION_INVALID", "UNAUTHENTICATED", "NOT_FOUND_OR_NOT_AUTHORIZED", "REQUEST_ID_REUSED", "AMBIGUOUS_TARGET", "STALE_CANDIDATE_SET", "EVIDENCE_UNAVAILABLE", "EVIDENCE_STALE", "CONTRADICTORY_STATE", "POLICY_STALE", "GRANT_INVALID", "GRANT_EXPIRED", "GRANT_ALREADY_SPENT", "CONFIRMATION_EXPIRED", "CONFIRMATION_BINDING_MISMATCH", "APPROVER_NOT_ELIGIBLE", "CAPABILITY_PROHIBITED", "CAPABILITY_NOT_REGISTERED", "IDEMPOTENCY_CONFLICT", "DUPLICATE_CREATE", "REJECTED_STALE_VERSION", "TARGET_RATE_LIMITED", "TARGET_TIMEOUT", "OUTCOME_UNKNOWN", "POSTCONDITION_UNVERIFIED", "RECORD_INTEGRITY_FAILURE", "WRITES_DISABLED", "PROVIDER_UNAVAILABLE", "DEPENDENCY_UNAVAILABLE", "CALLBACK_DELIVERY_FAILED", "INTERNAL_SAFETY_BLOCK", "REMEDY_SLOT_TAKEN", "ORIGINAL_EFFECT_CONFIRMED", "ALREADY_CORRECTED", "FINALITY_NOT_ESTABLISHED", "EXPOSURE_ENVELOPE_FULL", "CONNECTOR_TIER_INSUFFICIENT", "CONTACT_OWNERSHIP_UNVERIFIED", "MAGNITUDE_EXCEEDS_BOUND", "AMBIGUOUS_SUBJECT"}},
			},
			required: []string{"reason"},
		},
	},
	"POLICY_EVALUATED": {
		{def: "PolicyEvaluatedPayload",
			members: map[string]shape{
				"policy_id":      {kind: "string", pats: []string{`^[a-z][a-z0-9]*(\.[a-z][a-z0-9_]*)+$`}},
				"policy_version": {kind: "string", pats: []string{`^[a-z][a-z0-9_]*(\.[a-z][a-z0-9_]*)*@[0-9]+\.[0-9]+(\.[0-9]+)?$`}},
				"reason_codes":   reasonCodes,
				"rule_ids":       {kind: "array", minItems: 1, unique: true, items: &shape{kind: "string", pats: []string{`^[a-z][a-z0-9]*(\.[a-z][a-z0-9_]*)+$`}}},
			},
			required: []string{"policy_id", "policy_version", "rule_ids"},
		},
	},
	"SLA_EVALUATED": {
		{def: "SlaEvaluatedPayload",
			members: map[string]shape{
				"clock_id":    {kind: "string", pats: []string{`^[a-z][a-z0-9]*(\.[a-z][a-z0-9_]*)+$`}},
				"deadline_at": {kind: "integer", hi: 9007199254740991, hasHi: true},
				"elapsed":     {kind: "integer", hi: 9007199254740991, hasHi: true},
				"label":       {kind: "string", enum: []string{"SYNTHETIC", "VALIDATED"}},
				"phase":       {kind: "string", enum: []string{"NOT_STARTED", "RUNNING", "AT_RISK", "BREACHED"}},
				"remaining":   {kind: "integer", hi: 9007199254740991, hasHi: true},
				"started_at":  {kind: "integer", hi: 9007199254740991, hasHi: true},
			},
			required: []string{"clock_id", "elapsed", "label", "phase"},
			cond:     &conditional{when: "phase", value: "NOT_STARTED", members: []string{"deadline_at", "remaining", "started_at"}, unless: true, zero: "elapsed"},
		},
	},
	"POLICY_NO_RULE_MATCHED": {
		{def: "PolicyNoRuleMatchedPayload",
			members: map[string]shape{
				"policy_id":      {kind: "string", pats: []string{`^[a-z][a-z0-9]*(\.[a-z][a-z0-9_]*)+$`}},
				"policy_version": {kind: "string", pats: []string{`^[a-z][a-z0-9_]*(\.[a-z][a-z0-9_]*)*@[0-9]+\.[0-9]+(\.[0-9]+)?$`}},
			},
			required: []string{"policy_id", "policy_version"},
		},
	},
	"HANDOFF_OPENED": {
		{def: "HandoffOpenedPayload",
			members:  map[string]shape{"handoff_ref": {kind: "string", pats: []string{`^hof_[0-9A-Za-z]{2,32}$`}}},
			required: []string{"handoff_ref"},
		},
	},
	"SIGNING_OUTAGE_RECOVERED": {
		{def: "SigningOutageRecoveredPayload",
			members: map[string]shape{
				"outage_id":  {kind: "string", pats: []string{`^sgo_[0-7][0-9A-HJKMNP-TV-Z]{25}$`}},
				"started_at": {kind: "string", pats: []string{`^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}(\.[0-9]{1,9})?Z$`}},
				"ended_at":   {kind: "string", pats: []string{`^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}(\.[0-9]{1,9})?Z$`}},
				"refused": {kind: "object", members: map[string]shape{
					"GRANT_ISSUANCE": {kind: "integer", lo: 1}, "DECISION_RECORD_SIGNING": {kind: "integer", lo: 1}, "RECEIPT_SIGNING": {kind: "integer", lo: 1}, "RECORD_APPEND_SIGNING": {kind: "integer", lo: 1},
				}},
			},
			required: []string{"ended_at", "outage_id", "refused", "started_at"},
		},
	},
	"DECISION_MADE": {
		{def: "DecisionMadePayload",
			members: map[string]shape{
				"clarification_id":          {kind: "string", pats: []string{`^clr_[0-9A-Za-z]{2,32}$`}},
				"confirmation_binding_hash": {kind: "string", pats: []string{`^sha256:[0-9a-f]{64}$`}},
				"confirmation_event_id":     {kind: "string", pats: []string{`^cfe_[0-9A-Za-z]{2,32}$`}},
				"confirmation_request_id":   {kind: "string", pats: []string{`^cfr_[0-9A-Za-z]{2,32}$`}},
				"decision_id":               {kind: "string", pats: []string{`^dec_[0-9A-Za-z]{2,32}$`}},
				"decision_outcome":          {kind: "string", enum: []string{"ALLOW", "CLARIFY", "CONFIRM", "WAIT", "ESCALATE", "REJECT", "UNKNOWN"}},
				"disposition_decision_id":   {kind: "string", pats: []string{`^dec_[0-9A-Za-z]{2,32}$`}},
				"mode":                      {kind: "string", enum: []string{"OFF", "SHADOW", "ASSISTED", "GOVERNED"}},
				"policy_id":                 {kind: "string", pats: []string{`^[a-z][a-z0-9]*(\.[a-z][a-z0-9_]*)+$`}},
				"policy_version":            {kind: "string", pats: []string{`^[a-z][a-z0-9_]*(\.[a-z][a-z0-9_]*)*@[0-9]+\.[0-9]+(\.[0-9]+)?$`}},
				"reason_codes":              reasonCodesOrNone,
				"sig_key_id":                {kind: "string", pats: []string{`^trust\.ed25519\.[1-9][0-9]{0,5}$`}, text: textKeyID},
				"write_needed":              {kind: "boolean"},
			},
			required: []string{"decision_id", "decision_outcome"},
		},
	},
	"TRUST_REFUSED": {
		trustRefusedNoIntent, trustRefusedSummary,
		{def: "TrustRefusedPayload",
			members: map[string]shape{
				"decision_id":  {kind: "string", pats: []string{`^dec_[0-9A-Za-z]{2,32}$`}},
				"reason_codes": refusalReasonCodes,
			},
			required: []string{"decision_id", "reason_codes"},
		},
	},
	"TRIPWIRE_FIRED": {
		{def: "TripwireFiredPayload",
			members: map[string]shape{
				"principal_ref": {kind: "string", pats: []string{`^usr_[0-9A-Za-z]{2,32}$`}},
				"rule_id":       {kind: "string", pats: []string{`^[a-z][a-z0-9_]*(\.[a-z][a-z0-9_]*)+$`}, maxLen: 80},
				"rules_hash":    {kind: "string", pats: []string{`^sha256:[0-9a-f]{64}$`}},
				"scope_kind":    {kind: "string", enum: []string{"CAPABILITY", "PRINCIPAL"}},
				"scope_ref":     {kind: "string", pats: []string{`^([a-z][a-z0-9_]*(\.[a-z][a-z0-9_]*)+|usr_[0-9A-Za-z]{2,32})$`}, maxLen: 80},
				"signal":        {kind: "string", enum: []string{"STALE_VERSION_REJECTIONS"}},
			},
			required: []string{"rule_id", "rules_hash", "scope_kind", "scope_ref", "signal"},
			cond:     &conditional{when: "scope_kind", value: "PRINCIPAL", members: []string{"principal_ref"}},
		},
	},
	"VERDICT": {
		{def: "VerdictServedPayload",
			members: map[string]shape{
				"reason": {kind: "string", enum: []string{"PREDICATE_TRUE", "VERIFIED_ABSENT", "PREDICATE_FALSE", "POSTCONDITION_UNVERIFIED", "PENDING_CONDITION", "READS_EXHAUSTED", "INCOMPLETE_READ", "MALFORMED_READ", "READ_REFUSED", "INCONSISTENT_EVIDENCE", "PREDICATE_UNKNOWN", "NOT_QUERYABLE_BY_KEY", "RECEIPT_UNVERIFIABLE", "WATCH_UNUSABLE"}},
				"verdict": {kind: "object", members: map[string]shape{
					"evidence_reads":   {kind: "array", unique: true, items: &shape{kind: "string", pats: []string{`^evr_[0-9A-Za-z]{2,32}$`}}},
					"predicate_result": {kind: "boolean", nullable: true},
					"receipt_id":       {kind: "string", pats: []string{`^rcp_[0-9A-Za-z]{2,32}$`}},
					"verdict":          {kind: "string", enum: []string{"ACHIEVED", "NOT_ACHIEVED", "PARTIALLY_ACHIEVED", "PENDING_EXTERNAL", "UNKNOWN", "COMPENSATED"}},
					"verdict_id":       {kind: "string", pats: []string{`^ver_[0-9A-Za-z]{2,32}$`}},
					"verified_at":      {kind: "string", pats: []string{`^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}(\.[0-9]{1,9})?Z$`}},
				}, required: []string{"evidence_reads", "predicate_result", "receipt_id", "verdict", "verdict_id", "verified_at"}},
				"verification_id": {kind: "string", pats: []string{`^[a-z]{2,6}_[0-9A-Za-z]{2,32}$`}},
			},
			required: []string{"reason", "verdict", "verification_id"},
		},
	},
	"VERIFICATION_READ": {
		{def: "EffectFindingPayload",
			when: "finding_answer",
			members: map[string]shape{
				"as_of":                     {kind: "string", pats: []string{`^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}(\.[0-9]{1,9})?Z$`}},
				"capability":                {kind: "string", pats: []string{`^[a-z][a-z0-9]*(\.[a-z][a-z0-9_]*)+$`}},
				"finding_answer":            {kind: "string", enum: []string{"FOUND", "ABSENT_AUTHORITATIVE", "NOT_YET_KNOWN"}},
				"in_flight_horizon_seconds": {kind: "integer"},
				"predicate_result":          {kind: "string", enum: []string{"ACHIEVED", "NOT_ACHIEVED", "PARTIALLY_ACHIEVED", "PENDING_EXTERNAL", "UNKNOWN", "COMPENSATED"}},
				"target_ref":                {kind: "string", pats: []string{`^[a-z][a-z0-9]*\.[a-z][a-z0-9_]*:[A-Za-z0-9_.-]{1,64}$`}},
			},
			required: []string{"as_of", "capability", "finding_answer", "in_flight_horizon_seconds", "target_ref"},
		},
		{def: "VerificationReadTargetServedPayload",
			members: map[string]shape{
				"attempt":    {kind: "integer", lo: 1, hi: maxSafeInt, hasHi: true},
				"page":       {kind: "integer", lo: 1, hi: maxSafeInt, hasHi: true},
				"read_at":    {kind: "string", pats: []string{`^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}(\.[0-9]{1,9})?Z$`}},
				"receipt_id": {kind: "string", pats: []string{`^rcp_[0-9A-Za-z]{2,32}$`}},
				"status":     {kind: "string", enum: []string{"OK", "UNAVAILABLE", "MALFORMED", "REFUSED", "INCOMPLETE"}},
				"verdict_id": {kind: "string", pats: []string{`^ver_[0-9A-Za-z]{2,32}$`}},
			},
			required: []string{"attempt", "page", "read_at", "receipt_id", "status", "verdict_id"},
		},
	},
	"WATCH_CREATED": {
		{def: "WatchCreatedServedPayload",
			members: map[string]shape{
				"deadline_at":   {kind: "string", pats: []string{`^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}(\.[0-9]{1,9})?Z$`}},
				"next_check_at": {kind: "string", pats: []string{`^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}(\.[0-9]{1,9})?Z$`}},
				"verdict_id":    {kind: "string", pats: []string{`^ver_[0-9A-Za-z]{2,32}$`}},
				"watch_id":      {kind: "string", pats: []string{`^wat_[0-9A-Za-z]{2,32}$`}},
			},
			required: []string{"deadline_at", "next_check_at", "verdict_id", "watch_id"},
		},
	},
	"WORK_ORDER_ISSUED": {
		{def: "WorkOrderIssuedPayload",
			members: map[string]shape{
				"capability_id": {kind: "string", pats: []string{`^[a-z][a-z0-9]*(\.[a-z][a-z0-9_]*)+$`}},
				"connector_id":  {kind: "string", pats: []string{`^[a-z][a-z0-9_-]{1,63}$`}},
				"grant_id":      {kind: "string", pats: []string{`^grt_[0-9A-Za-z]{2,32}$`}},
				"slot_epoch":    {kind: "integer", lo: 1, hi: maxSafeInt, hasHi: true},
				"slot_key":      {kind: "string", pats: []string{`^[A-Za-z0-9_.:|-]{1,200}$`}},
				"tier":          {kind: "string", enum: []string{"C"}},
			},
			required: []string{"capability_id", "connector_id", "grant_id", "slot_epoch", "slot_key", "tier"},
		},
	},
}
