# packs/schemas

Date: 2026-12-06 · Status: data (JSON Schemas for the fintech pack): 12 tool parameter schemas under `fin/`, the manifest schema and the priority routing schema

## What this is for
Each permitted capability in the fintech pack is offered to callers as a tool. This folder holds the parameter schema of each tool (`fin/`), so the tool facade can publish the same tools to every benchmark arm. It also holds two schemas for pack data: `manifest.v1.json` (the pack manifest) and `priority_routing.v1.json` (the routing table). These are pack schemas, not contracts, and they are data. Terms are in the [SoT glossary](https://github.com/Noemai-org/docs/blob/main/docs/NOEMA_SOURCE_OF_TRUTH.md). The `fin/` folder is data-only and has no README of its own; its 12 files are listed in the rule below.

## Tasks and requirements
- ENV-05 – Remaining adapters (the tool facade needs these schemas) – In progress, blocked true (tasks.csv). The old README says noema#362 was agreed with the Integration Lead.
- PCK-01, PCK-02 – Done (tasks.csv)
- `status/PCK-input-schemas.md` records the first slice (2026-11-10). There is no tasks.csv row of that name.
- BD-08, REQ-CAP-002, INV-12; AGENT-16.

## What is done
The parameter schemas of the fintech pack's tools, one per **permitted** capability (`packs/fintech_v1.json`, `capabilities[].input_schema`, a pack-relative path from `packs/`). The eight prohibited capabilities have none: they offer no tool (BD-08, REQ-CAP-002).

**Rule (noema#362, agreed with the Integration Lead on 10 Nov 2026):** a schema holds only the fields a caller supplies, with `additionalProperties: false`. It never holds the tenant, the principal, or anything Trust or Execution derives (epoch, `created_by_intent`, version tokens, idempotency keys, payload hashes). Identity comes from the session (INV-12). The keys follow the pack's evidence descriptors (`transaction.id`, `account.id`, `case.id`, and the `transaction` key of `switch_event`, `settlement_record` and `beneficiary`); the case writes follow the stand-in's request bodies (`synthetic/mock_case/internal/api/openapi.json`) minus the derived fields.

Pack data, loaded and never imported as code (SoT §51). A change is a pack change, reviewed by a Founder (AGENT-16). Tests: `packs/tests/test_input_schemas.py`.

### Bounds (definition of done 3b, 11 Nov 2026)

Every string input has a `maxLength` and is refused when empty. No string is longer than 1 MiB, the request body bound the mock case already enforces (`synthetic/mock_case/internal/api/server.go`); that is a sanity bound, and a tighter cap on `payload` is a pack decision for the Founders (AGENT-16). A timestamp (`lookup_transaction_history` `from` and `to`) is the committed `common.v1` Timestamp pattern with `maxLength` 30, plus `not: {pattern: "\n"}` because Python's `re` lets `$` match before a trailing newline and ECMA 262 does not. JSON Schema `format` is not used as a validation, since validators do not enforce it by default.

- `fin/` holds one `*.v1.json` per permitted capability: `lookup_transaction`, `lookup_transaction_history`, `lookup_account`, `lookup_beneficiary`, `query_switch_status`, `query_settlement_status`, `reconcile_transaction_state`, `evaluate_sla_status`, `create_escalation_case`, `log_complaint_reference`, `route_to_internal_owner`, `record_investigation_evidence`.
- `manifest.v1.json` is the schema `packs/tests/test_manifest_schema.py` and `tools/packcheck manifest` validate the manifest against. `priority_routing.v1.json` is the schema of [`../fintech/routing/`](../fintech/routing/README.md).

## What is not done
- A tighter cap on `payload` than 1 MiB is a pack decision for the Founders (above); not decided.
- No schema exists for the eight prohibited capabilities, by design.

## Blockers and constraints
- Pack data, never imported (SoT 51). A change is a pack change reviewed by a Founder (AGENT-16). Protected path: `/packs/` in [`.github/CODEOWNERS`](../../.github/CODEOWNERS).
- Schemas hold caller-supplied fields only (rule above).

## What it needs
- Nothing outstanding recorded.

## Works with
| Folder or component | Relationship | Link |
|---|---|---|
| Pack file | `capabilities[].input_schema` points here | [`../fintech_v1.json`](../fintech_v1.json) |
| Tool facade | Publishes the tools | [`../../synthetic/toolfacade`](../../synthetic/toolfacade/README.md) |
| Mock case | Request bodies the case writes follow | [`../../synthetic/mock_case`](../../synthetic/mock_case/README.md) |
| Pack tests | `test_input_schemas.py`, `test_manifest_schema.py` | [`../tests/`](../tests/README.md) |
| Manifest | Validated against `manifest.v1.json` | [`../fintech/manifest.v2.json`](../fintech/manifest.v2.json) |
| CI | `contracts` and `toolfacade` workflows | [`../../.github/workflows/contracts.yml`](../../.github/workflows/contracts.yml), [`../../.github/workflows/toolfacade.yml`](../../.github/workflows/toolfacade.yml) |

## How to run its tests
`python -m unittest discover -s packs/tests` or `make contracts-validate`. Not run in this session.

## Sources and gaps
- Read: the old README (kept above), folder listing, `status/PCK-input-schemas.md` (first lines), tasks.csv, `Makefile`.
