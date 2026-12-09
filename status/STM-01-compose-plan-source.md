# Session 2026-12-09 WAT · STM-01 (the plan source's production readers, stacked on #1292)

## Session summary
- What changed (PR: this branch, stacked on noema#1292): `cmd/core/compose_plansource_pg.go` (the SQL reader of the plan source's pins: the decision's own pins, the plan inputs of migration 0058 and the admitted intent the decision names by its hash, read as the tenant's own Execution login) and `cmd/core/compose_plansource_facts.go` (the step facts of a capability read from its descriptor v3: adapter binding, timeout, conditional flag and the `governed_write` member, with the governed-write flag set from the member and from nothing else).
- Why: the order of 9 Dec 2026 ("wire the execution plan source on a PR stacked on #1292 from the #1224 chain, setting GovernedWrite from the descriptor"); A917 (SQL pins reader), A943 and A984 (governed write from the descriptor), A868.
- Risks, and how they are contained: both readers fail closed with fixed text and no value. A missing stored row or admitted intent is an empty member, which the plan source refuses by name; a hash that names two admitted versions, a tenant with no pool, a context with no deadline, a descriptor with no timeout and a capability with no descriptor are errors. Neither reader is composed into `buildWritePath` here (see Not done), so the write path and `/readyz` are unchanged.
- Tests added (REQ-STM-001, REQ-EXE-001, REQ-PLN-002, REQ-DATA-001, REQ-CAP-006; INV-03, INV-12, INV-17, INV-31): `compose_plansource_pg_test.go` (real Postgres, tenant logins under forced row security, no fake) and `compose_plansource_facts_test.go`. Hand mutants run: dropping the one-version count, setting the governed flag from nothing, and making an undeclared concurrency control conditional each fail a test.
- Regression cases added: none (no bug fixed).
- Debt entries: none new; DEBT-71 (the plan source refuses a step that reads an evidence packet) is unchanged.
- Conflicts raised: none.

## Not done (each needs a decision or another lane's work; none is guessed)
- The composition of the plan source into `buildWritePath`. It needs three things that do not exist: (1) the descriptors v3 from the verified pack: `trustpack.Pack` decodes `pack.v1` with `capability-descriptor.v2` members, which carry no `governed_write` and no adapter binding, and nothing loads `pack.v2`; (2) a source for the step's idempotency key fields (`controller.KeyFields`: subject, logical action, reason code, policy scope, epoch): `planStepFactsReader.StepFacts` takes only the capability ID, so the grant's own values have no way in, and an empty key would give every dispatch of a capability by a principal the same idempotency key; (3) the Execution-side graph reader (`trustport.PlanGraphs`) over the Execution pools, because the Planner of `compose_planner.go` reads through Trust's intent reader.
- Architect decision needed: who loads `pack.v2` into the verified pack and who supplies the key fields (A916), so that the composition is one PR.

## Pre-work for the next agent
- Exact next step: when a `pack.v2` accessor gives `[]contracts.CapabilityDescriptorV3`, build `stepFactsFromDescriptors` from it in `buildWritePath` (red first), and give `planSource` its Graphs and Registry from the same pack.
- Open questions (owner): the pack v2 loader and the key-fields source (Architect).
- Files to read first: `cmd/core/compose_plansource.go`, `cmd/core/compose_writepath.go`, `orchestrator/portadapters/trustpack/accessors.go`.
- Do not touch: the Evidence composition of #1292 (EL).
