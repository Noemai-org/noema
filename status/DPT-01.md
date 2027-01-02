# DPT-01 and DPT-02: developer portal (DEV), 2026-12-31

Tasks DPT-01, DPT-02 are proposed in `CR-2026-12-31-product-design-v3-1` (docs); they are not yet in `tasks.csv`. REQ-DPT-001, REQ-DPT-002 are proposed IDs. Design v3.2 sections 9, 10, 11, 11A, 11B, 14; unified spec section 9.

## Audit against `main` (AGENTS 3a, 3b)

| Item | On `main` | Missing |
|---|---|---|
| Portal origin, pages, copy, registry | nothing | built in this PR |
| Shared tokens, parts, copy mechanism, Brand part (IO's first PR) | not merged; no open branch found 31 Dec 2026 | copied by name from the unified spec section 18.3 into `ui/developer/src`; merge IO's branch in when it exists and delete the copy |
| Five-verb door (discover, resolve, check, follow) and the standard signature profile | open branches only (ING-01 [noema#1908](https://github.com/Noemai-org/noema/pull/1908), ING-15 to ING-20) | docs say Not yet available |
| `POST /v1/proposals`, signed status read | `services/core/proposalgateway`, `services/core/edge/proposalsig` | documented |
| Hostile agent (BEN-35) | open [noema#1916](https://github.com/Noemai-org/noema/pull/1916) | SBX slices stack on it |
| Sandbox service, accounts | nothing | SBX slices; accounts are WEB's |

Overlap check: this PR edits only `ui/package.json` (two script lines), adds `ui/developer/**`, `ui/scripts/*developer*.mjs` and `ui/test/developer-portal.test.mjs`. No open branch touches those paths.

## CONFLICT blocks

1. **Tokens.** `ui/design` ([noema#2064](https://github.com/Noemai-org/noema/pull/2064)) tokens use a rust brand colour and other names. Unified spec 3.1 and 18.3 forbid a brand accent and give other names. Precedence puts the unified spec above `ui/design`, so this PR uses the spec's names and its section 3.8 dark values. IO's shared tokens file will replace this copy.
2. **Wire name.** The agent signature header in `services/core/edge/proposalsig/header.go` carries the repository's own name. Design 11B forbids that name on any screen. The portal does not print the header name; it says "the header named in the published schema". Decision needed: rename the header before publication, or allow wire identifiers in code samples. The safer reading (no name on screen) is applied.
3. **Schemas.** Every contract's `$id` and many descriptions carry the repository's name. The schema browser copies structure only (names, types, enums, bounds). The generator stops the build if a structural string holds the name.
4. **Routes.** `ui/design` uses `/docs/your-first-order`, `/docs/five-calls` and similar; the unified spec uses `/docs/quickstart`, `/docs/proposals-api`. Unified spec wins.
5. **Words.** Unified spec 9.4 and 9.11 say "synthetic"; design v3.2 C3 and A2454 ban it. No screen says it; the environment is named Sandbox.

## What this slice proves

E34, E40, E41, E42, E45 (stage order from the contract), E46, E47, E48 (contrast, focus rule, 44 px target), E49 (Brand removal mutant caught).

## Pre-work for the next agent

Concepts index page; sandbox forms and client script (SBX); docs pages that say Not yet available become real as the routes merge.

## DPT-03: the sandbox forms (2026-12-31)

Four forms post to the real routes of [noema#2078](https://github.com/Noemai-org/noema/pull/2078): the contract validator (`/docs/operation-contracts`), the attack run (`/sandbox/break-it`), the conformance roll-up and the readiness rehearsal (`/sandbox/conformance`).

- `ui/developer/src/forms-core.ts` builds each request and reads each answer (pure); `forms.ts` binds it to the page and holds no words (they are `data-*` attributes rendered from the copy file); no credential is read or kept.
- `ui/developer/data/api-fixtures.json` is the routes' own output. `services/core/sandbox/fixtures_test.go` fails when a route's answer drifts from it (regenerate with `WRITE_PORTAL_FIXTURES=1`); the portal tests and a real-browser test read the same file.
- A form never sends who ran a readiness test; a page never claims an attestation; an answer that cannot be read is never a pass (E29); production refusal shows all five parts of an error.
- Hand mutants caught: 5xx read as ok; empty run passes; `run_by` sent; 413 mapped wrong; attestation claimed; unknown suite sent.
- Built 1 Jan 2027: forms for runs, reset, fault application, the signature helper, the receipt viewer, the held list and Override / Refuse (DPT-03), reading the routes' own fixtures; the endpoint table equals the registered routes (test). Not built: the adapters behind those routes (see status/SBX-01.md).
- Founder values: none new.
## Rulings of 31 Dec 2026, applied (2026-12-31)

- Ruling 8: the unified spec beats the ui/design tokens (this PR's CONFLICT 1 stands, decided).
- Carry-over 1: schema lengths read "1 to 2,000" (comma-grouped, from the copy key `block.schemas.range`); "payments" is gone from the sandbox bank's text; the one `@media` width rule is a container query on the element with class `page`, at the pack's laptop width (docs/11-every-size.md, rule 12); a test scans every built page's sentences with the repo's scanner (`ui/src/privacy.ts`), with literals in `<code>` and `<pre>` not read (ruling 9); a test shows the word "Noema" on no screen (ruling 3). The two sentences that carried a reason-class name now point to the table instead.
- Ruling 1: the portal has no "Person's page" text; "principal" is already the word used. Nothing to rename here.
- Task IDs: per the CR, SBX-01 sandbox service, SBX-02 viewers and scenarios, SBX-03 harness and CLI, SBX-04 attack API, DPT-01 landing to authentication, DPT-02 API and contracts pages, DPT-03 connector kit. The forms (PR 2082) belong to SBX-02/SBX-03.

## Carry-over (31 Dec 2026): forms (PR 2082)
A 200 is never a good state: `Reading.good` is true only when the body itself says it happened (valid contract, every attack held, all eleven suites with a clean list, rehearsal recorded); other 200s read "The answer was read." and show the neutral tone. "Every applicable suite passed" now reads "All eleven suites were reported. Each is Passed or Not applicable, and at least one is Passed.", a "reported" headline was added, and a "pass" the list does not show is unreadable. Fixtures regenerated from the routes (reported, incomplete, pass). The new tests were written with the code in the same commit, not as a separate red commit; each was seen failing against the old code only locally.
