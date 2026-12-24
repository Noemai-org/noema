# services/core/orchestrator/portadapters/trust/ownership

Date: 2026-12-06 · Status: built and composed in cmd/core

## What this is for

The Trust intake's Ownership check (T8), package `ownershipport`. It answers "does this principal own the target resource?" using a principal-scoped read of the candidates endpoint. Another principal's, another tenant's, an absent and a malformed reference all give the same answer (false, no error), so an outsider cannot tell them apart.

## Tasks and requirements

- TRU-07 – Confirmation contract... – In progress (blocked=true) per tasks.csv; status in `status/TRU-07-ownership.md` (not in the task title; the folder cites TRU-07).
- TRU-04 – Three-layer authority; ownership read; not-owned response identical to not-found – In progress (blocked=true) per tasks.csv.
- REQ-TRU-002, REQ-TRU-003; INV-11, INV-12, INV-19; A329, A344, A347.

## What is done

- `ownership.go`, `fromkinds.go` (builds nodes from pack kinds), tests. Composed in `cmd/core/compose_trustinputs.go` and `compose_trust_wiring.go`.

## What is not done

- The candidates contract has no filter by resource reference, so a principal with 20 or more resources of a kind may get `ErrInconclusive` (UNKNOWN) for a target outside the newest 20; a reference filter is a contract change (AGENT-15), not made.

## Blockers and constraints

- No industry or country term in code in `services/core` (INV-14, AGENT-04). The four powers stay separate (BD-05, AGENT-22); `trust`, `execution` and `outcome` internals are not imported across (SoT section 51, `arch-lint.yml`). Tenant and principal come only from the authenticated session (INV-12). `.github/CODEOWNERS` has no line for this folder; a PR that also touches `contracts/`, `packs/` or `AGENTS.md` is Tier 1 (AGENTS.md section 11).
- Never a write, a model call, or "not owned" for a read that did not finish (INV-19).

## What it needs

- A reader that scopes by tenant and principal (shared with the Candidates adapter); the pack's ownership slots.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| trust adapters | the intake that calls it | [services/core/orchestrator/portadapters/trust](..) |
| cmd/core | composition root | [services/core/cmd/core](../../../../cmd/core) |
| `core.yml` workflow | CI job that runs the core tests (`go test -race`) and `go vet` | [.github/workflows/core.yml](../../../../../../.github/workflows/core.yml) |

## How to run its tests

From `services/core/`: `go test -race ./orchestrator/portadapters/trust/ownership/`. Also `make test` (Makefile: `cd services/core && go test ./...`); CI runs the core tests with `-race` in `.github/workflows/core.yml`. (no database).

## Sources and gaps

- Read: old README, importers, task rows.

## Earlier notes (kept from earlier sessions)

The Trust intake's Ownership (T8), package `ownershipport` (TRU-07; rulings A329 and A344). Updated 19 Nov 2026. All data is SYNTHETIC.

**Implements:** REQ-TRU-002, REQ-TRU-003; INV-11, INV-12, INV-19; AGENT-13, AGENT-16; A347. **Never:** a write, a model call, a tenant or principal from anything but the session (INV-12), a read for a tenant the adapter was not built for (INV-11), "not owned" for a read that did not finish (INV-19), `intake.ErrNotFound` (T8 turns it into "not owned"), a default for a setting (AGENT-16), a row, an ID, a tenant or a cause's text in an error (AGENT-13).

`Ownership.OwnsTarget(ctx, tenantID, principalID, intent)` implements `intake.Ownership`. Ownership is a principal-scoped read through the enterprise read port of the candidates read (`candidates-request.v2` in, `candidates-response.v3` out; A344; the history is asked for under the name the pack gives the time field, A1108). `ScopedReader` is the same shape as the Candidates adapter's reader (noema#741); the composition connects both to one read port. This package does not import that adapter.

| Step | Rule | Answer |
|---|---|---|
| Wiring | reader set, tenant of the shape `ten_...`, at least one node, each node named and with a `<vertical>.<kind>` | `ErrConfig` (also the zero value) |
| Context | the caller's context has a deadline; the adapter adds none and has no setting | `ErrNoDeadline` |
| Session | tenant `ten_...` and principal `usr_...` of the contract's shape | `ErrSession` |
| Tenant | the tenant is the adapter's | `ErrTenant` |
| Intent | the intent names the session's tenant and principal, has an ID, a version of at least 1 and a correlation | `ErrIntent` |
| Slot | the pack gives the intent node no ownership slot (not in `Config.Nodes`) | `true`, no read |
| Target | the target is `<node kind>:<id>` with an id of the contract's shape; empty, malformed and wrong-kind targets are not references | `false`, no error, no read |
| Read | one `Read` as the session's tenant and principal, the node's resource kind, the whole history (the earliest to the latest instant of `Timestamp`), no other filter. The target is never sent | `ErrRead` (cause kept; never false) |
| Answer | version `1.x`, this tenant and correlation, at most 20 rows, each row of the contract's shape and of the node's kind, no candidate and no reference twice. One bad row refuses the whole answer | `ErrBadAnswer` |
| Found | a row's reference is exactly the target | `true` |
| Not found | the answer is complete (fewer than 20 rows) | `false`, no error |
| Cut off | the answer is 20 rows (the contract's most) and lacks the target | `ErrInconclusive` (never false) |

**One answer (REQ-TRU-003).** Another principal's resource, another tenant's resource, an absent resource and a malformed reference all return `(false, nil)`. The reader's request carries no part of the target, so its reply cannot differ by it. Errors are about the call or the read, never about the target.

**Errors (A347, AGENT-13).** Fixed text with the prefix `ownershipport: `. The cause is kept for `errors.Is` and `errors.As` and is not in `Error()`. No tenant, principal, reference, row or driver text.

**Open: the contract cannot name one resource.** `candidates-request.v2` has no filter by resource reference, so the adapter reads the principal's rows of the kind and looks for the target. A principal with 20 or more resources of that kind, whose target is not among the newest 20, gets `ErrInconclusive` (T8 ends UNKNOWN), never a wrong "not owned". A reference filter on the read (a contract change, AGENT-15, not made here) removes the limit. See `status/TRU-07-ownership.md`.

**Pack data (for the composition).** `Config.Nodes` maps each intent node whose capability has `principal_must_own` to the resource kind that is owned. A node that is not in it is answered `true` without a read, so the composition must list every such node from the pack.

**Setting.** None. The deadline is the caller's context.

**Tests.** From `services/core/`: `go test -race ./orchestrator/portadapters/trust/ownership/`. No database. The store in the tests is a real reader of the contract (it scopes by the request's tenant and principal, filters by kind and window, orders and caps at 20); the faults are real (a failing reader, an expired context, answers outside the contract). Written first; the mutants that were killed are in `status/TRU-07-ownership.md`.
