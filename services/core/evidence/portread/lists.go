package portread

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/Noemai-org/noema/services/core/evidence/layer"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/sourceread"
)

// ListSources are the two list sources of one subject, as the pack's descriptors give them: the records kept about the subject, and the records attached to each of those. They may name one
// source id; the resource kinds tell the two lists apart.
type ListSources struct{ Subject, Attached Source }

// ListReader reads the record lists of one subject, and the epoch that follows from them, through the generic port (EVD-07 slice 4; A461, A520, A1250, A1399; REQ-CTX-001, REQ-CTX-007;
// INV-12, INV-19, INV-21, AGENT-09). It checks every record itself: the connector's word is data. SubjectKind is the kind the source names its subject by (A1313); empty: the id alone.
type ListReader struct {
	Source          sourceread.Lister
	Sources         ListSources
	Rec             Recorder
	Clock           clock.Clock
	ReadBy          string        // TRUST, OUTCOME, RESOLUTION or EXECUTION_REVALIDATION
	ReadTimeout     time.Duration // the deadline of each read; from configuration, zero refuses every read (AGENT-16)
	MaxPayloadBytes int           // the size limit of one list payload; from configuration, zero refuses ReadLists (AGENT-16)
	DataSource      string        // with Synthetic, the label of a read that failed and so has no provenance
	Synthetic       bool
	SubjectKind     string

	terminal         []string // the statuses the pack declares terminal (NextEpoch only)
	terminalDeclared bool
}

func (r *ListReader) configured() error {
	switch {
	case r.Source == nil || r.Rec == nil || r.Clock == nil:
		return errors.New(prefix + "the reader is not configured for the lists")
	case r.ReadTimeout <= 0:
		return errors.New(prefix + "the reader needs a positive read timeout from configuration")
	case r.MaxPayloadBytes <= 0:
		return errors.New(prefix + "the reader needs a positive list size limit from configuration")
	case !readByAllowed[r.ReadBy]:
		return fmt.Errorf("%sread_by %q is not allowed", prefix, r.ReadBy)
	}
	for _, s := range []Source{r.Sources.Subject, r.Sources.Attached} {
		if err := s.check(); err != nil {
			return err
		}
	}
	return nil
}

func checkAsk(ctx context.Context, scope sourceread.Scope, ref string) error {
	if _, ok := ctx.Deadline(); !ok {
		return errors.New(prefix + "the context needs a deadline")
	}
	if err := scope.Validate(); err != nil {
		return err
	}
	switch {
	case !principalRe.MatchString(scope.PrincipalID):
		return fmt.Errorf("%sthe session's principal does not match the contract", prefix)
	case !recordRefRe.MatchString(ref):
		return fmt.Errorf("%sthe transaction reference does not match the contract", prefix)
	}
	return nil
}

func (r *ListReader) subject(ref string) string {
	if r.SubjectKind == "" {
		return ref
	}
	return r.SubjectKind + ":" + ref
}

// list makes one read under its own deadline.
func (r *ListReader) list(ctx context.Context, scope sourceread.Scope, source Source, subject string) (sourceread.List, error) {
	req := sourceread.ListRequest{Target: sourceread.Target{Source: source.ID, ResourceKind: source.ResourceKind}, SubjectRef: subject}
	if err := req.Validate(); err != nil {
		return sourceread.List{}, err
	}
	cctx, cancel := context.WithTimeout(ctx, r.ReadTimeout)
	defer cancel()
	return r.Source.List(cctx, scope, req)
}

// ReadLists is not built yet.
func (r *ListReader) ReadLists(ctx context.Context, scope sourceread.Scope, correlationID, ref string) ([]layer.Item, error) {
	return nil, errors.New(prefix + "not built")
}

// NextEpoch is not built yet.
func (r *ListReader) NextEpoch(ctx context.Context, scope sourceread.Scope, ref string) (int, error) {
	return 0, errors.New(prefix + "not built")
}

// WithTerminalStatuses returns a copy of the reader that treats exactly these statuses as terminal (EXE-18; A1858, PERD 27.2). An empty list means that none is; a pack that declares none for
// this system never gets here (epochport.ForPack, A2035).
func (r *ListReader) WithTerminalStatuses(statuses []string) *ListReader {
	c := *r
	c.terminal, c.terminalDeclared = slices.Clone(statuses), true
	return &c
}
