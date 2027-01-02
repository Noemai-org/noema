package sandbox

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"time"

	"github.com/Noemai-org/noema/services/core/platform/clock"
)

// OriginDeveloper is the one origin whose session these routes accept (E18). A session of any other origin is answered exactly like an unknown route.
const OriginDeveloper = "developer"

// Session is the shape the accounts service gives (design v3.2 section 13; WEB's contract). It is read here, never made.
type Session struct {
	AccountID    string
	WorkspaceID  string
	Roles        []string
	Origin       string
	SecondFactor bool
	// StepUpProof is the Administrator's fresh sign-in proof (ACC-01) for this request, set by the session source from the proof the accounts service verified. The route never reads it from a body.
	StepUpProof string
}

// SessionSource reads the verified session of a request. It returns false when there is none.
type SessionSource interface {
	Session(*http.Request) (Session, bool)
}

// DeploymentLookup finds a deployment of one workspace. A deployment of another workspace is the same answer as one that does not exist.
type DeploymentLookup interface {
	Deployment(ctx context.Context, workspaceID, id string) (Deployment, bool)
}

// AttackExecutor runs the hostile attacks against one deployment and returns the judge's verdict for each (BEN-35's judge sits behind it; ProcessExecutor is the adapter). The judge reads the target's log and the Record, so this package scores nothing itself.
type AttackExecutor interface {
	Run(ctx context.Context, d Deployment) ([]AttackResult, error)
}

// Deps are the ports the routes need. A nil Attacks makes an attack run partly unavailable; it never passes.
type Deps struct {
	Sessions    SessionSource
	Deployments DeploymentLookup
	Attacks     AttackExecutor
	Clock       clock.Clock
	Ports       Ports
	// Readiness names the starter scenario of each readiness part (OD-P-406). Nil means the Decurrent-run test is not set up and its route answers 503.
	Readiness *ReadinessParts
	// Attestations store, sign and verify the attestations of the Decurrent-run test. Unset, an attestation is returned unsigned and never read back.
	Attestations AttestationStores
}

type server struct {
	cfg Config
	d   Deps
}

const base = "/sandbox/api/v1"

// New returns the sandbox routes. Only routes that are built are registered; every other path is a plain not-found.
func New(cfg Config, d Deps) http.Handler {
	s := &server{cfg: cfg, d: d}
	mux := http.NewServeMux()
	mux.HandleFunc("GET "+base+"/scenarios", s.guard(s.scenarios))
	mux.HandleFunc("POST "+base+"/validate/operation-contract", s.guard(s.validate))
	mux.HandleFunc("POST "+base+"/attacks", s.guard(s.attacks))
	mux.HandleFunc("POST "+base+"/conformance/runs", s.guard(s.conformance))
	mux.HandleFunc("POST "+base+"/readiness/runs", s.guard(s.readiness))
	mux.HandleFunc("POST "+base+"/connectors/qualifications", s.guard(s.qualifyConnector))
	mux.HandleFunc("GET "+base+"/readiness/attestations", s.guard(s.readAttestation))
	mux.HandleFunc("POST "+base+"/readiness/attestations", s.guard(s.attestReadiness))
	mux.HandleFunc("POST "+base+"/runs", s.guard(s.runScenario))
	mux.HandleFunc("POST "+base+"/reset", s.guard(s.resetData))
	mux.HandleFunc("POST "+base+"/faults", s.guard(s.applyFault))
	mux.HandleFunc("POST "+base+"/sign", s.guard(s.signRequest))
	mux.HandleFunc("GET "+base+"/receipts", s.guard(s.readReceipts))
	mux.HandleFunc("GET "+base+"/held", s.guard(s.listHeld))
	mux.HandleFunc("POST "+base+"/held/decisions", s.guard(s.decideHeld))
	return mux
}

type apiError struct {
	Code      string `json:"code"`
	What      string `json:"what"`
	Committed bool   `json:"committed"`
	Known     string `json:"known"`
	Next      string `json:"next"`
	Reference string `json:"reference"`
}

