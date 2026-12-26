package explanation

import "context"

// SubjectRef is the optional face of a FactsSource that gives, from the stored rows, the resource a decision's facts are about.
type SubjectRef interface {
	SubjectOf(ctx context.Context, s Subject, decisionID string) (string, error)
}

// NotNamedUnknown is the code of a text that states facts and was recorded without the resource they are about, because the source cannot name it. It goes to the log, never to a person.
const NotNamedUnknown = "DISCLOSED_RESOURCE_NOT_KNOWN"
