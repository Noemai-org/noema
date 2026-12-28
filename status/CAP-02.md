# Status · CAP-02 (Core Engineer 1) · compensation declared per capability, with the A647 contracts

Updated 2026-11-25. Plan task CAP-02: owner C1+AG; REQ-CAP-004; Needs PCK-02 (Done). Rulings A631, A647, A650 (interim, `DEC-2026-11-24-architect-rulings-a644-a656`).

## State: pull request noema#963; the recon-rule schema round (A659) red pushed (`d708ad42`), green below. CAP-02 is not Done until merged evidence.

## Session 2026-11-24 · CAP-02

### Session summary
- What changed (PR links): noema#963. `capability-descriptor.v2.json`; `pack.v1` (`tenant_zone`, `$ref` to v2); `intent-node.v1` (`action_graph`); regenerated Go and Pydantic models and `shape_refusals.json`; the fintech pack and the three conformance packs and the pack fixtures migrated; the fintech manifest re-pinned; packcheck checks `compensation`, `tenant_zone`, `graph_link`; the Go registry (`execution/registry`, V1 to V2, compensation rules); `contracts/INVENTORY.md` and `contracts/README.md`.
- Why: A647 settles the vocabulary conflict of CAP-02 (the PERD enum against the contract's free string and the pack's `none_required` and `not_applicable`).
- Risks, and how they are contained: (1) `pack.v1` changes in place; every pack in the repository is migrated, none outside is known. (2) The pack file's hash changed, so `fintech/manifest.v1.json` is re-pinned: the benchmark pins the pack by that hash, so **the pack hash of any run before this PR is not the pack hash after it** (the Architect/BO to note before G1). (3) `log_complaint_reference` and `record_investigation_evidence` now declare `ESCALATE_ONLY`: the descriptors change, behaviour does not (nothing reads `compensation` at run time yet).
- Tests added (REQ-CAP-004, REQ-DATA-002, BD-08): see contracts/README.md.
- Conflict raised: none open. The recon-rule window name was A647 `window_seconds` against #949's `convergence_window_seconds`; A659 settles it as `convergence_window_seconds`.

## Pre-work for the next agent
- Exact next step: read the red CI job of noema#963, push the green, answer the recon-window question once the Architect rules.
- Do not touch: `capability-descriptor.v1.json`.

## Session 2026-11-25 · CAP-02, the recon-rule schema and the write_when link

