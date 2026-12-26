# packs/fintech/limits

Date: 2026-12-06 · Status: small data files, in use and pinned

## What this is for
These files hold the numbers and routing tables that the core reads as pack data instead of hard-coding them: how long a clarification may stay open, how many dispatches are allowed, how many digits may stay unmasked, how the Record anchor publisher retries, and how Trust routes reconciliation results and clock phases. A limit is a policy value, so a Founder reviews it (AGENT-16) and an agent never changes one. All files are labelled SYNTHETIC. Terms are in the [SoT glossary](https://github.com/Noemai-org/docs/blob/main/docs/NOEMA_SOURCE_OF_TRUTH.md).

## Tasks and requirements
- AMB-05 – Clarification timeout, abandonment and resume – Backlog, blocked true (tasks.csv); the pack already carries its three clarification times (git log "AMB-05: trust-limits.v3 ...", A803, A596)
- REC-07 – Record-head anchoring implemented in the POC – Backlog, blocked true (tasks.csv); `anchor_limits.json` was added by a commit "REC-07: the anchor defaults as pack data" (A838, A843)
- CAP-01 – Per-capability limits, timeouts and circuit breakers from descriptor data – In progress, blocked true (tasks.csv); relates to `execution_limits.json`
- TRU-06 – Clocks and SLA evaluation – In progress, blocked true (tasks.csv); relates to the clock routing in `trust_limits.json`
- `status/PCK-08.md` names the A544 work that pinned the limits files; in tasks.csv PCK-08 is a different row ("fin pack v2", Unassessed), so the ID does not match.
- REQ-RES-002, REQ-TRU-004, REQ-TRU-006 (from that status file); INV-14.

## What is done
- `trust_limits.json` (schema `trust-limits.v3`): ambiguity floor, clock-at-risk fraction, confirmation TTL ceiling, the three clarification times, and the escalation reasons per classification. It declares no freeze allow-list: that may name only steps of the pack's own handoff, and this pack has none (INV-20, A2119). Loaded by `services/core/platform/trustlimits`.
- `execution_limits.json` (circuit breaker, dispatch budget), `masking_limits.json` (longest unmasked digit run), `session_limits.json` (clock skew), `anchor_limits.json` (anchor publisher interval and retries; read by `services/core/record/anchor`).
- `approval_evidence.json` (how fresh an approver's login is and which factors count, TRU-15) and `tripwires.json` (when the automatic brake engages, EXE-13): proposed SYNTHETIC values; a Founder decides them.
- All are pinned with kind `limits` in [`../manifest.v3.json`](../manifest.v3.json); the loader returns the verified bytes by pinned path and refuses a file nobody pinned.

## What is not done
- Open entries in `status/PCK-08.md`: an escalation reason for classifications other than the two mapped, and which clock phases escalate (OD-A544-1, OD-A544-2). Absent means no route, which is UNKNOWN. Whether they are since decided is not recorded in the files read.

## Blockers and constraints
- Values are Founder data (AGENT-16, REQ-AGT-005). Do not change one in an agent task.
- Editing a file means updating its SHA-256 in the manifest in the same pull request. `trust_limits.json` must satisfy `tools/packcheck` (check `trust_routing`).
- Protected path: `/packs/` in [`.github/CODEOWNERS`](../../../.github/CODEOWNERS). The schema is in `contracts/` (also protected).

## What it needs
- Founder or Architect confirmation of interim values (A544, A561, A803 are named as interim or Founder-confirm items in the files read).

## Works with
| Folder or component | Relationship | Link |
|---|---|---|
| Manifest | Pins every file here | [`../manifest.v3.json`](../manifest.v3.json) |
| Trust limits loader | Reads `trust_limits.json` | [`../../../services/core/platform/trustlimits`](../../../services/core/platform/trustlimits) |
| Anchor config | Reads `anchor_limits.json` | [`../../../services/core/record/anchor`](../../../services/core/record/anchor) |
| Pack loader | Verifies bytes | [`../../../services/core/platform/packload`](../../../services/core/platform/packload) |
| Contracts | Schemas for the limits files | [`../../../contracts/schemas`](../../../contracts/schemas/README.md) |
| packcheck | Checks the routing | [`../../../tools/packcheck`](../../../tools/packcheck) |
| CI | `contracts` workflow | [`../../../.github/workflows/contracts.yml`](../../../.github/workflows/contracts.yml) |

## How to run its tests
`make contracts-validate` (packcheck and manifest pins). Go: `cd services/core && go test ./platform/trustlimits ./platform/packload ./record/anchor` (the packages named above; the general command is the Makefile `test` target). Not run in this session.

## Sources and gaps
- Read: the five JSON files, `status/PCK-08.md`, `manifest.v3.json`, `packs/README.md`, tasks.csv, `git log`.
- tasks.csv statuses for AMB-05 and REC-07 are Backlog while code and pack data for them exist; the rows may lag.
