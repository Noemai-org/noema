# EXE-12 · N5 emergency brake

State: In progress (first commit: the route and request list for IL and BO, A837).

# Session 2026-12-03 WAT · EXE-12

## Session summary
- What changed: `docs/brake-route.md` (route, body, response vocabulary, pre-approved request list, fixed lock order). No code.
- Why: A835 (start now; the build PR states the lock order) and A837 (the first commit posts the route, body, response vocabulary and request list for IL and BO).
- Risks, and how they are contained: documents only; the route is a proposal until the Architect confirms section 6 of the file.
- Tests added: none yet. Regression cases: none yet. Debt entries: the helper's certificate-breadth entry belongs to the helper's PR (A837). Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: the CON-09 contract pass (Fri 4 Dec) lands the contracts; then the red tests for the scope table, the race (two orders), the compare-and-set and the dispatcher recheck, then the Tier 1 migration and the engine (Mon 7 Dec).
- Open questions (owner): confirm the path and vocabulary of `docs/brake-route.md` section 6 (Architect).
- Files to read first: `docs/brake-route.md`; OD-P-152 in the docs repository; `services/core/cmd/ops/opslistener/listener.go`; `services/core/execution/controlplane`.
- Do not touch: the existing `kill-switch:set` and `:clear` routes.