### Session summary
- What changed (PR links): noema#963. `recon-rule-set.v1.json` (new; the shape of the pack's rules file; `convergence_window_seconds` required from rule-set version 2 and not allowed in version 1), its fixtures, regenerated Go and Pydantic models, `INVENTORY.md`, `README.md`; packcheck `check_recon_rules` (run by the manifest check on the listed rules file) and `check_write_when_link` (a node whose action graph writes carries a `write_when`, SR's request on noema#935).
- Why: A659 (a `recon-rule-set.v1.json` schema in this PR that requires the window; EL's PCK-05 aligns the data), A664 (this PR lands last of the pack PRs and only re-pins).
- Risks, and how they are contained: (1) The schema is conditional on `version`, so the fintech rules file (version 1, no window) validates unchanged and `main`'s loader, which refuses an unknown member, still reads it. A version 2 file with windows loads only once #949 is on `main`. (2) The window-equals-smaller-freshness-limit check (A641, OD-P-107) is NOT built: it needs the entity-to-source link of the evidence mapping. (3) No threshold is set here: no window value is in any pack file (AGENT-16); the fixture value is a test value.
- Tests added (REQ-RES-005, REQ-CAP-001): `tools/contracts/test_recon_rule_set.py`, `ReconRuleSet` and `WriteWhenLink` in `test_packcheck.py`, `ReconRulesFile` in `test_manifest.py`, fixtures `{valid,invalid}/recon-rule-set`.
- Regression cases added: none (contracts and pack data; no benchmark case applies).
- Debt entries: none new.
- Conflicts raised: none.

### Pre-work for the next agent
- Exact next step: after #910, #964 and #965 merge, merge `main` and re-pin the manifest (`sha256sum packs/fintech_v1.json`); read CI; ask SR; both Founders once.
- Open questions (owner): who writes the equality check of A641 once PCK-05's rules v2 data exists (Architect: C1 as packcheck owner, or EL with PCK-05).
- Do not touch: `capability-descriptor.v1.json`; `packs/fintech/recon_rules/rules.v1.json` (PCK-05's).

## Session 2026-12-18 17:31 WAT · CAP-02 · audit (A1477 rule 1), Voice Engineer

### Audit: done_when "All four declare compensation; negative fixtures fail packcheck" (REQ-CAP-004)

Read against `origin/main` `ae9161e2a`. #963 merged at `28df49d8` (27 of 27 checks success; contracts job https://github.com/Noemai-org/noema/actions/runs/45660526813/job/139368831437). CON-10 (#1162, #1203) carried the same rule into `capability-descriptor.v3.json`.

| done_when item | what main satisfies (PR, test, file:line) | what is missing |
|---|---|---|
| The three values NONE_REQUIRED, INVERSE_CAPABILITY, ESCALATE_ONLY in the descriptor contract | `contracts/schemas/capability-descriptor.v2.json` and `v3.json` (`compensation.enum`; required for every allowed capability); 7 invalid fixtures `contracts/fixtures/invalid/capability-descriptor.v2/*` (#963) | nothing |
| The four POC writes declare compensation | `packs/fintech_v1.json`: `create_escalation_case` NONE_REQUIRED, `log_complaint_reference` ESCALATE_ONLY, `route_to_internal_owner` NONE_REQUIRED, `record_investigation_evidence` ESCALATE_ONLY; the 8 prohibited capabilities declare none. Tests `tools/packcheck/test_packcheck.py:1125`, `:1132`, `:1139` | nothing |
| packcheck refuses a REVERSIBLE or COMPENSABLE capability with none declared | `tools/packcheck/checks.py:211`; test `test_packcheck.py:1156` | nothing (see mutant M5) |
| packcheck refuses an IRREVERSIBLE capability that declares anything but ESCALATE_ONLY | `checks.py:214`; test `test_packcheck.py:1147` | nothing |
| An inverse capability is registered, not prohibited, not itself | `checks.py:216-223`; tests `test_packcheck.py:1164`, `:1172` | nothing |
| A prohibited capability declares none and has no adapter (A647, BD-08) | `checks.py:205-208`; `services/core/execution/registry/registry.go:85`, `:139`; test `test_packcheck.py:1179` | nothing |
| Negative fixtures fail packcheck | 7 contract-level invalid fixtures plus the 6 negative packs built in `class Compensation` (the PCK-02 style) | nothing for the done_when; standalone negative pack files only if SR reads "fixtures" as files |

**Verdict: the done_when is met on main by #963.** Nothing is built for CAP-02. The `State` line above (2026-11-25) is stale; `tasks.csv` status is the Steward's.

### Adversarial QA (run on `ae9161e2a`, `python3 -m unittest tools.packcheck.test_packcheck -k Compensation`)

| mutant (in `checks.py`) | result |
|---|---|
| M1 the IRREVERSIBLE rule off (`:214`) | caught |
| M2 the prohibited-inverse rule off (`:222`) | caught |
| M3 the prohibited-declares rule off (`:206`) | caught |
| M4 the inverse-is-itself rule off (`:218`) | caught |
| M5 the missing-compensation rule off (`:211`) | **survives**: the schema refuses the pack first, and the test accepts either refusal. The pack is still refused; packcheck's own branch is unobserved. Follow-up only if SR asks. |
| M6 the inverse-not-registered rule off (`:220`) | caught |

### Overlap with #1516 (`integ/gw1` `2ce21b3b8`)
`packs/fintech_v1.json` overlaps: gw1 adds `reverse_failed_debit`, `refund_unmatched_charge` (both IRREVERSIBLE, ESCALATE_ONLY) and `place_dispute_hold` (COMPENSABLE, ESCALATE_ONLY); all pass the rules. `checks.py`, `test_packcheck.py` and the descriptor schemas do not overlap. This status-only change is cut from `main`.

### Notes for the Architect (not CAP-02 changes; no pack value is changed, AGENT-16)
1. "All four POC capabilities": the PERD does not list them; read here as the four allowed writes above.
2. `create_escalation_case` is COMPENSABLE with NONE_REQUIRED. REQ-CAP-004 allows it, but RCV-04 asks a G2 partial failure to end "in the declared compensation or an escalation"; with NONE_REQUIRED there is nothing to execute. Whether COMPENSABLE may declare NONE_REQUIRED is a pack decision.
3. `contracts/schemas/outcome-definition.v1.json:64` carries a second, free-text `compensation`; the pack's five outcome definitions say `none_required`, including two whose capabilities declare ESCALATE_ONLY. A second source of one fact; owner OUT/CON.

### Session summary
- What changed (PR links): this status section only.
- Why: A1477 rule 1 (audit first, build only what is missing).
- Risks, and how they are contained: none; no code, contract or pack changes.
- Tests added: none. Regression cases added: none. Debt entries: none. Conflicts raised: none.

### Pre-work for the next agent
- Exact next step: the Steward reads this table against the done_when; SR decides whether M5 needs a packcheck-only negative case.
- Open questions (owner): notes 2 and 3 above (Architect).
- Files to read first: `tools/packcheck/checks.py:198`, `tools/packcheck/test_packcheck.py:1125`.
- Do not touch: `capability-descriptor.v1.json`; the pack's compensation values.
