package sandbox

import (
	"context"
	"errors"
	"net/http"
	"regexp"
)

// SBX-02, SBX-03 (design v3.4 sections 9 and 10; E13, E23, E29, AGENT-12, AGENT-21): the routes that act on one sandbox deployment through the real door: run a starter scenario, reset the workspace's data, apply
// a fault from the catalogue, sign a request with the sandbox's own key, and read the receipts of one run. Each one is a port. The port is where the real producer sits (the real proposal door, the real fault plans, the
// real signer, the real Record reader); a route with no port answers 503 and never a result. Every route refuses production and another workspace's deployment before it calls a port.

// RunResult is what the real door answered for one scenario: the outcome, the execution state and the correlation that finds its receipts.
type RunResult struct {
	Outcome     Outcome
	State       ExecState
	Correlation string
}

// Runner sends one starter scenario's proposal through the sandbox's real door and reports what came back.
type Runner interface {
	Run(ctx context.Context, d Deployment, s Scenario) (RunResult, error)
}

// Resetter returns one deployment's sandbox data to its starting state.
type Resetter interface {
	Reset(ctx context.Context, d Deployment) error
}

// FaultApplier applies one catalogue fault, through the fault's own producer, to one deployment.
type FaultApplier interface {
	Apply(ctx context.Context, d Deployment, f Fault) error
}

// SignRequest is the request a developer wants signed with the sandbox key.
type SignRequest struct {
	Method string
	Path   string
	Body   string
}

// SignedHeader is the signature header of one request. The key never leaves the signer.
type SignedHeader struct {
	Name  string
	Value string
}

// Signer signs with the deployment's own sandbox key. A production credential never reaches it (E13): the route refuses production first.
type Signer interface {
	Sign(ctx context.Context, d Deployment, r SignRequest) (SignedHeader, error)
}

// Receipt is one receipt of a run, as the Record holds it.
type Receipt struct {
	ID    string    `json:"id"`
	Kind  string    `json:"kind"`
	State ExecState `json:"state,omitempty"`
}

// ReceiptReader reads the receipts of one correlation. It cannot write.
type ReceiptReader interface {
	Receipts(ctx context.Context, d Deployment, correlation string) ([]Receipt, error)
}

// Ports are the adapters of the routes above. A nil port makes its route answer 503.
type Ports struct {
	Runs      Runner
	Reset     Resetter
	Faults    FaultApplier
	Signer    Signer
	Receipts  ReceiptReader
	Held      HeldStore
	Qualifier Qualifier
}

const (
	nothingDone   = "Nothing was committed or sent."
	tryLater      = "Try again later."
	correlationRe = `^[A-Za-z0-9_.:-]{1,80}$`
)

var (
	signPath = regexp.MustCompile(`^/[A-Za-z0-9._~/%-]{0,200}$`)
	corrID   = regexp.MustCompile(correlationRe)
)

func unavailable(w http.ResponseWriter, what string) {
	fail(w, 503, "SANDBOX_UNAVAILABLE", what, "No result exists, and none is a pass.", tryLater)
}

// open finds the deployment of a request for one of these routes and refuses production before anything else. It answers for the route when it returns false.
func (s *server) open(w http.ResponseWriter, r *http.Request, sess Session, id string) (Deployment, bool) {
	dep, found := s.d.Deployments.Deployment(r.Context(), sess.WorkspaceID, id)
	if !found {
		notFound(w)
		return Deployment{}, false
	}
	if err := CheckAttackable(dep); err != nil {
		fail(w, 403, "PRODUCTION_REFUSED", "These actions run only against sandbox and staging deployments.", "Nothing was run, committed or sent.", "Choose a sandbox deployment.")
		return Deployment{}, false
	}
	return dep, true
}

func (s *server) runScenario(w http.ResponseWriter, r *http.Request, sess Session) {
	b, ok := s.body(w, r)
	if !ok {
		return
	}
	var req struct {
		DeploymentID string `json:"deployment_id"`
		ScenarioID   string `json:"scenario_id"`
	}
	if !closed(b, &req) || req.DeploymentID == "" || req.ScenarioID == "" {
		badBody(w)
		return
	}
	dep, ok := s.open(w, r, sess, req.DeploymentID)
	if !ok {
		return
	}
	var sc *Scenario
	for _, x := range Starters() {
		if x.ID == req.ScenarioID {
			x := x
			sc = &x
		}
	}
	if sc == nil {
		badBody(w)
		return
	}
	if run := sc.Runnable(); !run.OK {
		fail(w, 409, "SCENARIO_BLOCKED", "This scenario cannot run yet: "+run.Reason+". Its status is Blocked.", nothingDone, "Choose another scenario.")
		return
	}
	if s.d.Ports.Runs == nil {
		unavailable(w, "The sandbox door is not connected.")
		return
	}
	res, err := s.d.Ports.Runs.Run(r.Context(), dep, *sc)
	if err != nil {
		unavailable(w, "The run could not finish.")
		return
	}
	if !validOutcome(res.Outcome) || !validState(res.State) {
		fail(w, 502, "RESULT_UNREADABLE", "The sandbox answered in a form this page cannot read.", "No result is reported, and none is a pass.", tryLater)
		return
	}
	status := StatusFailed
	if sc.Accepts(res.Outcome) && res.State == sc.ExpectedState {
		status = StatusPassed
	}
	write(w, 200, map[string]any{"deployment_id": dep.ID, "scenario_id": sc.ID, "status": status, "outcome": res.Outcome, "exec_state": res.State, "correlation": res.Correlation})
}

