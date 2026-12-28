# Session 2026-12-07 13:35 WAT · STM-01 (A984: the plan source fills the governed-write flag)

## Session summary
- What changed (PR links): the plan source (`cmd/core/compose_plansource.go`) fills `controller.PlanStep.GovernedWrite` from the capability descriptor v3's `governed_write` (`planStepFacts.Governed`, verbatim from the descriptor), and refuses a step whose reader flag (`planStepFacts.GovernedWrite`) disagrees with the declaration, in either direction. The branch is stacked on noema#1364 (the field and E5's slot rule) and noema#1331 (the plan source and its stored inputs, itself on noema#1224).
- Why: A984. Until the source fills the flag, a governed write that reached Execution would skip the slot (C2's note on noema#1364).
- Risks, and how they are contained: the plan source still has no production `StepFacts` reader (A891), so nothing composes it; the check is inert in the running stack until that reader exists. A reader that returns the declaration and a false flag, or the reverse, refuses the step.
- Tests added (REQ, INV, US or EC IDs): REQ-CAP-006, INV-37, A943: `TestTheStepIsAGovernedWriteExactlyWhenTheDescriptorDeclaresOne` (all three archetypes, from the descriptor fixtures, and none), `TestADescriptorAndItsGovernedWriteFlagMustAgree` (both directions). Red `72bf8e68` (does not compile). Three hand mutants (flag never filled; only one direction refused; never refused) killed.
- Regression cases added: the two tests above.
- Debt entries: none.
- Conflicts raised: none. One reading to confirm (A984's "false flag"): I took it as the reader's own flag for the descriptor's declaration, because the plan step carries no `governed_write` and the registry holds none.

## Pre-work for the next agent
- Exact next step: the production `StepFacts` reader (A891) sets `Governed` from the stored descriptor and `GovernedWrite` from its own column or marker; it must not derive one from the other.
- Open questions (owner): is the flag meant to be a second, independent source (Architect)?
- Files to read first: `services/core/cmd/core/compose_plansource.go`, `services/core/execution/controller/controller.go` (`slotBound`).
- Do not touch: `services/core/execution/controller/**` (noema#1364, C2).
