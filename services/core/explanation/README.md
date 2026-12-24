# services/core/explanation

Date: 2026-12-06 · Status: template-only explanation renderer, claim validator and Record-backed recorder are built; the real facts source is not composed into `cmd/core`

## What this is for

After the core has acted or refused, the customer needs a plain-language explanation that says only what is verified. This package loads the pack's explanation templates as data, renders the text for a locale, outcome and classification, runs the claim validator (PERD section 31.2) over it, and records `EXPLANATION_RENDERED` or `EXPLANATION_BLOCKED` before returning any text. It uses no model, no network and no clock. The orchestrator calls it through the explainer port; nothing in Trust, Execution or Outcome may import it (INV-13, AGENT-05).

## Tasks and requirements

- EXP-01 – Template-only explanations for the slice – In progress, blocked=true (tasks.csv)
- EXP-04 – Register and language (templates in more locales) – In progress, blocked=true
- EXP-05 – tasks.csv says "Operator evidence packet attached to every escalation" (Backlog); the code and `status/EXP-05.md` use EXP-05 for the explainer's payment facts. See section 10.
- EXP-02, EXP-03 – claim validator contract, model renderer – Backlog, blocked=true
- PERD REQs: REQ-EXP-002 (primary), REQ-EXP-001, REQ-EXP-003, REQ-AUD-002. SoT: INV-12, INV-13, AGENT-05, AGENT-17. Rulings A8, A18, A155, A209.

## What is done

- `LoadTemplates` / `Fallback`: pack templates may hold `{fact:<kind>}` slots filled with the `value_masked` of the one KNOWN fact of that kind; zero, two or more, an INFERRED fact, an empty value or a brace is `ErrSlot` (blocked, nothing guessed). A missing locale, key or empty text is `ErrNoTemplate`; there is no silent locale fallback. `packs/fintech/templates/en-NG.json` carries slots today (35 lines contain `{fact:`; the old README said none).
- `Validate` returns every problem: each sentence needs a claim bound to a KNOWN fact or to the rendered template; every figure, time or masked identifier and every word must come from the facts, the pack's templates or function words; forbidden-claim patterns (`LoadForbidden`, from `packs/fintech/templates/en-NG.forbidden.json`) must not match; no digit run over the masking limit (read via `platform/masking`).
- `NewExplainer(Config)` and `Explain(ctx, Subject, decisionID)`: facts from a `FactsSource`, render, validate, append the event, then return text (EC-E16). Blocked events carry rule codes only (`NO_TEMPLATE`, `SLOT_UNRESOLVED`, `UNCOVERED_SENTENCE`, ...), never text. A template-bound render must carry the version of the loaded locale file (A18).
- Advice (RES-03, REQ-RES-003): when the facts carry an advice code, the answer is the summary and then the pack's `<outcome>/<classification>/advice_do_not` text, checked by `Validate` like the summary. A pack with no such text blocks the whole answer (`NO_ADVICE_TEMPLATE`; a text from another template file than the summary's is `ADVICE_TEMPLATE_VERSION`): the advice is never dropped. The Record's claims hold the advice as a second claim with its own `template_id`. No pack on main has this text yet (OD-P-148: a person writes it), so every answer whose sealed classification the pack lists in `explanation_advice` is blocked today.
- Handoffs (A1974): `handoff.go`. When a decision hands an unclear state to a person, the one who asked is told the pack's text for the no-write outcome and that state. The rows say whether it is one (`rowreader.Config.ExplainsHandoffs`).
- The structured answer (A1957): `structured.go`. The parts the overlay shows, rendered from the same facts and stored with the explanation (`Event.Answer`). `package answer` builds it (`answer.Builder`). `Explanation.NoAnswer` holds a fixed code when there is none.
- `factsource.PaymentSource` (EXP-05; A556 under A665; A711) builds the payment amount, account and time facts from the candidate item of `candidates-response.v2`, through the one masking core. There is no recipient kind: no name leaves the candidates read (A676).
- Fact kinds, money patterns, digit grouping, suffix words and time layouts are caller data (EXP-07; N7, N8): `factsource` has no default for any of them, and a missing or lossy member makes no fact (`factsource/formats.go`). `factsource/frompack.go` fills them from `pack.v2`.
- Subpackages: [answer](answer/), [factsource](factsource/), [factsource/rowreader](factsource/rowreader/), [recorder](recorder/). The slot inventory is [facts-inventory.md](../../../packs/fintech/explanation/facts-inventory.md), kept with the pack that names the kinds (NEU-05).
- Tests across the folder include `forbidden_test.go`, `slots_test.go`, `unicode_test.go`, `realpack_slots_test.go` and `recorder_callers_test.go` (fails if any other code calls the Record recorder).

## What is not done

- `cmd/core` builds the explainer in `compose_explainer.go` (EXP-01 composition) when every input is given; `/readyz` names each one that is not. Three inputs have no real source yet and stay seams: the pack's templates (the manifest pins none), the candidate reader behind the payment facts, and the rule for the answer's locale.
- Other locales (EXP-04), and the model renderer and its HTTP route (REQ-EXP-001, EXP-03).
- The validator does not prove semantics: a claim bound to a KNOWN fact only needs that fact to exist. `Validate` is over 60 lines (justified in the old README: four checks share one pass).

## Blockers and constraints

- Nothing in `trust`, `execution` or `outcome` may import it; explanation output is never an input to decision, grant or verdict code (SoT section 51). Not in CODEOWNERS' protected list.
- `ErrNoTemplate` carries internal keys: never show it to a customer. `Fallback` must be given the outcome and classification from the Outcome verdict, never from model output.

## What it needs

EL composition of the facts source; Founder approval for pack template edits (A155); locale templates (EXP-04).

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| `explanation/recorder` | appends the events | [recorder](recorder/README.md) |
| `explanation/factsource`, `rowreader` | facts for the slots | [factsource](factsource/README.md) |
| `explanation/answer` | builds the customer answer | [answer](answer/README.md) |
| Orchestrator explainer port | caller | [../orchestrator/portadapters/explainer](../orchestrator/portadapters/explainer/README.md) |
| Pack templates | text and forbidden lists | [../../../packs/fintech/templates](../../../packs/fintech/templates/README.md) |
| `record/payloadguard` | one digit-run definition | [../record/payloadguard](../record/payloadguard/README.md) |
| CI | core workflow | [core.yml](../../../.github/workflows/core.yml) |

## How to run its tests

`cd services/core && go test ./explanation/...`. The recorder tests need PostgreSQL with pgsodium.

## Sources and gaps

Read: old README, `facts-inventory.md` header, grep of importers and `NewExplainer`, tasks.csv, `status/EXP-05.md`, template README. Old statements corrected: forbidden patterns now exist as pack data; templates carry slots. Contradiction: tasks.csv EXP-05 versus the code's use of EXP-05.
