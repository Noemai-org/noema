package read

import "github.com/Noemai-org/noema/services/core/internal/contracts"

// HandoffOutcome is the Decision Record outcome word of a decision that hands an action to a person (enums.v3 DecisionOutcome). It is read from the generated enum, so the word has one source and the
// counting package (console/metrics), which imports nothing of the contracts, names the outcome through this package (UI-08; A2307: the console speaks of hand-offs).
var HandoffOutcome = string(contracts.EnumsV3DecisionOutcomeESCALATE)
