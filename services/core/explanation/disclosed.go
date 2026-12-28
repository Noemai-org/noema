package explanation

import (
	"context"
	"fmt"
)

// What an explanation discloses (SoT 38.3; REQ-AUD-002, REQ-SEC-004). The facts of a decision are all about the one resource its admitted intent resolved, so an answer that states a fact discloses that
// resource and its event names it. Whether the person may see that resource is not decided here: the owner check comes before (INV-12), and the Record's name lets anyone verify it afterwards.

// SubjectRef is the optional face of a FactsSource that gives, from the stored rows, the resource a decision's facts are about.
type SubjectRef interface {
	SubjectOf(ctx context.Context, s Subject, decisionID string) (string, error)
}

// NotNamedUnknown is the code of a text that states facts and was recorded without the resource they are about, because the source cannot name it. It goes to the log, never to a person.
const NotNamedUnknown = "DISCLOSED_RESOURCE_NOT_KNOWN"

// discloses is the resource an answer that states facts is about, and "" for one that states none. A source that has no such face leaves the code of a resource that is not named. A read that fails is an
// error: an answer whose disclosure cannot be named is not told.
func (e *Explainer) discloses(ctx context.Context, s Subject, decisionID string, statesFact bool) (ref, notNamed string, err error) {
	if !statesFact {
		return "", "", nil
	}
	src, ok := e.c.Facts.(SubjectRef)
	if !ok {
		return "", NotNamedUnknown, nil
	}
	if ref, err = src.SubjectOf(ctx, s, decisionID); err != nil {
		return "", "", fmt.Errorf("explanation: the resource of the facts: %w", err)
	}
	return ref, "", nil
}
