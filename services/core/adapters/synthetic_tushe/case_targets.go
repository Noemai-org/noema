package synthetic_tushe

import (
	"context"
	"errors"

	"github.com/Noemai-org/noema/services/core/adapters"
	"github.com/Noemai-org/noema/services/core/outcome/verifier"
)

// CaseTargets is Outcome's read-only view of the case system (A1047; REQ-VER-001, REQ-EXE-003; INV-04, INV-14): verifier.TargetReader over the case port. Of the port it uses only the find: it
// holds no way to write and none to read one case. Here a case becomes a generic target record and the owner queue an attribute (OUT-07, A7). It has no retry; the verifier's budget decides
// what is read again.
type CaseTargets struct {
	Cases adapters.Case
}

var _ verifier.TargetReader = CaseTargets{}

// FindRecords passes the query as asked, with no page size of its own (the adapter's default stands; AGENT-16), and returns the page with its items, its cursor and its completeness marker. A failed read is a
// *verifier.ReadError of one of its three kinds, never an empty complete page (INV-19): an unavailable target is UNAVAILABLE, a body that cannot be read is MALFORMED, and a query or a credential the target
// refuses is REFUSED. Anything that is not an adapter read failure (a cancelled context, a reset) is UNAVAILABLE.
func (r CaseTargets) FindRecords(ctx context.Context, q verifier.TargetQuery) (verifier.TargetPage, error) {
	return verifier.TargetPage{}, errors.New("synthetic_tushe: not built")
}
