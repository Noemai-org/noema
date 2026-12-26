package intake

import (
	"context"
	"slices"
)

// askedCapabilities is the part of ids that T11 asks the policy about (A363, A511): in a first evaluation of a write, the capabilities a plan may use now and the intent's own. A step that needs
// what an earlier step will make, such as the reference of a case nobody has created, is decided in its own evaluation after that step is verified: a rule over a fact that does not exist yet has
// no answer. T14 plans from the same set (firstCapabilities, read once), so no step is planned that the policy was not asked about (INV-03). A continuation, a read, and a service that cannot say
// what runs ask about all of ids, as before. An error is an error: nobody guesses what can run (INV-16).
func (e *evaluation) askedCapabilities(ctx context.Context, ids []string) ([]string, error) {
	if e.step != nil || !e.late.needsWrite || e.svc.Runnable == nil {
		return ids, nil
	}
	if _, err := e.firstCapabilities(ctx); err != nil {
		return nil, err
	}
	own := ""
	if e.capability != nil {
		own = e.capability.ID
	}
	asked := slices.DeleteFunc(slices.Clone(ids), func(id string) bool { return id != own && !slices.Contains(e.first, id) })
	if len(asked) == 0 {
		return []string{own}, nil // nothing can run and the intent names no capability: the intent's node is judged, as for an empty set
	}
	return asked, nil
}
