# tools/packcheck

Date: 2026-12-06 · Status: built and in CI; the pack checker (validate and manifest commands)

## What this is for

A pack is the data file set that tells the core what a domain's intents, policies, capabilities and action graphs are. Packs are data, never code (SoT section 51). `packcheck` checks a pack before it is loaded: the shape, the references, the predicates, the graphs, the routing and the file manifest. The pack authors and CI call it; the core does not import it. It is one code path (`checks.py`) for the command line, the tests and CI.
- Units (A946, N18): a pack whose `schema_version` has major 2 or 3 (`has_units_contract`, which compares the major as text and never converts it to an integer) that has a Quantity slot and no `units[]` fails check `units`. A pack.v1 is not refused (the gate keeps its transitional check for pack.v1 only; debt entry in `status/UND-19-n18.md`). Tests: `test_pack_units.py`.

## Tasks and requirements

- PCK-02 – packcheck validate (schema, references, predicate type-checking, freshness, risk class, template coverage) – tasks.csv says Done
- PCK-04 – Action Graph verification; a flat list fails packcheck – tasks.csv says Done
- PCK-05 – Convergence windows for every reconciled fact pair; a missing window fails packcheck – tasks.csv says Backlog (the recon-rules check exists in `checks.py`; the row is not marked Done)
- PCK-07 – Neutrality guards and the pack checker (N10, N11) – tasks.csv says Unassessed
- PCK-01 – Fintech pack v1 (the pack this checks) – tasks.csv says Done
- AMB-05 – Clarification timeout and resume (the clarification-times check, A808) – tasks.csv says Backlog, blocked
- PERD REQs: REQ-CAP-001, REQ-AG-001, REQ-AG-002, REQ-RES-005. SoT: 15.4, BD-08, REQ-CAP-002 (prohibited capabilities).
- Rulings cited in the code: A333 and A510 (manifest), A377 (roles), A544 (trust routing), A808 (clarification times).

## What is done

- Template keys (A1974, UND-07; 2026-12-24). Beside the required `<outcome_id>/<classification>` keys and their parts, a locale file may hold `<outcome_id>/<state>` for each state the pack's `explanation_advice` names, even when no reconciliation rule produces it yet, and `<node_id>/REJECT_<REASON>` for an intent node that has no outcome. Both are allowed and neither is required. Example: `pack.meta.out_of_scope/REJECT_OUT_OF_SCOPE/advice_do`.
- The questions that ask a person to choose (AMB-02, AMB-03, A1971; 2026-12-24). A locale file may hold a text for each `disambiguation.options_key` and each `attribute_order[].question_key` the pack names, and for no other such key. None is required: a question with no text is handed off. Example: with `"options_key": "syn.clarify.options"` in the pack, `"syn.clarify.options": "Which one do you mean?"` is allowed.
- Filler words (AMB-03; REQ-AMB-005): `disambiguation.answer_words` may hold no word the schema's own description names as one that denies or doubts (`not`, `or`, `maybe`), because a filler word is ignored in an answer. Another word that denies, or one of another language, is the pack review's to find; check name `disambiguation`.
- `python tools/packcheck validate [--conformance] [--templates-required] <pack.json>`: exit 1 on any problem. Checks include: schema, references, capabilities, predicates (parse and type-check), graphs, routing, reason-code namespaces, the `understanding` block and `matcher_ref`, write-when, slot questions, disambiguation, and the conformance caps.
- Graphs load as `action-graph.v2.json` and must be a graph, never a list of endpoints (PCK-04; DEC-2026-10-31 D9): every root names a node; every non-root node has an incoming edge; every node has a postcondition; every WRITE node has a precondition; a graph of more than one node is connected.
- Read capabilities (CAP-01, A1949; 2026-12-24): an evidence source that names a `read_capability` names a declared one that is not prohibited, has no side effect and carries `limits.circuit_breaker`; check name `read_capability`. A source may name none.
- Roles (A377, interim): `ROLE:<role>` in an approver requirement or trust profile must name one of the four roles (customer, ops, approver, audit); check name `roles`.
- Assurance (BEN-39 P8; A1557; OD-P-232 open): a policy rule whose params carry `required_assurance` has the effect CONFIRM, names `STEP_UP` and one `enums.v4` `actor_kind`; an `actor_kind` without it is refused; check name `assurance`. No pack sets one (`test_required_assurance.py`).
- `python tools/packcheck manifest <manifest.json> [<pack-dir>]` (PCK-02, A333): fails on a changed SHA-256, a missing file, an unlisted file of a listed kind, a graph named by the pack but not pinned (or the reverse, A510), an id the manifest names that the file lacks, and a path that escapes the pack folder. Schema is `packs/schemas/manifest.v1.json`.
- `trust_routing` (A544): `validate` reads `limits/trust_limits.json` next to the pack and checks the routing it names is the pack's own (escalation reasons, clock phases, freezes, anchors, no duplicate routes). It checks no value for being right.
- `clarification_times` (A808): the three clarification times must keep the order expiry-option < dormancy < expiry, and expiry must not exceed 259200000 ms (72 hours). The values are the pack's.
- `predicate.py` parses and type-checks predicates.
- Tests: `test_packcheck.py`, `test_predicate.py`, `test_manifest.py`, `test_priority_routing.py`. Each crafted bad pack in `packs/fixtures/bad_packs/` (74 files at last count) names the check that must fail. `test_manifest.py` also holds the INV-14 guard that bans a hard-coded evidence-mapping id in core Go.