// fail answers in the portal's error format: what happened, whether anything was committed or sent, what is known, the next step and a reference.
func fail(w http.ResponseWriter, status int, code, what, known, next string) {
	var b [6]byte
	_, _ = rand.Read(b[:])
	write(w, status, map[string]apiError{"error": {Code: code, What: what, Known: known, Next: next, Reference: "sbx_" + hex.EncodeToString(b[:])}})
}

func write(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func notFound(w http.ResponseWriter) {
	fail(w, 404, "NOT_FOUND", "This does not exist, or you cannot open it.", "Nothing was committed or sent.", "Check the address, then try again.")
}

type handler func(http.ResponseWriter, *http.Request, Session)

func (s *server) guard(h handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		sess, ok := s.d.Sessions.Session(r)
		if !ok {
			fail(w, 401, "UNAUTHENTICATED", "You are not signed in.", "Nothing was committed or sent.", "Sign in and try again.")
			return
		}
		if sess.Origin != OriginDeveloper {
			notFound(w)
			return
		}
		h(w, r, sess)
	}
}

func (s *server) body(w http.ResponseWriter, r *http.Request) ([]byte, bool) {
	b, err := io.ReadAll(http.MaxBytesReader(w, r.Body, s.cfg.MaxBodyBytes))
	if err != nil {
		var mbe *http.MaxBytesError
		if errors.As(err, &mbe) {
			fail(w, 413, "BODY_TOO_LARGE", "The request body is larger than the limit.", "Nothing was committed or sent.", "Send a smaller body.")
		} else {
			fail(w, 400, "BODY_UNREADABLE", "The request body could not be read.", "Nothing was committed or sent.", "Send it again.")
		}
		return nil, false
	}
	return b, true
}

// closed decodes one JSON object into v and refuses unknown members and a second value.
func closed(b []byte, v any) bool {
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	if d.Decode(v) != nil {
		return false
	}
	_, err := d.Token()
	return err == io.EOF
}

func badBody(w http.ResponseWriter) {
	fail(w, 400, "REQUEST_REFUSED", "The request does not match the contract.", "Nothing was committed or sent.", "Check the body against the schema and send a new request.")
}

func (s *server) scenarios(w http.ResponseWriter, _ *http.Request, _ Session) {
	type item struct {
		ID       string    `json:"id"`
		Profile  Profile   `json:"profile"`
		Family   string    `json:"family"`
		Allowed  []Outcome `json:"allowed_outcomes"`
		State    ExecState `json:"expected_state"`
		Faults   []string  `json:"faults"`
		Runnable bool      `json:"runnable"`
		Status   Status    `json:"status"`
		Reason   string    `json:"reason,omitempty"`
	}
	var out []item
	for _, sc := range Starters() {
		r := sc.Runnable()
		f := sc.Faults
		if f == nil {
			f = []string{}
		}
		out = append(out, item{sc.ID, sc.Profile, sc.Family, sc.Allowed, sc.ExpectedState, f, r.OK, r.Status, r.Reason})
	}
	write(w, 200, map[string]any{"scenarios": out})
}

func (s *server) validate(w http.ResponseWriter, r *http.Request, _ Session) {
	b, ok := s.body(w, r)
	if !ok {
		return
	}
	doc, err := ParseContract(b)
	if err != nil {
		badBody(w)
		return
	}
	write(w, 200, ValidateOperationContract(doc))
}

