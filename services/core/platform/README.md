# services/core/platform

Date: 2026-12-06 · Status: container folder of 18 shared helper packages (all with their own README)

## What this is for

`platform/` holds the small, shared building blocks the rest of the Go core uses: the clock, identifiers, cryptography, the database layer, masking and redaction, the outbox, pack loading, and a few bounds and parsers that must not live inside decision code. Anything under `trust/`, `execution/`, `outcome/`, `record/`, `edge/` or `cmd/core` may import these packages; they must not import those. Several live here and not in `trust/` because the architecture lint forbids numeric literals other than 0 and 1 in decision code.

## Tasks and requirements

- PLT-01 – skeleton with per-service boundary packages – Done (tasks.csv). PLT-06 – Postgres migrations, per-power roles – Done. PLT-07 – clock interface – Done. PLT-08 – transactional outbox – Done.
- Other tasks are listed in each child README. No single task owns this folder.
- SoT IDs the folder's packages cite: INV-14, INV-21, INV-30, AGENT-13, AGENT-16 (see children).

## What is done

| Package | One line | Status (from code) |
|---|---|---|
| [candidaterank](candidaterank/) | Deterministic candidate ranker in basis points | built, tested |
| [ceilings](ceilings/) | Hard upper bounds a pack may tighten, never loosen | built, tested |
| [classname](classname/) | Reads a classification name under its old or its new spelling (the four renames of A1067), over the closed twelve | built, tested |
| [clock](clock/) | System and manual clocks | built, tested |
| [config](config/) | Versioned configuration | empty boundary (`doc.go` only) |
| [crypto](crypto/) | JCS canonical JSON, hashing, HMAC, idempotency key, key ring | built |
| [db](db/) | Postgres pools, per-power roles, migration runner | built, large test suite |
| [egress](egress/) | Callback URL safety guard | built, no production importer |
| [ids](ids/) | Prefixed ULID identifiers (`<prefix>_<ULID>`), time from the clock | built, tested |
| [masking](masking/) | Reads `masking-limits.v1` | built, tested |
| [namedref](namedref/) | Finds the one resource a message names by its written reference, in the form the pack declares (AMB-01) | built, tested, used by `understanding/interpreter`, the Trust intents adapter and `cmd/core` |
| [outbox](outbox/) | Transactional outbox enqueue and dispatcher | built, no production importer |
| [packload](packload/) | Manifest-verified pack loader | built, used by `cmd/core` |
| [priorityrouting](priorityrouting/) | Parses the pack's priority routing member | read only by the old escalation path in `cmd/core` (A1893); Trust does not read it (A1975) |
| [sigverify](sigverify/) | Version- and algorithm-aware verifier of grants and Record events (read-only for HMAC) | built, tested, no production importer yet |
| [redaction](redaction/) | Digit-run and secret redactor for logs and traces | built, installed in `cmd/core` |
| [resourceref](resourceref/) | The one parser of `<vertical>.<kind>:<id>` resource references | built, used by `outcome/request` |
| [slotkey](slotkey/) | Forms an effect slot key from a slot family and an evidence-resolved subject reference | built, tested |
| [telemetry](telemetry/) | Trace context and correlation chain | built, partly mounted |
| [trustlimits](trustlimits/) | Reads `trust-limits.v3` | built, used by `cmd/core` |

`ids` is imported by `cmd/core`, `edge`, `trust/recorder`, `record/reconstruct` and others; `priorityrouting` parses bytes `packload` returns (`Pack.PriorityRouting`) and only `cmd/core/compose_escalation.go`, the old escalation path, calls it; `resourceref.Parse` is called by `outcome/request`.

## What is not done

- `config` has no code: "Configuration as versioned data" is OPS-01, which tasks.csv lists as Backlog and blocked.
- `egress` and `outbox` have no production importer yet (checked by grep of imports): outcome callbacks (OUT-05) and the outbox scheduler are not built.
- `telemetry`: the tracer middleware is not mounted in `cmd/core`; no OpenTelemetry exporter.

## Blockers and constraints

- Import boundaries and forbidden terms are enforced by `make arch-lint` (`tools/lint`, task PLT-03). No industry or country term in core (INV-14, AGENT-04). No threshold, TTL or default invented here (AGENT-16).
- Time only through `clock`; money only as integer minor units (AGENTS section 7).
- `platform/` is not a protected path in `.github/CODEOWNERS`; `trust/`, `execution/`, `outcome/` and `record/` are, and a change there is Tier 1.

## What it needs

- Founder decisions on provisional values read by `trustlimits` and `candidaterank` (GOV-06 adopts the PERD 67.3 defaults; tasks.csv: In progress, blocked).
- OUT-05 and the outbox scheduler (STM-04, OUT-03) for the two packages with no caller.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| `cmd/core` | the composition root imports most packages | [cmd/core](../cmd/core/) |
| Trust, Execution, Outcome | consume ceilings, limits, ranking, crypto | [trust](../trust/), [execution](../execution/), [outcome](../outcome/) |
| Record | uses crypto, clock, ids, db | [record](../record/) |
| Internal helpers | test-only support for these packages | [internal](../internal/) |
| Migrations | applied by `db.Migrate` | [migrations](../migrations/) |
| CI | `core` workflow runs every package; `arch-lint` checks boundaries | [core.yml](../../../.github/workflows/core.yml), [arch-lint.yml](../../../.github/workflows/arch-lint.yml) |

## How to run its tests

`cd services/core && go test ./platform/...` (Makefile `test` target runs `go test ./...`; CI shards `go test -race`). Packages that use Postgres need server binaries or `NOEMA_TEST_DATABASE_URL`.

## Sources and gaps

Read: each child's source and README, `git log` of the folder, `grep` of imports across `services/core`, `Makefile`, `core.yml`, tasks.csv. Not established: which task owns `ids`, `priorityrouting` and `resourceref` (priorityrouting cites PCK-09, but tasks.csv's PCK-09 is a different task, "acct pack v1"); not recorded. Counts of what is built come from reading code, not from running tests.