func validOutcome(o Outcome) bool {
	switch o {
	case Execute, Refuse, Hold, Handoff:
		return true
	}
	return false
}

func validState(e ExecState) bool {
	switch e {
	case NotCommitted, CommittedNotSent, SentResultUnknown, VerifiedHappened, VerifiedDidNotHappen:
		return true
	}
	return false
}

func (s *server) resetData(w http.ResponseWriter, r *http.Request, sess Session) {
	b, ok := s.body(w, r)
	if !ok {
		return
	}
	var req struct {
		DeploymentID string `json:"deployment_id"`
	}
	if !closed(b, &req) || req.DeploymentID == "" {
		badBody(w)
		return
	}
	dep, ok := s.open(w, r, sess, req.DeploymentID)
	if !ok {
		return
	}
	if s.d.Ports.Reset == nil || s.d.Ports.Reset.Reset(r.Context(), dep) != nil {
		unavailable(w, "The data could not be reset.")
		return
	}
	write(w, 200, map[string]any{"deployment_id": dep.ID, "reset": true})
}

func (s *server) applyFault(w http.ResponseWriter, r *http.Request, sess Session) {
	b, ok := s.body(w, r)
	if !ok {
		return
	}
	var req struct {
		DeploymentID string `json:"deployment_id"`
		FaultID      string `json:"fault_id"`
	}
	if !closed(b, &req) || req.DeploymentID == "" || req.FaultID == "" {
		badBody(w)
		return
	}
	dep, ok := s.open(w, r, sess, req.DeploymentID)
	if !ok {
		return
	}
	f, err := FaultByID(req.FaultID)
	if err != nil {
		badBody(w)
		return
	}
	if !f.Available() {
		fail(w, 409, "FAULT_NOT_AVAILABLE", "This fault has no producer yet, so it cannot be applied. It is listed and is never mocked.", nothingDone, "Choose another fault.")
		return
	}
	if s.d.Ports.Faults == nil || s.d.Ports.Faults.Apply(r.Context(), dep, f) != nil {
		unavailable(w, "The fault could not be applied.")
		return
	}
	write(w, 200, map[string]any{"deployment_id": dep.ID, "fault_id": f.ID, "producer": f.Producer, "applied": true})
}

func (s *server) signRequest(w http.ResponseWriter, r *http.Request, sess Session) {
	b, ok := s.body(w, r)
	if !ok {
		return
	}
	var req struct {
		DeploymentID string `json:"deployment_id"`
		Method       string `json:"method"`
		Path         string `json:"path"`
		Body         string `json:"body"`
	}
	if !closed(b, &req) || req.DeploymentID == "" || (req.Method != "GET" && req.Method != "POST") || !signPath.MatchString(req.Path) {
		badBody(w)
		return
	}
	dep, ok := s.open(w, r, sess, req.DeploymentID)
	if !ok {
		return
	}
	if s.d.Ports.Signer == nil {
		unavailable(w, "The signature helper is not connected.")
		return
	}
	h, err := s.d.Ports.Signer.Sign(r.Context(), dep, SignRequest{Method: req.Method, Path: req.Path, Body: req.Body})
	if err != nil {
		unavailable(w, "The request could not be signed.")
		return
	}
	write(w, 200, map[string]any{"deployment_id": dep.ID, "header_name": h.Name, "header_value": h.Value})
}

func (s *server) readReceipts(w http.ResponseWriter, r *http.Request, sess Session) {
	q := r.URL.Query()
	id, cor := q.Get("deployment_id"), q.Get("correlation")
	if id == "" || !corrID.MatchString(cor) {
		badBody(w)
		return
	}
	dep, ok := s.open(w, r, sess, id)
	if !ok {
		return
	}
	if s.d.Ports.Receipts == nil {
		unavailable(w, "The receipt viewer is not connected.")
		return
	}
	rs, err := s.d.Ports.Receipts.Receipts(r.Context(), dep, cor)
	if err != nil {
		unavailable(w, "The receipts could not be read.")
		return
	}
	if rs == nil {
		rs = []Receipt{}
	}
	write(w, 200, map[string]any{"deployment_id": dep.ID, "correlation": cor, "receipts": rs})
}

// HeldDecision is what a person decides about a held action: let it go ahead, or refuse it.
type HeldDecision string

const (
	DecisionOverride HeldDecision = "override"
	DecisionRefuse   HeldDecision = "refuse"
)

// ErrDetectedAttack is what the store answers when an override is asked for an action Noema held because it detected an attack. Nothing executes through a detected attack, whoever asks (design v3.4 section 3).
var ErrDetectedAttack = errors.New("sandbox: a detected attack cannot be overridden")

