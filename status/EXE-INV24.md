# EXE-INV24 · recovery retry gate (A2297)

# Session 2026-12-26 · EXE-INV24 · BO1 (fork)

## Audit (AGENTS 3a) at `6e441e82a` (the head of #1917)
| Item | What `main`/#1917 satisfies | Missing |
|---|---|---|
| Recovery authorises a retry only after Trust's ALLOW and an authoritative absence | `services/core/execution/recovery/recovery.go` `Handle`; `TestPropertyARetryNeedsAnAuthoritativeAbsenceAndAnAllow` (`absence_test.go`) | nothing reads `retry_safety` |
| `retry_safety` is declared and required | `execution/registry/registry.go` `missingField`; `NATIVE_IDEMPOTENT`, `QUERYABLE_BY_KEY`, `NONE` (`enums`) | no accessor; no gate |
| Retry needs a new grant (AGENT-08) | `recovery.go`: `RetryAuthorised` is only an authorisation; `execution/controller` has no retry loop | unchanged |
| INV-24 in `tools/ci/inv_map.json` | a stated gap (#1917) | a property test |

## Session summary
- What changed: `recovery.Handler` takes a `RetrySafety` port. `RetryAuthorised` now also needs the declared `retry_safety` of the write's capability to be `NATIVE_IDEMPOTENT` or `QUERYABLE_BY_KEY`; `NONE`, an empty or unknown value, a failed, panicking or late lookup, no registry, and a finding that names no capability are denied (`ESCALATE`, ops alert cause `RETRY_NOT_ALLOWED`). `Finding.Capability` is filled from the dispatch row. `Registry.RetrySafety(id)` reads an allowed capability's declaration. `cmd/core` composition names the missing source.
- Why: A2297 (recovery may retry only when the capability's retry_safety explicitly allows it, and only with a new grant; anything else is denied by default).
- Interpretation to confirm (SR): both `NATIVE_IDEMPOTENT` and `QUERYABLE_BY_KEY` count as "explicitly allows". Say so if only one should.
- Risks: no production caller of `recoveryHandlerOver` exists yet, so no running behaviour changes; the handler is not built without the source. No threshold, TTL, retry budget or provider default is touched.
- Tests (INV-24, AGENT-08, REQ-RCV-001, REQ-EXE-006): `retry_safety_test.go` (red `c40af0582`, a compile failure: `f.Capability undefined`), `inv24_property_test.go` (rapid), `registry_test.go`, `findings_test.go`, `compose_recoveryhandler_test.go`.
- Existing tests edited, none weakened: tests that expect `RETRY_AUTHORISED` now carry a registry that declares the write retry-safe (`allowsRetry`, `efSafety`), and the rapid generator's findings name a capability.
- Mutants: NONE allowed (killed), lookup error ignored (killed by the property test only), context end ignored (killed by its own test), empty capability allowed (killed). Survived: removing the nil-registry check, an EQUIVALENT mutant, because the nil call panics and the recover is a denial too.
- Not run locally: database tests (`schema "pgsodium" does not exist`): `adapters/outcome_e2e` `TestRecovery*` and the ledger, controlplane and e2e packages; `controlplane` and `e2e` fail the same on `origin/main` here.
- Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: wire a `RetrySafety` source (the pack registry) into the composition that builds the handler, when the recovery caller lands.
- Open questions (owner): the two-value reading above (SR).
- Files to read first: `services/core/execution/recovery/recovery.go`.
- Do not touch: the absence rule (A887, A888, A945).
