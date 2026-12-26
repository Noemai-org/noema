package epochport

import (
	"github.com/Noemai-org/noema/services/core/evidence/portread"
	"github.com/Noemai-org/noema/services/core/platform/packdoc"
)

// ForPack is the setup of one pack (EXE-18, A1858, A2035): the shared case-list reader, set to the statuses that pack declares finished for the system the case list is read from (s.Source). A pack
// that declares none for it (no handoff, a destination with no status, another system) keeps the shared setup, so its epochs are what they were, and no setup stays none. A pack whose words apply to
// a case list that cannot take them is refused, never read by another pack's words.
func ForPack(s *Setup, pack []byte) (*Setup, error) {
	if s == nil {
		return nil, nil
	}
	finished, err := packdoc.FinishedOf(pack, s.Source)
	if err != nil {
		return nil, err
	}
	if finished.Declared() == nil {
		return s, nil
	}
	reader, ok := s.Cases.(*portread.ListReader)
	if !ok || reader == nil {
		return nil, ErrRefused
	}
	mine := *s
	mine.Cases = reader.WithTerminalStatuses(finished.Declared())
	return &mine, nil
}
