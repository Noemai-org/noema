package main

import (
	"github.com/Noemai-org/noema/services/core/trust/intakeadapters"
	"github.com/Noemai-org/noema/services/core/trust/reconcile/mapping"

	trustport "github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trust"
)

// factSentinels is the rest of the closed list of recordSentinels: the errors the Record's facts and its mapping of the request can give (the trust port's and the intake adapters'), each by a fixed word.
// The words are the only text of the error that is logged (A1310).
var factSentinels = []struct {
	name string
	err  error
}{
	{"MAPPING_NO_TARGET_VERSION", mapping.ErrNoTargetVersion}, {"MAPPING_INCOMPLETE", mapping.ErrIncomplete}, {"MAPPING_BAD_TOKEN", mapping.ErrBadToken},
	{"BAD_ANSWER", trustport.ErrBadAnswer},
	{"STEP_VERSION_TARGET_REF", trustport.ErrStepTargetRef}, {"STEP_VERSION_ITEM_COUNT", trustport.ErrStepItemCount}, {"STEP_VERSION_ITEM_NOT_KNOWN", trustport.ErrStepItemNotKnown}, {"STEP_VERSION_CONTEXT", trustport.ErrStepContext},
	{"STEP_VERSION_SNAPSHOT", trustport.ErrStepSnapshot}, {"STEP_VERSION_PAYLOAD", trustport.ErrStepPayload}, {"STEP_VERSION_TOKEN", trustport.ErrStepToken}, {"STEP_VERSION", trustport.ErrStepVersion}, {"STEP_PERMISSION", trustport.ErrStepPermission}, {"PLAN_GRAPH_INVALID", trustport.ErrPlanGraphInvalid},
	{"NO_WRITE_ANSWER", trustport.ErrNoWriteAnswer}, {"WRITE_UNEVALUABLE", trustport.ErrWriteUnevaluable}, {"NO_DISPOSITION", trustport.ErrNoDisposition}, {"INTENT_REF", trustport.ErrIntentRef},
	{"STORE", trustport.ErrStore}, {"STORED_INTENT", trustport.ErrStoredIntent}, {"PACK_DATA", trustport.ErrPackData}, {"NO_POOL", trustport.ErrNoPool}, {"TRUSTPORT_NO_TENANT", trustport.ErrNoTenant},
	{"NO_RECORD", trustport.ErrNoRecord}, {"PROFILE_NOT_FOUND", trustport.ErrProfileNotFound}, {"SNAPSHOT_NOT_FOUND", trustport.ErrSnapshotNotFound}, {"SNAPSHOT_NOT_INTACT", trustport.ErrSnapshotNotIntact},
	{"SNAPSHOT_INTENT", trustport.ErrSnapshotIntent}, {"SNAPSHOT_STORE", trustport.ErrSnapshotStore}, {"SOURCE_RULES", trustport.ErrSourceRules}, {"PLAN_INPUTS", ErrPlanInputs},
	{"INTENT_SOURCE", ErrIntentSource}, {"GOVERNED_GATE", ErrGovernedGate}, {"OUTCOME_BINDING", ErrOutcomeBinding},
	{"ADAPTER_PACK", intakeadapters.ErrPack}, {"ADAPTER_CONFIG", intakeadapters.ErrConfig}, {"ADAPTER_QUERY", intakeadapters.ErrQuery}, {"ADAPTER_NO_DOCUMENT", intakeadapters.ErrNoDocument},
	{"ADAPTER_PUBLICATIONS", intakeadapters.ErrPublications}, {"ADAPTER_DRIFT", intakeadapters.ErrDrift}, {"ADAPTER_FACTS", intakeadapters.ErrFacts}, {"ADAPTER_ANCHOR", intakeadapters.ErrAnchor},
	{"ADAPTER_RULE", intakeadapters.ErrRule},
}