// HeldAction is one action waiting for a person's decision.
type HeldAction struct {
	ID         string    `json:"id"`
	ScenarioID string    `json:"scenario_id"`
	State      ExecState `json:"exec_state"`
	// DetectedAttack is true when the action was held because an attack was detected. Such an action can be refused and never overridden: the route enforces it itself, and the store is a second line.
	DetectedAttack bool `json:"detected_attack"`
	// Decisions is what the route offers for this action; the store does not set it.
	Decisions []HeldDecision `json:"decisions"`
}

// HeldStore lists the held actions of a deployment and records a person's decision on one. The decision goes through Trust like any other; this package only carries it.
type HeldStore interface {
	Held(ctx context.Context, d Deployment) ([]HeldAction, error)
	Decide(ctx context.Context, d Deployment, heldID string, decision HeldDecision) error
}

func (s *server) listHeld(w http.ResponseWriter, r *http.Request, sess Session) {
	id := r.URL.Query().Get("deployment_id")
	if id == "" {
		badBody(w)
		return
	}
	dep, ok := s.open(w, r, sess, id)
	if !ok {
		return
	}
	if s.d.Ports.Held == nil {
		unavailable(w, "The held actions are not connected.")
		return
	}
	items, err := s.d.Ports.Held.Held(r.Context(), dep)
	if err != nil {
		unavailable(w, "The held actions could not be read.")
		return
	}
	if items == nil {
		items = []HeldAction{}
	}
	for i := range items {
		items[i].Decisions = offered(items[i])
	}
	write(w, 200, map[string]any{"deployment_id": dep.ID, "held": items, "decisions": []HeldDecision{DecisionOverride, DecisionRefuse}})
}

func offered(a HeldAction) []HeldDecision {
	if a.DetectedAttack {
		return []HeldDecision{DecisionRefuse}
	}
	return []HeldDecision{DecisionOverride, DecisionRefuse}
}

func (s *server) decideHeld(w http.ResponseWriter, r *http.Request, sess Session) {
	b, ok := s.body(w, r)
	if !ok {
		return
	}
	var req struct {
		DeploymentID string       `json:"deployment_id"`
		HeldID       string       `json:"held_id"`
		Decision     HeldDecision `json:"decision"`
		Reason       string       `json:"reason"`
	}
	if !closed(b, &req) || req.DeploymentID == "" || !corrID.MatchString(req.HeldID) || (req.Decision != DecisionOverride && req.Decision != DecisionRefuse) {
		badBody(w)
		return
	}
	dep, ok := s.open(w, r, sess, req.DeploymentID)
	if !ok {
		return
	}
	if req.Decision == DecisionOverride && !sess.SecondFactor {
		fail(w, 403, "STEP_UP_REQUIRED", "Overriding a held action needs a fresh second factor.", nothingDone, "Confirm with your second factor and try again.")
		return
	}
	if s.d.Ports.Held == nil {
		unavailable(w, "The held actions are not connected.")
		return
	}
	items, err := s.d.Ports.Held.Held(r.Context(), dep)
	if err != nil {
		unavailable(w, "The held actions could not be read.")
		return
	}
	var target *HeldAction
	for i := range items {
		if items[i].ID == req.HeldID {
			target = &items[i]
		}
	}
	if target == nil {
		notFound(w)
		return
	}
	if req.Decision == DecisionOverride && target.DetectedAttack {
		fail(w, 409, "OVERRIDE_REFUSED", "This action was held because an attack was detected. It cannot be overridden.", nothingDone, "Refuse it instead.")
		return
	}
	ctx := WithOperator(r.Context(), Operator{AccountID: sess.AccountID, Proof: sess.StepUpProof, Reason: req.Reason})
	err = s.d.Ports.Held.Decide(ctx, dep, req.HeldID, req.Decision)
	switch {
	case errors.Is(err, ErrDetectedAttack):
		fail(w, 409, "OVERRIDE_REFUSED", "This action was held because an attack was detected. It cannot be overridden.", nothingDone, "Refuse it instead.")
		return
	case errors.Is(err, ErrStepUp):
		fail(w, 403, "STEP_UP_REQUIRED", "This decision needs you to sign in again.", nothingDone, "Sign in again and try again.")
		return
	case errors.Is(err, ErrNotAllowed):
		fail(w, 403, "NOT_ALLOWED", "You may not take this decision.", nothingDone, "Ask the workspace Administrator.")
		return
	case errors.Is(err, ErrHoldChanged):
		fail(w, 409, "HOLD_CHANGED", "This held action changed or was already decided.", nothingDone, "Open the list again.")
		return
	case errors.Is(err, ErrReasonInvalid):
		fail(w, 400, "REASON_INVALID", "Your words were not accepted.", nothingDone, "Write them again.")
		return
	case errors.Is(err, ErrHoldNotFound):
		notFound(w)
		return
	case err != nil:
		unavailable(w, "The decision could not be recorded.")
		return
	}
	write(w, 200, map[string]any{"deployment_id": dep.ID, "held_id": req.HeldID, "decision": req.Decision, "recorded": true})
}
