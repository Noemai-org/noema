package packdoc

import (
	"errors"
	"slices"
)

// ErrStatusSystem means a pack declares finished statuses and the caller does not name the system it reads statuses from, so nobody can tell whether the words are that system's.
var ErrStatusSystem = errors.New("packdoc: the pack declares finished statuses and the system they are read from is not named")

// undeclaredFinished is the one finished status of a system no pack has declared words for: the word in use before packs could declare theirs, so the stored epochs, and the keys made from them,
// stay as they are.
const undeclaredFinished = "CLOSED"

// FinishedStatuses is the statuses of one system that mean its work is over (EXE-18; A1858, A2035, A2036). The match is exact, so another case or a trailing space is another word, and every word
// that is not listed counts as open, an empty one too. The zero value is a system no pack has declared words for.
type FinishedStatuses struct{ declared []string }

// FinishedWords declares exactly these words.
func FinishedWords(words ...string) FinishedStatuses {
	return FinishedStatuses{declared: slices.Clone(words)}
}

// Has is whether the status is a finished one.
func (f FinishedStatuses) Has(status string) bool {
	if f.declared == nil {
		return status == undeclaredFinished
	}
	return slices.Contains(f.declared, status)
}

// Declared is a copy of the pack's own words, nil when it declares none for the system.
func (f FinishedStatuses) Declared() []string { return slices.Clone(f.declared) }

// FinishedOf is the finished statuses the pack declares for the system behind an evidence source (A2035). A pack's terminal_statuses are the handoff destination's own words. A CONNECTOR
// destination is the system its DELIVER_HANDOFF capability is read back from (the descriptor's verification.source), so the words apply to that source and to no other. The console's words describe
// the console, and a destination with no status declares none: both leave every source undeclared.
func FinishedOf(raw []byte, source string) (FinishedStatuses, error) {
	h, err := HandoffOf(raw)
	if err != nil || h == nil || !h.DestinationHasStatus || !h.Connector {
		return FinishedStatuses{}, err
	}
	if source == "" {
		return FinishedStatuses{}, ErrStatusSystem
	}
	pack, err := strictV3(raw)
	if err != nil {
		return FinishedStatuses{}, err
	}
	for _, s := range h.Steps {
		if s.Archetype != deliverHandoff {
			continue
		}
		for _, c := range pack.Capabilities {
			if string(c.CapabilityId) == s.CapabilityID && string(c.Verification.Source) == source {
				return FinishedWords(h.TerminalStatuses...), nil
			}
		}
	}
	return FinishedStatuses{}, nil
}
