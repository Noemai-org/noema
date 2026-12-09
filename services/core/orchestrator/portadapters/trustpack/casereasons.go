package trustpack

// casereasons.go gives the pack's case-reason catalogue (STM-01; A916, A369; REQ-STM-001, REQ-EXE-001; INV-14, INV-16): the one source of the reason codes a case may be opened with, and so of
// the reason code in the idempotency key (PERD 27.2). The codes are read again from the verified bytes on every call; the Pack holds no copy.

// CaseReasons is the set of the codes the pack's `case_reasons` lists. A pack that lists none gives an empty set, which holds no code. A nil or zero Pack is ErrConfig and bytes that do not
// decode are ErrPack.
func (p *Pack) CaseReasons() (CaseReasonSet, error) {
	doc, err := p.document()
	if err != nil {
		return CaseReasonSet{}, err
	}
	codes := make(map[string]struct{}, len(doc.CaseReasons))
	for _, c := range doc.CaseReasons {
		codes[c] = struct{}{}
	}
	return CaseReasonSet{codes: codes}, nil
}

// CaseReasonSet is a set of case-reason codes. The zero value is empty.
type CaseReasonSet struct {
	codes map[string]struct{}
}

// Has reports whether the pack lists the code. The empty code is never listed: the pack's schema gives a code at least one character.
func (s CaseReasonSet) Has(code string) bool {
	_, ok := s.codes[code]
	return ok
}
