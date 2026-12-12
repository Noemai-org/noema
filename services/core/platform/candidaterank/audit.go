package candidaterank

import "strconv"

// AuditPayload is the payload of the CANDIDATES_RESOLVED Record event (PERD 32.2; REQ-AMB-002: "IDs and scores, masked"; REQ-AMB-003: "Scores and feature values recorded"). It is a
// typed value so that nothing but the keys below can reach the Record from the ranker: identifiers, scores in basis points and the ranking's own result. It has no name, no amount, no
// time, no account digit and no direction of a candidate (AGENT-13, A676), and every number in it is an integer, as PERD 32.1 requires of a payload; a score is whole basis points
// (floor division, A560), so it is exact. Two resolutions that are equal give equal bytes (INV-21).
//
// The ranker writes nothing: it makes this value, and the caller that appends the event (the Record's appender, as the identity the Architect names) marshals it.
type AuditPayload struct {
	State          string   `json:"state"`
	WhyNot         []string `json:"why_not"`
	CandidateCount int      `json:"candidate_count"`
	AboveFloor     int      `json:"above_floor"`
	TopBP          int64    `json:"top_bp"`
	SecondBP       int64    `json:"second_bp"`
	MarginBP       int64    `json:"margin_bp"`
	// ResolvedCandidateID and ResolvedTarget are named only when the ranking resolved on its own (AUTO_RESOLVED); in every other state they are left out. ResolvedTarget is the resolved
	// candidate's own opaque resource reference (A725), not its counterparty_ref (an ordinal that means nothing outside one answer) and never a name; it is left out when the candidate carried none.
	ResolvedCandidateID string           `json:"resolved_candidate_id,omitempty"`
	ResolvedTarget      string           `json:"resolved_target,omitempty"`
	Candidates          []AuditCandidate `json:"candidates"`
}

// AuditCandidate is one candidate's identifier, reported score and the feature values it was made from, all in basis points, in the ranked order.
type AuditCandidate struct {
	CandidateID string        `json:"candidate_id"`
	ScoreBP     int64         `json:"score_bp"`
	Features    AuditFeatures `json:"features"`
}

// AuditFeatures are the feature values of one candidate in basis points (10000 is a full match). It is written as one object with a member `<feature id>_bp` for each, in the pack's order.
type AuditFeatures []FeatureValue

// MarshalJSON writes the members in order. An id is a plain identifier (Config.Validate refuses any other), and any other is refused here too, so no free text reaches the Record.
func (f AuditFeatures) MarshalJSON() ([]byte, error) {
	out := []byte{'{'}
	for i, v := range f {
		if !featureID.MatchString(v.ID) {
			return nil, ErrConfig
		}
		if i > 0 {
			out = append(out, ',')
		}
		out = append(out, '"')
		out = append(out, v.ID...)
		out = append(out, `_bp":`...)
		out = strconv.AppendInt(out, v.BP, 10)
	}
	return append(out, '}'), nil
}

// AuditPayload makes the CANDIDATES_RESOLVED payload of this resolution. It is a copy: it shares no slice with the resolution, and an empty list is an empty slice, never nil, so the
// payload has no null.
func (r Resolution) AuditPayload() AuditPayload {
	p := AuditPayload{
		State:          string(r.State),
		WhyNot:         make([]string, 0, len(r.WhyNot)),
		CandidateCount: len(r.Ranked),
		AboveFloor:     r.AboveFloor,
		TopBP:          r.TopBP,
		SecondBP:       r.SecondBP,
		MarginBP:       r.MarginBP,
		Candidates:     make([]AuditCandidate, 0, len(r.Ranked)),
	}
	for _, w := range r.WhyNot {
		p.WhyNot = append(p.WhyNot, string(w))
	}
	if r.State == AutoResolved {
		p.ResolvedCandidateID = r.ResolvedID
		p.ResolvedTarget = r.ResolvedRef
	}
	for _, s := range r.Ranked {
		p.Candidates = append(p.Candidates, AuditCandidate{
			CandidateID: s.ID,
			ScoreBP:     s.ScoreBP,
			Features:    append(AuditFeatures{}, s.Features...),
		})
	}
	return p
}
