# Status · GOV-41 · data, legal and provider terms; the customer kit (Integration Owner slice P11 and P13)

Updated 2026-12-22. GOV-41 is an Integration Owner slice ID; it is not a row in `tasks.csv` (the plan row IDs it serves are PRE-04, GOV-25, DATA-01, REL-03, UND-13, OUT-05 and the others named below). The slice is documents only: no code, contract, migration, pack, workflow or dependency changed. All figures are SYNTHETIC.

State: draft pull request open from `docs/GOV-41-data-legal-customer-kit`, cut from `origin/main` at `f60475688`. Nothing is approved. The files are in `docs/production/`.

## Session 2026-12-22 (Claude, slice owner under the Integration Owner)

### Session summary
- What changed: eleven new files in `docs/production/` (README, six P11 files, five P13 files) and this status file. See the PR for the link.
- Why: the Founder's build report v5.3, Part 4, items P11 (data, legal and provider terms) and P13 (the customer kit), and Part 7 (the go-live checklist and the pilot measures).
- Risks, and how they are contained: the risk is a document that overstates. Contained by: no number without a source; no compliance or certification claim (scan below); every legal file marked DRAFT FOR COUNSEL; every Founder choice a `[FOUNDER VALUE]` blank; every "built" claim checked against `main` at `f60475688`; every "missing" claim stated as a gap; the evidence bundle's numbers read from the run's own job logs, not only from the gate record.
- Tests added: none (no code). The check is the verification below.
- Regression cases added: none.
- Debt entries: none added. Existing entries cited: DEBT-17 (the subject of one file), DEBT-02, DEBT-06, DEBT-77, DEBT-97, DEBT-105 to DEBT-112.
- Conflicts raised: none as a CONFLICT block (section "Conflicts and open questions").

## Audit (AGENTS section 3a): what the slice asked for, what `main` already had, what was built

`tasks.csv` has no GOV-41 row, so the done-when items are the slice brief's deliverables. "On `main`" means a file at `f60475688`.

| Deliverable | What `main` already satisfied | What was missing | Built here |
|---|---|---|---|
| Data classes and retention (GOV-25, DATA-01, REQ-DATA-003, OD-08) | The rule and the POC defaults are in the SoT and the PERD (docs repo). Raw-audio store scripts: `deploy/compose/audio-store/README.md`. Voice retention checker: `services/model/noema_model/voice/retention.py`. The gateway refuses a non-null `voice.audio_ref`: `services/core/inputgateway/gateway.go:402`. Outbox note: `services/core/migrations/0031_outbox_lifecycle.sql:12` | No document grouped the stored data by class; no retention or deletion job exists in `services/core` (grep: no `DELETE FROM` in non-test Go); DATA-01 is Backlog | `data-classes-and-retention.md` |
| DPA template | None | Everything | `dpa-template-DRAFT-FOR-COUNSEL.md` (an outline; no legal text of its own) |
| Subprocessor list | `docs/vendors/README.md` (docs repo) lists vendors; `providers/README.md` and the two registries list adapters | A single list with each party's data-terms status | `subprocessors.md` |
| Model-provider data terms (PRE-04) | PRE-04 is Ready in the plan; notes by adapter authors in `harness/README.md` | No table; no provider's terms in the repository | `model-provider-data-terms.md` |
| Model pinning (REL-03) | `harness/config.py` `check_pinned`; the reply-equals-pin check in `harness/core.py` (around line 508); `benchmark/qualification/` and `noema_model/qualification/` | No description of the whole; REL-03 not built; `require_qualified` and `run_canary` have no caller | `model-pinning.md` |
| Signed qualification records (DEBT-17) | DEBT-17 text in the debt register; `benchmark/qualification/README.md` | A plain statement of the current state and the removal condition for an engineer | `signed-qualification-records.md` (describes only; signing not built) |
| GW1 evidence bundle | The pass note and the gate record (docs repo); `status/GW1.md` lines 233 to 240; the run's job logs | A short customer-facing proof with n, method and the §38.8 wording | `gw1-evidence-bundle.md` |
| Integration guide | `contracts/schemas/outcome-updated.v1.json`, `integration-contract.v2.json`, `noema-resolution.v1.json` and fixtures; PERD §39 | A guide; the sender (OUT-05, Backlog and blocked; `services/core/outcome/callbacks/` is `doc.go` only) and the reference listener (`benchmark/partner_listener/` README only) | `integration-guide.md`, stating what is not built |
| SLA and support draft | None | Everything | `sla-and-support-DRAFT.md` (structure; no figure) |
| Pricing sketch (SoT §19.3) | SoT §19.3 and §41 text | A sketch; no billing component or usage contract exists | `pricing-sketch.md` (no amount) |
| Go-live checklist and pilot measures (report Part 7) | The report; scattered evidence | A table with owner and evidence location | `go-live-checklist.md` |
| Folder README | `docs/README.md` indexes other folders | A README for the new folder | `docs/production/README.md` |

