# services/core/trust/confirm

Date: 2026-12-06 · Status: built: confirmation binding and resolution

## What this is for

Some actions need a person to approve them. This package defines what the approval is bound to: a hash over the exact action, target, evidence and policy version. If any of these changed since the request, the approval is no use and a new decision is needed. An approval can lead to a fresh evaluation, never straight to a grant. The intake (T13) and the recorder use it.

## Tasks and requirements

- TRU-07 – Confirmation contract: binding_hash over the exact action, target and evidence – tasks.csv says In progress (blocked: true)
- TRU-15 – N2 · Approval evidence – tasks.csv says Unassessed
- BEN-39 P8 – SELF ineligible for an agent; the pack's STEP_UP-by-actor-kind requirement (A1490, A1557, OD-P-232 open) – Draft, unmerged until GW1 (A1618)
- TRU-15 – N2 · Approval evidence
- PERD REQ: REQ-TRU-009. SoT: §43.2a, INV-25.

## What is done

- `BindingHash(BindingInput)` computes the binding over the values of SoT §43.2a.
- `Resolve(req, event, fresh)` decides whether a reply can proceed; `Resolution.MayLeadToGrant` is true only for `Proceed`.
- `CheckEvidence` judges a verified approval token against the request and the pack's `EvidencePolicy` (`LoadEvidencePolicy`; no document refuses every approval). `ApprovalFacts` is what the Record keeps of an approval it admitted: method, login time, channel, binding hash (TRU-15). The token's once-only id is not in the signed evidence or in the event: the row in `confirmation_answer` is the only place that holds it.
- Tests: `confirm_test.go`, `maker_checker_role_test.go` (maker-checker role rule).
- TRU-23 (REQ-TRU-017, REQ-TRU-009; SoT §39 approval invariants): no initiator approves their own request, whatever their kind and whatever role they hold (`initiators.go`: the requester and every principal in `Request.AlsoInitiatedBy` are initiators; `eligible` and `CheckEvidence` use it for MAKER_CHECKER and ROLE:<role>; SELF is a person's own confirmation and is unaffected). `standing.go`: `CheckStanding` shows a principal's authority in force through a `StandingSource` port and fails closed (no source, an error, an unknown principal, any value but ACTIVE). `refusal.go`: the two reasons a refused confirmation can give. Tests: `approval_invariants_test.go`, `refusal_test.go`.

## What is not done

- TRU-23: nothing fills `Request.AlsoInitiatedBy` yet (the store keeps no delegation chain: `delegation_ref` is an opaque id), and no production `StandingSource` exists (see `status/TRU-23.md`).
- `actor.go` (BEN-39 P8): `CheckRequirementFor` refuses, for an AGENT request, every requirement form but MAKER_CHECKER (the approver channel) at creation: SELF is `ErrSelfIneligibleForAgent`, and any `ROLE:<role>` form, or any other form, is `ErrRoleIneligibleForAgent` (A1678, A1496); `ResolveFor` gives APPROVER_NOT_ELIGIBLE for such a request at resolution, whoever answers (after Resolve's request and expiry checks); `CheckEvidenceFor` gives ErrEvidenceSelf for SELF and `ErrRoleIneligibleForAgent` for any other non-MAKER_CHECKER form. A human's, a service's and an unspecified requester's requests are unchanged. `RequiredAssurance` reads the pack's STEP_UP list by actor kind (no list, no requirement: A1557); `CheckAssurance` fails closed (STEP_UP only by STEP_UP; any other requirement is never met). An unknown actor kind is `ErrActorKind`, never HUMAN; an absent kind keeps today's behaviour. Tests: `actor_test.go`.

## What is not done

- BEN-39 P8: nothing calls `actor.go` yet. The intent's actor kind reaches T13 with P5 and the confirmation route with P6. STEP_UP is not operational (A1678): until TRU-15's verifier has a production caller, a STEP_UP requirement cannot be met and refuses the confirmation it governs.

- Expiry (`CONFIRMATION_EXPIRED`) and the approver's display and signature are not built here (`trust/recorder/doc.go`).

## Blockers and constraints

- The import rules in `trust/doc.go`: Trust may import `platform/*`, `internal/contracts` and read-only `evidence`; it must never import `execution`, `outcome`, a model, a provider or an explanation package (INV-01, SoT §51). The CI check is `arch-lint.yml`.
- Trust is deterministic, uses no model and no float for anything it decides on, and reads time only through `platform/clock` (INV-21).
- `/services/core/trust/` is a protected path in `.github/CODEOWNERS`, and it is a Tier 1 path for review (AGENTS.md section 11), so a change needs SR READY, green CI and a Founder approval.
- INV-25 (approval bound to the exact action); INV-12 (identity from the session).

## What it needs

- The blocker of TRU-07 (tasks.csv: In progress, blocked true; not named).
- Pack approver rules and the confirmation TTL ceiling (pack limits).

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| trust/recorder | writes the request and the spend | [services/core/trust/recorder/README.md](../recorder/README.md) |
| trust/intake | T13 calls it through a port | [services/core/trust/intake/README.md](../intake/README.md) |
| confirmation store adapter | stores requests and answers | [services/core/orchestrator/portadapters/trustpg2](../../orchestrator/portadapters/trustpg2) |
| Trust root | parent | [services/core/trust/README.md](../README.md) |
| Core CI | runs the Go build and tests for `services/core` | [.github/workflows/core.yml](../../../../.github/workflows/core.yml) |
| Architecture lint | enforces the import boundaries and the term rules | [.github/workflows/arch-lint.yml](../../../../.github/workflows/arch-lint.yml) |
| CODEOWNERS | protects this path | [.github/CODEOWNERS](../../../../.github/CODEOWNERS) |

## How to run its tests

From `services/core/`: `go test -race ./trust/confirm/` (the command in the earlier `trust/README.md`; the Makefile `test` target runs `cd services/core && go test ./...`, and `core.yml` runs the packages sharded with `-race`). No database needed.

## Sources and gaps

- Read: `doc.go`, `confirm.go`, tests, importers; many `status/TRU-07-*.md` files exist (names only).
- Not recorded: which part of TRU-07 is still open.
