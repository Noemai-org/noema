package explanation

import "context"

// The refusal that states no fact (OUT-04, A2157; REQ-EXP-003, REQ-AUD-001, INV-13). When the decision is a REJECT, nothing was read for it and its template has no slot, the event names the template
// and the decision and makes no claim. Every other text without a fact keeps its claim with no fact status, which stays counted as an unsupported statement. The words a person gets are the same.

// UnreadRefusal is the optional face of a FactsSource that says, from the stored rows, that the decision is a REJECT for which no evidence was read. False means that this is not shown, never that
// evidence was read. It is asked of the source and is no argument of any caller. A source without it shows nothing.
type UnreadRefusal interface {
	RefusedUnread(ctx context.Context, s Subject, decisionID string) (bool, error)
}

// KeptReadsUnknown is the code of a text that kept its claim because the source failed to say whether anything was read. It goes to the log, never to a person.
const KeptReadsUnknown = "READS_NOT_KNOWN"

// refusalOf is the decision a rendered text may name in place of a claim: the text has no slot and no advice, and the source shows that the decision is an unread refusal. Anything else, a source that
// cannot say and one that fails included, is "": the claim stays. kept is the code of a failure.
func (e *Explainer) refusalOf(ctx context.Context, s Subject, decisionID string, r Rendered, advice *AdviceText) (id, kept string) {
	src, ok := e.c.Facts.(UnreadRefusal)
	if !ok || len(r.FactIDs) != 0 || advice != nil {
		return "", ""
	}
	unread, err := src.RefusedUnread(ctx, s, decisionID)
	switch {
	case err != nil:
		return "", KeptReadsUnknown
	case !unread:
		return "", ""
	}
	return decisionID, ""
}