## What is not done

- The Go predicate evaluator (T6.1) must pass the same corpus. The old README listed this as open; I found no file in `services/core` that records it as done. Not confirmed either way.
- The old README said "#59 adds the `understanding` and `matcher_ref` checks; they are not on main until it merges". That is stale: `check_understanding` is in `checks.py`. It is removed.
- `--templates-required` exists in `__main__.py`; `status/PCK-02.md` says enforcement on the real pack moves to EXP-04, which is not recorded as finished.

## Blockers and constraints

- Packs are data, never code (SoT section 51); grammar and corpus are in `contracts/predicates/`.
- Conformance packs skip only the presence rules for the `understanding` block.
- `/packs/` and `/contracts/` are protected paths in `.github/CODEOWNERS`. `tools/packcheck` itself is not listed there, but the contracts workflow depends on it.
- Standard library plus `jsonschema` from the pinned `tools/contracts` environment (no new dependency, AGENT-14).

## What it needs

- The pack and schemas under `packs/`.
- The `.venv-contracts` environment that `make contracts-validate` builds from `tools/contracts/requirements.lock`.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| `packs/` | The data it checks (fintech, conformance, fixtures) | [packs](../../packs) |
| `packs/fixtures/bad_packs` | Crafted bad packs, one per check | [bad_packs](../../packs/fixtures/bad_packs) |
| `contracts/predicates` | Predicate grammar and shared corpus | [predicates](../../contracts/predicates) |
| `tools/contracts` | Provides the Python environment and validators | [README](../contracts/README.md) |
| `Makefile` | `make contracts-validate` runs packcheck on packs | [Makefile](../../Makefile) |
| `contracts.yml` | The CI workflow that runs it | [contracts.yml](../../.github/workflows/contracts.yml) |

## How to run its tests

From the Makefile (`contracts-validate`), inside the `.venv-contracts` environment:

```
python -m unittest discover -s tools/packcheck -p 'test_*.py'
python tools/packcheck validate packs/fintech_v1.json
python tools/packcheck manifest packs/fintech/manifest.v3.json
```

I did not run them.

## Sources and gaps

Read: the old README, `__main__.py`, a scan of `checks.py`, the `Makefile`, `status/PCK-02.md`, the tasks.csv rows. Gap: the full list of checks in `checks.py` was not read line by line. tasks.csv says PCK-05 is Backlog although a recon-rules check exists in the code.

**The texts of a confirmed write (TRU-07, A1967; 2026-12-24).** `schemas/packet_labels.v3.json` is version 2 plus the optional member `confirmed`: for each write that is not governed and that a rule of the pack asks a person about, `on_approve`, `on_decline`, `reason_code` and `connector_tier`, all four required. packcheck refuses an entry for a capability the pack does not declare, a prohibited one or a governed one, a reason code or a tier with no label in the same file, and a text that reads as a code. Without an entry the core has no packet to show, so it refuses the approval and writes nothing. A 2.0 file stays valid; no pack holds the member yet. SYNTHETIC example: `"confirmed": {"syn.cap.log_reference": {"on_approve": "The reference is recorded", "on_decline": "Nothing is recorded", "reason_code": "syn.reason.needs_confirmation", "connector_tier": "B"}}`.
