# services/core/orchestrator/portadapters/slotanswer

Date: 2026-12-24 · Status: built and routed in cmd/core

## What this is for

Handles the customer's answer to a question that asked for one missing value (a CLARIFY of mode SLOT). The answer text is untrusted data: this package finds the stored question, asks the Interpreter to turn the text into a typed value, builds the next version of the intent with that value, saves it and asks Trust to evaluate again. The HTTP route in `cmd/core/messages_route.go` calls `Handler.Answer`; nothing here is HTTP.

It also handles the choice of an option (a CLARIFY of mode OPTIONS or ATTRIBUTE): `OptionHandler.Answer` takes the `option_id`, finds what it stands for in the stored question and the Record, and saves the next version of the intent with that reference, or with none for "none of these".

## Tasks and requirements

- AMB-03 – Answer binding: the answer produces Intent Object vN+1 with supersedes... – Backlog (blocked=true) per tasks.csv. The code cites A563, A586, A591, A743, A786, A806; REQ-AMB-001, REQ-AMB-004; INV-02, INV-12; AGENT-09.
- status files that describe it: `status/AMB-03.md`, `AMB-03-slot-handler.md`, `AMB-03-slot-answer-route.md`, `AMB-03-stored-intents.md`, `AMB-03-trust-reevaluate.md`.

## What is done

- `handler.go`: `Handler.Answer` with the ports `Questions`, `Interpreter`, `Intents`, `Gate`, `Intake`, `Clock`; refuses an expired, foreign or non-SLOT question and one already answered; never overwrites a slot the intent holds.
- `options.go`: `OptionHandler.Answer`. `candidate_set.go`: reads from the Record which candidate each option stood for, whether a newer set exists and whether Trust has decided since. Options that expired, or whose candidate changed, are `STALE_CANDIDATE_SET`, and Trust runs again.
- `optiontext.go` (AMB-03, 24 Dec 2026): `OptionHandler.Match` says which option the person's own words name ("The one ending 8372"). It compares them with every label of the candidates the Record offered, read again as the session through `Labels`, and gives the option's id or nothing; it saves nothing. The caller gives the id to `Answer`, so there is one way to a settled reference. The word rule is `trust/decide.MatchDescribed`; the filler words are the pack's `disambiguation.answer_words`.
- `stored_intents.go`: reads and saves the intent versions. `reevaluate.go`: asks Trust again; a retry after a failed re-evaluation only runs Trust again (A806).
- Tests in `handler_test.go`, `stored_intents_test.go`, `reevaluate_test.go` (names such as `TestAnAnswerBecomesTheNextVersionIsSavedAndTrustRunsAgain`, `TestARetryAfterAReevaluateFailureSkipsTheSaveAndRunsTrustAgain`).

## What is not done

- Not recorded: whether the live route has been exercised end to end in CI (`cmd/core/messages_route.go` imports this package; no workflow name found that names it).
- No implementation of the `Interpreter` port exists. The model service has one route, the whole compile, and no contract for the value of one slot. Until it has, a text answer is "not available" in the composed core.
- tasks.csv shows AMB-03 as Backlog and blocked; the code is present, so the plan row lags the code.

## Blockers and constraints

- Generic rules for everything under `services/core/orchestrator`: no industry or country term in code (INV-14, AGENT-04); the four powers stay separate and no component authorises itself (BD-05, AGENT-22); tenant and principal come only from the authenticated session (INV-12); `trust`, `execution` and `outcome` internals are not imported (SoT section 51, checked by `arch-lint.yml`). `.github/CODEOWNERS` lists no line for `services/core/orchestrator`, so no founder-protected path applies, but AGENTS.md section 11 makes `AGENTS.md`, `contracts/` and `packs/` Tier 1 and a change here that touches them follows those rules.
- The answer text only supplies a slot value; the gate still judges its name and type (A591). Tenant and principal are the session's, never the request's (INV-12). The question's expiry ends the answer path.

## What it needs

- The clarification store read by id (`../trustpg2`, migration 0044 index); the Interpreter port (`../interpreter`); the intent store in `understanding/intentstore`; the Trust re-evaluation entry.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| trustpg2 | reads the stored question by id | [services/core/orchestrator/portadapters/trustpg2](../trustpg2) |
| interpreter | turns the answer text into a typed value | [services/core/orchestrator/portadapters/interpreter](../interpreter) |
| understanding | intent store, gate, `SupersedeWithSlot` | [services/core/understanding](../../../understanding) |
| cmd/core | composition root that wires it | [services/core/cmd/core](../../../cmd/core) |
| migrations | 0044 index for the question lookup | [services/core/migrations](../../../migrations) |
| `core.yml` workflow | CI job that runs the core tests (shards, `go test -race`) and `go vet` | [.github/workflows/core.yml](../../../../../.github/workflows/core.yml) |

## How to run its tests

From `services/core/`: `go test ./orchestrator/portadapters/slotanswer/`. Also `make test` (the Makefile runs `cd services/core && go test ./...`); CI runs the same with `-race` in `.github/workflows/core.yml`.

## Sources and gaps

- Read: package comment and test names in this folder, `status/AMB-03*.md` headings, `cmd/core/messages_route.go` import.
- Record events an option answer causes: `CLARIFICATION_ANSWERED` and `INTENT_ADMITTED` with the new version, then what Trust records for its decision (`cmd/core/compose_messages_test.go`).
