package epochport

import (
	"github.com/Noemai-org/noema/services/core/evidence/portread"
	"github.com/Noemai-org/noema/services/core/platform/packdoc"
)

// ForPack is the setup of one pack (EXE-18, A1858): the shared case-list reader, set to the statuses that pack declares terminal. A pack with no handoff keeps the shared setup, so its epochs are
// what they were, and no setup stays none. A pack that declares a handoff over a case list that cannot take its statuses is refused, never read by another pack's words.
func ForPack(s *Setup, pack []byte) (*Setup, error) {
	if s == nil {
		return nil, nil
	}
	handoff, err := packdoc.HandoffOf(pack)
	if err != nil {
		return nil, err
	}
	if handoff == nil {
		return s, nil
	}
	reader, ok := s.Cases.(*portread.Reader)
	if !ok || reader == nil {
		return nil, ErrRefused
	}
	mine := *s
	mine.Cases = reader.WithTerminalStatuses(handoff.TerminalStatuses)
	return &mine, nil
}
