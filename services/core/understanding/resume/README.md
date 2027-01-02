# services/core/understanding/resume

Date: 2026-12-06 · Status: built and tested with spies; wired in `cmd/core`

## What this is for

A customer's follow-up turn names a conversation by an investigation reference (`inv_<ULID>`). This package resolves it to the latest admitted intent of that investigation, but only for the session that owns it. The result is the `Prior` of `interpreter.Input`. Someone else's reference looks exactly like a missing one.

## Tasks and requirements

- INP-01 – Conversation continuity – Backlog (tasks.csv); the code and `status/INP-01*.md` exist
- PERD REQs: REQ-INP-004 (a follow-up is accepted only for the investigation's own principal; another's is "not found" and raises a security event). SoT: INV-12; EC-C03; A234, A320, A404.

## What is done

Order in `resume.go`: an incomplete resolver is a configuration error with no read; an invalid session or a non-investigation reference is `ErrNotFound`; the latest intent of the correlation is read as the session's tenant (`intentstore.Reader.Latest`); unknown, another tenant's and another chain all end as `ErrNotFound`; a stored document that names another principal records a `SECURITY_EVENT` through `Denials` and answers the same `ErrNotFound`; only then `States.Terminal` is asked and an ended investigation is `ErrTerminal`. `cmd/core/wire_understanding.go` builds a resolver per tenant. Tests: `resume_test.go`.

## Agents (ING-21)

`Resolver.OpenForAgent` is `Open` for an agent session: the stored intent must name the session's principal and the session's agent (`principal.agent_id`). Any other case (another agent, another principal, a customer's intent) is `ErrNotFound` with a security event; a missing or another tenant's reference is the same `ErrNotFound` with none. Not yet wired to a route: see `status/ING-21.md`.

## What is not done

- The old README said the `Denials` and `States` implementations over the Record were later work; they are wired through `orchestrator/portadapters/resumestate` (an importer of this package). Their completeness is not checked here.

## Blockers and constraints

- INV-12: tenant and principal from the verified session only.

## What it needs

An intent store reader, `Denials` and `States` implementations.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| `understanding/intentstore` | `Reader.Latest` | [../intentstore](../intentstore/README.md) |
| `understanding/interpreter` | consumes `Prior` | [../interpreter](../interpreter/README.md) |
| Resume state adapter | implements the ports | [../../orchestrator/portadapters/resumestate](../../orchestrator/portadapters/resumestate/) |
| `cmd/core` | composition | [../../cmd/core](../../cmd/core/) |
| CI | core workflow | [core.yml](../../../../.github/workflows/core.yml) |

## How to run its tests

`cd services/core && go test ./understanding/resume/` (no database).

## Sources and gaps

Read: old README, `resume.go` grep, tasks.csv. Not recorded: the exact state of INP-01 slices.
