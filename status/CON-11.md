# Session 2026-12-05 · CON-11 · the Action Connector contracts (IL)

## Session summary
- What changed (PR links): `action-connector.v1`, `connector-mapping.v1` and `qualification-record.v2` (schemas, fixtures, inventory rows, migration note, generated Go and Pydantic types). Red first: commit `1d4edaa5` held the fixtures and no schema, and `validate.py` failed on it ("no schema of that name"); the next commit adds the schemas.
- Why: REQ-CAP-007 and REQ-OPS-006 (PERD v1.32 §26, §39.5; A853; plan row CON-11, due Sat 5 Dec).
- Risks, and how they are contained: the shapes are PERD §26 and §39.5 as written. Members the PERD does not name are the smallest that close a message: `schema_version`, `operation` and `kind` on every message; the `corrections` and `effect` shapes; `transport_class` values (TIMEOUT, CONNECTION_RESET, SERVER_ERROR, UNPARSEABLE); the `describe` member names and enums (dedup scope, per-original rule, finality, clock); the mapping's operation members and its closed header list; the record's `missing_guarantees` codes and `kit_run_sha256`. EL confirms or replaces them before the runtime (EXE-09) reads them; a change before the first reader is not a new major.
- Tests added (REQ-CAP-007, REQ-OPS-006; INV-34, INV-37, INV-38): 9 in `tools/contracts/test_action_connector_contracts.py`, plus 38 fixtures (the valid and invalid sets that `validate.py` reads). 6 hand mutants of the schemas killed (an Authorization header allowed, the tier A rule dropped, a time on NOT_YET_KNOWN, an apply result dropped, a host in a path, the signature optional).
- Regression cases added: none (new contracts).
- Debt entries: none.
- Conflicts raised: none. One naming point: `qualification-record.v2` is the connector record while `qualification-record.v1` is the model record; the plan names it so, and a test pins v1 and keeps the two from validating each other's documents.

## Pre-work for the next agent
- Exact next step: EL reads the member list above; EXE-09 (the runtime) and CAP-06 (the registry load) read these contracts. The registry-load check owns what JSON Schema cannot compare: `dedup_window_seconds` above `retry_horizon_seconds`, the signature, and staleness.
- Do not touch: `qualification-record.v1.json` (its bytes are pinned).

# Session 2026-12-05 WAT · CON-11 · IL
- noema#1182's `contracts` job was red: `tools/codegen/shape_refusals.json` did not list the new shape-invalid fixtures (Codex P2). Regenerated with `shape_refusals.py --write` (516 fixtures; `--check` and `validate.py` pass locally; CI is the proof for the byte-for-byte tests, which fail on this Windows checkout).

# Session 2026-12-05 WAT · CON-11 · IL (A864)
- The connector record is `connector-qualification-record.v1`; `transport_class` gains `SILENCE`; describe`s `consistency` is replaced by `status_read` (`READ_YOUR_WRITES`, or `EVENTUAL` with `lag_bound_seconds`, shape from noema#1195). Red commit first; regenerated Go, Pydantic and `shape_refusals.json`. The one local failure left is the v1 byte-for-byte check, which fails on this Windows checkout (CRLF); CI is the proof.

# Session 2026-12-05 WAT · CON-11 · IL · A884, A886, A887
- `subject_ref` required on FindEffectRequest and ApplyRequest; tier B rule and NO_AUTHORITATIVE_ABSENCE; mapping paths are relative templates; 408 and 5xx on apply can only be TRANSPORT_UNKNOWN.
- Consumers to merge this head once: noema#1166, #1198, #1199, #1207, #1209.

## 2026-12-08 · IL · attestations on the connector qualification record (A1020, A1031)
- Optional `attestations`, minor version 1.1: stands_for, attested_by, attested_at, expires_at. A record with one is tier B or C.
- Decided (A1041): `FINALITY_UNKNOWN` is not attestable; an expired attestation drops the command to tier C, checked when the command is evaluated. Merges after G1.
- Not done: that check in the evaluator; the kit accepts no attestation (BO).