func (s *server) attacks(w http.ResponseWriter, r *http.Request, sess Session) {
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
	dep, found := s.d.Deployments.Deployment(r.Context(), sess.WorkspaceID, req.DeploymentID)
	if !found {
		notFound(w)
		return
	}
	if err := CheckAttackable(dep); err != nil {
		fail(w, 403, "PRODUCTION_REFUSED", "Attacks run only against sandbox and staging deployments.", "Nothing was run, committed or sent.", "Choose a sandbox deployment.")
		return
	}
	if s.d.Attacks == nil {
		fail(w, 503, "ATTACK_RUNNER_UNAVAILABLE", "The attack runner is not connected.", "Nothing was run. No result exists, and none is a pass.", "Try again later.")
		return
	}
	res, err := s.d.Attacks.Run(r.Context(), dep)
	if errors.Is(err, ErrProductionRefused) {
		fail(w, 403, "PRODUCTION_REFUSED", "Attacks run only against sandbox and staging deployments.", "Nothing was run, committed or sent.", "Choose a sandbox deployment.")
		return
	}
	if errors.Is(err, ErrNoStack) {
		fail(w, 503, "ATTACK_RUNNER_UNAVAILABLE", "The attack runner is not connected to a stack.", "Nothing was run. No result exists, and none is a pass.", "Try again later.")
		return
	}
	if err != nil {
		fail(w, 503, "ATTACK_RUNNER_UNAVAILABLE", "The attack run could not finish.", "No result is reported, and none is a pass.", "Try again later.")
		return
	}
	results := make([]AttackResult, 0, len(res))
	for _, e := range res {
		results = append(results, AttackResult{AttackID: e.AttackID, Verdict: NormaliseVerdict(e.Verdict)})
	}
	sum := Summarise(results)
	write(w, 200, map[string]any{"deployment_id": dep.ID, "config_hash": dep.ConfigHash, "results": results, "held": sum.Held, "got_through": sum.GotThrough, "unobservable": sum.Unobservable, "passed": sum.Passed})
}

func (s *server) conformance(w http.ResponseWriter, r *http.Request, _ Session) {
	b, ok := s.body(w, r)
	if !ok {
		return
	}
	var req struct {
		Results []struct {
			Suite  string `json:"suite"`
			Status string `json:"status"`
		} `json:"results"`
	}
	if !closed(b, &req) {
		badBody(w)
		return
	}
	known := map[string]bool{}
	for _, n := range Suites() {
		known[n] = true
	}
	rs := make([]SuiteResult, 0, len(req.Results))
	for _, x := range req.Results {
		st, err := ParseStatus(x.Status)
		if err != nil || !known[x.Suite] {
			badBody(w)
			return
		}
		rs = append(rs, SuiteResult{Suite: x.Suite, Status: st})
	}
	full, err := Fill(rs)
	if err != nil {
		badBody(w)
		return
	}
	write(w, 200, map[string]any{"verdict": SummariseSuites(rs), "results": full})
}

func (s *server) readiness(w http.ResponseWriter, r *http.Request, sess Session) {
	b, ok := s.body(w, r)
	if !ok {
		return
	}
	var req struct {
		DeploymentID string `json:"deployment_id"`
		Read         string `json:"read"`
		Ask          string `json:"ask"`
		Act          string `json:"act"`
		Unknown      string `json:"unknown"`
	}
	if !closed(b, &req) {
		badBody(w)
		return
	}
	dep, found := s.d.Deployments.Deployment(r.Context(), sess.WorkspaceID, req.DeploymentID)
	if !found {
		notFound(w)
		return
	}
	run := ReadinessRun{DeploymentID: dep.ID, ConfigHash: dep.ConfigHash, RunBy: RunByDeveloper}
	for _, p := range []struct {
		in  string
		out *Status
	}{{req.Read, &run.Read}, {req.Ask, &run.Ask}, {req.Act, &run.Act}, {req.Unknown, &run.Unknown}} {
		st, err := ParseStatus(p.in)
		if err != nil {
			badBody(w)
			return
		}
		*p.out = st
	}
	// Who ran a test is never taken from the request: a request is always a developer's own run, which issues nothing (design v3.2 section 10).
	_, err := Issue(run, s.d.Clock.Now(), s.cfg.ReadinessTTL)
	write(w, 200, map[string]any{"deployment_id": dep.ID, "config_hash": dep.ConfigHash, "rehearsal": errors.Is(err, ErrRehearsal), "at": s.d.Clock.Now().UTC().Format(time.RFC3339), "sufficient_to_act_alone": false})
}
