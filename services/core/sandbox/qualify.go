package sandbox

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
)

// DPT-03 (REQ-ENV-001, REQ-API-001; INV-34, INV-37, INV-38, AGENT-21, E13): connector qualification in the sandbox. The route names a connector and one command; the job measures it with the qualification kit on the
// sandbox's target, and the tier is what was measured. Nothing a developer says about a connector, and no argument, can name or raise a tier. A qualification made here is for the sandbox only: it is not a record
// for production and nothing here signs it.

var (
	// ErrCommandNotOffered is a command the sandbox target does not offer.
	ErrCommandNotOffered = errors.New("sandbox: the sandbox target does not offer this command")
	// ErrBadQualifyArguments is a connector id or command the job refused.
	ErrBadQualifyArguments = errors.New("sandbox: the connector or command was refused")
	// ErrTargetUnreachable is a target that did not answer the kit.
	ErrTargetUnreachable = errors.New("sandbox: the sandbox target did not answer")
)

// Qualification is what the kit measured: the tier, the probes' observations and the guarantees it found missing.
type Qualification struct {
	ConnectorID, Command, Tier, QualifiedAt, ValidUntil string
	Observations                                        map[string]string
	Missing                                             []string
}

// Qualifier measures a connector on the deployment's target.
type Qualifier interface {
	Qualify(ctx context.Context, d Deployment, connectorID, command string) (Qualification, error)
}

var nameRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,79}$`)

type jobQualifier struct{ j *JobExecutor }

// Qualifiers is the Qualifier port.
func (p JobPorts) Qualifiers() Qualifier { return jobQualifier{p.J} }

func (q jobQualifier) Qualify(ctx context.Context, d Deployment, connectorID, command string) (Qualification, error) {
	a, err := q.j.Call(ctx, d, "qualify", map[string]any{"connector_id": connectorID, "command": command})
	if err != nil {
		return Qualification{}, err
	}
	c, ok1 := text(a, "connector_id")
	cmd, ok2 := text(a, "command")
	tier, ok3 := text(a, "tier")
	at, ok4 := text(a, "qualified_at")
	until, ok5 := text(a, "valid_until")
	var obs map[string]string
	var missing []string
	if !ok1 || !ok2 || !ok3 || !ok4 || !ok5 || c != connectorID || cmd != command || (tier != "A" && tier != "B" && tier != "C") ||
		json.Unmarshal(a["observations"], &obs) != nil || len(obs) == 0 || json.Unmarshal(a["missing"], &missing) != nil {
		return Qualification{}, errShape
	}
	for _, v := range obs {
		if v != "held" && v != "broken" && v != "unsupported" {
			return Qualification{}, errShape
		}
	}
	if missing == nil {
		missing = []string{}
	}
	return Qualification{ConnectorID: c, Command: cmd, Tier: tier, QualifiedAt: at, ValidUntil: until, Observations: obs, Missing: missing}, nil
}

func (s *server) qualifyConnector(w http.ResponseWriter, r *http.Request, sess Session) {
	b, ok := s.body(w, r)
	if !ok {
		return
	}
	var req struct {
		DeploymentID string `json:"deployment_id"`
		ConnectorID  string `json:"connector_id"`
		Command      string `json:"command"`
	}
	if !closed(b, &req) || req.DeploymentID == "" || !nameRe.MatchString(req.ConnectorID) || !nameRe.MatchString(req.Command) {
		badBody(w)
		return
	}
	dep, ok := s.open(w, r, sess, req.DeploymentID)
	if !ok {
		return
	}
	if s.d.Ports.Qualifier == nil {
		unavailable(w, "The connector qualification is not connected.")
		return
	}
	q, err := s.d.Ports.Qualifier.Qualify(r.Context(), dep, req.ConnectorID, req.Command)
	switch {
	case errors.Is(err, ErrCommandNotOffered):
		fail(w, 409, "COMMAND_NOT_OFFERED", "The sandbox target does not offer this command.", nothingDone, "Use a command the sandbox target offers.")
		return
	case err != nil:
		unavailable(w, "The connector could not be measured.")
		return
	}
	write(w, 200, map[string]any{"deployment_id": dep.ID, "connector_id": q.ConnectorID, "command": q.Command, "tier": q.Tier, "measured": true, "sandbox_only": true,
		"qualified_at": q.QualifiedAt, "valid_until": q.ValidUntil, "observations": q.Observations, "missing": q.Missing})
}