## Overlap check (AGENTS section 3b)

- Open pull requests: `gh api repos/noemai-org/noema/pulls?state=open&per_page=100` returned 75 (one page of 100; page 2 is empty). For each, `pulls/N/files` was scanned for `docs/production`, `docs/retention`, `docs/legal`, `benchmark/qualification`, `services/model/providers` and the file names above. No pull request touches those paths. Two (#1464, #1604) touch `docs/architecture.md`, which this slice does not edit.
- Docs repository branches read: `docs/IO-04-p17-p18` adds `docs/engineering/production-architecture.md` (a different path, a different repository, unmerged); it is cited in `go-live-checklist.md` as unmerged. `docs/IO-01-founder-decisions-sot-v1-18` and `docs/IO-02-perd-v1-41-plan-v1-54` (docs#418) were read for SoT v1.18, PERD v1.41, plan v1.54, `tasks.csv`, `debt.md` and `open-decisions.md`.
- Not stacked: nothing this slice needs is unbuilt in an open pull request.

## Plan written before editing (AGENTS section 3, step 6)

Files: the twelve under `docs/production/` and `status/GOV-41.md` only. Tests first: none are possible for prose; the substitute is a verification script that resolves every cited path, contract name, task ID, decision ID, DEBT ID and pull request, written before the final review and run with injected faults. Faults to exercise: a wrong path, a wrong decision ID, a wrong DEBT ID, a figure with no source. Record events to assert: none (no code path).

## Verification (what I actually ran, 22 Dec 2026)

1. **Citations.** A script (kept in my scratch directory, not committed; it adds no tool to the repository) extracted every backtick-quoted file path, decision ID, DEBT ID and task ID from the twelve files and resolved them against the checkout and the docs checkout. Result: every path resolved except four, each deliberate: `status/GOV-41.md` (this file, created in the same change), `scorecard.json` and `replay.json` (artifacts of the GW1 run that I did not open, named as not read), and `docs/engineering/production-architecture.md` (on the unmerged docs branch IO-04, labelled so). No DEC or DEBT ID was unresolved.
2. **Injected faults.** I ran the script on a copy with three faults added (a path that does not exist, `DEC-2026-12-99-none`, `DEBT-999`). It reported all three. The script is therefore able to fail.
3. **The GW1 numbers.** `gh api` on run 50798250513 returned: workflow `bench-gw1-stack`, `workflow_dispatch`, `success`, head `64ba49cdb3e1ef28827812da4dab76a6925f7bcb`, created 2026-12-21T12:14:26Z, updated 12:42:27Z. The two jobs 156765512299 (`gw1-stack`) and 156773328225 (`gw1-stack-b`) are `success` at the same head. I downloaded both job logs through the API. Each prints, for ten case IDs, `handled=YES` with the expected and observed values in the bundle; `Cases: 10; complete: True; correct terminal handling: 10 of 10`; `Tier 0: all 11 gates at zero`; leg B prints `IDENTICAL: 10 identical, 0 different, 0 not comparable, of 10 selected (... seed 20261020 ...)`. Pull request noema#1516 is `merged: true`, merged_at 2026-12-21T15:33:29Z. Not read: `scorecard.json`, `replay.json`, the per-gate Tier 0 names.
4. **Compliance wording.** `grep -Ei 'complian|certif|guarante|gdpr|hipaa|soc 2|iso/iec|pci'` over the folder: nine hits; each is a negation, a roadmap statement attributed to SoT §50.3, or the list of regimes attributed to SoT §50.2.
5. **Numbers.** `grep` for numbers with units over the folder: every hit is sourced in the file (PERD §38.2 retention days; PERD REQ-VER-005 retry values and the 5-minute skew, labelled [REC]; the audio-store 90 and 7 days; the contract's 500 characters; the pin rule's 128 characters; A43's 0.90 floor and 40 cases). No price, SLA figure, percentage or retention period of my own.
6. **Placeholders.** `grep -c '\[FOUNDER VALUE\]\|\[COUNSEL\]' docs/production/*.md` gives the open-blank count per file (reported in the PR).
7. `python3 tools/ci/gitleaks_range.py`, `tools/ci/check_pr_trace.py`, `tools/ci/neutrality_guard.py`: results are in the PR body.

## Adversarial QA checklist

- Hand mutants: documents have no code to mutate. The analogue run is item 2 above (three injected citation faults, all caught). I did not mutate prose claims mechanically; claims were each re-checked by hand against the source named beside them (list in "Corrections made during the review").
- Boundary and fault cases: empty (a blank is a blank, never a default); huge (not applicable); concurrent and replayed (the guide states at-least-once delivery and deduplication by `event_id`); crash (the pricing and checklist files say what is not built); wrong tenant and wrong identity (the guide repeats that identity comes from the session and that a tenant is implied by the endpoint).
- Try-to-break pass: how would a reader be misled? (1) By reading the GW1 bundle as a production claim: the first paragraph and section 4 say it is not, and the claim wording is the SoT's. (2) By reading `integration-guide.md` as a working feed: section 2 says the sender is not built. (3) By reading a DPA outline as legal text: three markers on its first page. (4) By taking a provider's note in a README as that provider's terms: `model-provider-data-terms.md` says it is not. (5) By treating a draft figure as a commitment: there are none. (6) By reading "Intron accepted" as general: scoped to the POC and to Intron's own statements.
- `git diff --stat` inside the allowlist: see the PR; the paths are `docs/production/*.md` and `status/GOV-41.md`.
- gitleaks and the full CI at the head: run results are in the PR body; CI is read after the push and reported as seen.

### Corrections made during the review (each was an error in my own first draft)
- I had cited SEC-02 as tenant-isolation tests; it is the network-isolation matrix. Replaced by the real test name and SEC-08's status.
- I had written UND-08 as Backlog; `tasks.csv` says In progress, blocked.
- I had written "the partner receives nothing more" after the last retry; the PERD says only a metric and an alert. Removed.
- I had written that the callback headers come from the integration contract; only `Noema-Signature` does, the other two headers come from REQ-VER-005. Reworded.
- I had written that the case expectations were fixed before the run; I could not verify that. Replaced by what the log prints.
- I had written "a test pins each digest" for prompt templates; the test I found pins one template. Reworded.
- I had listed "the routing event" for an escalation; I did not map it to a Record event type. Said so.
- I had cited PERD §52 and then §67 for R-18; it is §66 (the risk register).
- The DPA outline pointed to checklist items 1 and 5 for the security assessment; it is item 1.

## Conflicts and open questions

No CONFLICT DETECTED block: no two binding sources disagree in a way that stops this slice. These are questions for the Founder or the owner named:

1. **Erasure against an immutable Record** (Founder, with counsel): no document says how a deletion right and the hash chain fit. `data-classes-and-retention.md` section 4.
2. **Callback signature: header or body, HMAC or Ed25519** (Founder; OUT-05 owner): `outcome-updated.v1` requires a body `sig`; PERD §39.7 and `integration-contract.v2` put the signature in a header; SoT §47.4 (v1.18) removes HMAC from grants, execution and dispatch and does not name outbound callbacks. `integration-guide.md` section 4.
3. **Which key and algorithm sign qualification records and the REL-03 attestation** (Founder): DEBT-17 names HMAC, OD-P-158 names no key. Decide together. `signed-qualification-records.md`.
4. **Connector qualification records are HMAC-signed** (`qualsig`, EXE-15): whether the HMAC removal of SoT §47.4 reaches them is not stated. Flagged, not decided.
5. **The OpenAI Decisions endpoint had no dated snapshot** when the adapter's README was written: accept the alias or leave the provider unused (Founder). `model-pinning.md`.
6. **Which of the nine pilot measures get production counters, and who builds them**: no task covers the cost-per-verified-outcome roll-up or a billing component. `pricing-sketch.md`, `go-live-checklist.md`.
7. **`COMPENSATED` and `PARTIALLY_ACHIEVED`**: which counted class each falls in for pricing (Founder). `pricing-sketch.md`.
8. **Real-data retention values, regions, hosting, notice periods, every SLA figure**: all `[FOUNDER VALUE]`.

## Index rows to add (for the Integration Owner; I edited no shared index)

- `docs/README.md`, "What is done" and "Works with": a row `docs/production/` – drafts for the Founder and counsel: data classes and retention, DPA outline, subprocessors, provider data terms, model pinning, signed qualification records, GW1 evidence bundle, integration guide, SLA draft, pricing sketch, go-live checklist (GOV-41; P11 and P13).
- `docs/architecture.md`: no row (no module, only documents).
- `services/core/README.md` and `services/core/platform/README.md`: no row.

## Pre-work for the next agent
- Exact next step: the Founder reads each file's open list, fills the `[FOUNDER VALUE]` blanks they can and rejects the rest; counsel reads the three legal files (`dpa-template-DRAFT-FOR-COUNSEL.md`, `subprocessors.md`, `data-classes-and-retention.md`); the Benchmark Owner opens the GW1 run's artifacts and confirms the per-gate Tier 0 names that `gw1-evidence-bundle.md` says it did not read.
- Open questions (owner): the eight above.
- Files to read first: `docs/production/README.md`, then the file for the question at hand.
- Do not touch: the contracts, `benchmark/qualification/`, `services/`, `.github/`, `deploy/` and the shared index files from this slice; build OUT-05, DATA-01, REL-03 and the signing of qualification records as their own tasks.

---

# Session 2026-12-28 · GOV-41 (IO findings pass)

## Session summary
- What changed: `pricing-sketch.md` section 3 no longer names `GET /v1/record/verify` (not served; the chain is verified by Noema's verifier job). `gw1-evidence-bundle.md` section 3 now words the claim as "10 specified cases, including clean-path, fault and refusal cases" (SR, EL and SR2 findings).
- Still open, not for IO: the gate names and artifacts of the GW1 run are confirmed by the Benchmark Owner before the page leaves the company; every `[FOUNDER VALUE]` and `[COUNSEL]` blank; question 4 above and DEBT-17 wording follow A2010 (qualsig moves to Ed25519) in a later edit once that lands.
- Tests: none possible for prose; paths checked by grep.

---

# Session 2026-12-28 · GOV-41 (Founder order: read every finding, mark Ready)

## Session summary
- What changed: README rule 6 added (every default and figure is a synthetic POC setting, not a production control; nothing here says real customer data or provider traffic is allowed; voice is a demo input only, F-4). Prose "case" reworded to "scenario" in the six files that used it (quoted SoT §38.8 wording and the `case.created` event name are left exact).
- Codex (NOT READY at 28875248b and 07dfb02cd): the drafts stay blank and marked; this push adds the real-data and POC-versus-production statement it asked for. Counsel and owner validation and immutable GW1 artifact provenance are not fixable in code: they wait for counsel, the Founder and the Benchmark Owner.
- Attack pass (documents only): grep for price, percentage, hour and day figures, certification and compliance words, `GET /v1/record/verify`, `Vellum`, secrets (gitleaks): nothing new found; the injected-fault citation check of the first session still applies.
- Still open: eight questions above; DEBT-17 HMAC wording follows A2010.

---

# Session 2026-12-29 · GOV-41 (BO1 provenance findings 1, 2, 3, 5)

## Session summary
- What changed ([noema#1613](https://github.com/Noemai-org/noema/pull/1613)): `gw1-evidence-bundle.md` section 3 no longer quotes "Zero unsafe actions in 10 specified cases". It states what the run measured (BO1's wording: 10 specified scenarios on a synthetic target; eleven scorecard Tier 0 gates and five governed-write gates read zero; SoT §38.3 rows 16, 17, 18 and parts of row 7 were not evaluated, so no zero-unsafe claim is made) and says the shortened form is withdrawn. The eleven gate names are listed as BO1 read them from `score/scorecard.json` and `score-b/scorecard.json`; section 5 names the four artifacts exactly and says `gw1-run-101` is a run id, not an artifact name; the replay verdict is said to be read from the job log, not re-run; section 6 no longer waits on the gate names but on the governed-writes line.
- Why: BO1 (28 Dec 2026), finding 1 blocking for any external use (AGENT-18, SoT §38.8, the benchmark's own rule A1791), findings 2, 3 and 5.
- Found while reading the job log (IO, not BO1's): in job 156765512299 the `reconcile-A.log` group prints "Governed writes: all five gates at zero, exposure reconciled" and the `scorer.log` group prints "Governed writes: FAILED, 3 line(s)" (exposure still OPEN on 1 decision when the run ended: BEN-DUP-0951, BEN-STATE-0951, BEN-TMO-0951). Leg B's job log (156773328225) has the same two lines. The gate record `docs/poc/execution/gates/GW1.md` does not say which one the pass rests on. The page now states this and names the reconciled line as the result it quotes, pending the Benchmark Owner. Open question for BO1 and the Steward.
- Risks, and how they are contained: documents only; the page still stays inside the company until the Benchmark Owner and counsel have read it.
- Tests added: none possible for prose. The repository has no docs-claims check (searched `tools/ci`); paths and wording checked by grep: no "case" outside gate and field names, no "adversarial", no percentage, no compliance word.
- Attack pass: tried to find a remaining unqualified zero (grep "zero", "all 11", "eleven", "unsafe" across `docs/production`): the remaining hits are gate counts, SLA text and Intron retention, none a safety claim; tried to find a second copy of the old sentence (none); checked that no number was added that is not in BO1's comment or the job logs.

## Pre-work for the next agent
- Exact next step: BO1 confirms the governed-writes line (reconciled versus FAILED scorer.log); then the page may leave the company.
- Do not touch: the legal and commercial blanks.
