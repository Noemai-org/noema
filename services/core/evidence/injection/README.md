# services/core/evidence/injection

Date: 2026-12-06 · Status: built and tested; the advisory detector is wired into the payload read and `cmd/core`

## What this is for

Enterprise strings (a narration, a beneficiary name, a case note) can carry text that tries to instruct a model. This package matches such strings against a list of patterns kept as pack data, and when one matches it appends a `SECURITY_EVENT` of kind `INJECTION_DETECTED` to the Record. It is a heuristic signal only; the real control is the typed, delimited data block of REQ-CTX-007, which is not built here. `payloadread` calls it on every verified payload read.

## Tasks and requirements

- EVD-06 – Event time and ingestion time; recomputation; strings delimited and capped; advisory detector – Done (tasks.csv); this is slice 2 under ruling A292, patterns per A645
- SEC-07 – Scanners on logs, traces, API output and the Record – In progress, blocked=true
- PERD REQs: REQ-CTX-007 (primary), REQ-SEC-007, REQ-AUD-001. SoT: section 29 (detection is advisory), AGENT-09, AGENT-13, AGENT-16, INV-11, INV-12, INV-14. Benchmark family B6; EC-X02 to EC-X04; US-09.

## What is done

- `Parse(data, "fin.ctx.injection_patterns@2", limits)` loads `packs/fintech/context/injection_patterns.v1.json` strictly (closed object, no repeated member or pattern id, RE2 compile, no pattern that matches the empty string, bounded sizes). The pack file is pinned by SHA-256 in the manifest and loaded through `platform/packload` (`Pack.InjectionPatterns`).
- `Detector.Detect` / `Scan`: findings carry the field name and pattern id only, never text. Values are stripped of control and format characters, whitespace made plain, then cut to the cap before any pattern runs (RE2 is linear time).
- `Screener.Screen` records one event per screen with findings; a Record failure returns `ErrRecord` together with the findings, so the caller must not let it block the read. `RecordRecorder` appends as `core-evidence` through the tenant's evidence login, one transaction per event (EC-E16).
- `cmd/core/compose_injection.go` and `compose_evidence_recorder.go` wire it. Tests: `injection_test.go`, `patterns_a645_test.go`, `record_db_test.go` (database), `event_internal_test.go`.

## What is not done

- The data block, the cap and the stripping applied to a prompt (REQ-CTX-007's control).
- The home of the limits (the 256-character cap and bounds) in configuration is an open question (`status/EVD-06.md`); this package holds none (AGENT-16).
- Detection does not see look-alike letters, other languages or paraphrase; it flags harmless strings (a 64-hex digest or a base64 run of 40 or more characters trips `fin.inj.encoded_blob`; a test pins it). Recall is reported, not gated.
- A pack manifest below version 4 may list no patterns file; `Parse` refuses a missing or empty document, so screening is never silently off (A664, A372).

## Blockers and constraints

- Protected path (CODEOWNERS), Tier 1. Patterns are pack data (INV-14); a built-in minimum would be an Architect decision. The composition must pass the bytes `packload.Load` returned, not re-read the file.

## What it needs

Pack data with `fin.ctx.injection_patterns`; the tenant's evidence login; the limits from configuration.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| `evidence/payloadread` | calls the screener | [../payloadread](../payloadread/README.md) |
| `evidence/reconciler` | reads through payloadread | [../reconciler](../reconciler/README.md) |
| `record/chain` | event append | [../../record/chain](../../record/chain/README.md) |
| Pack data | patterns file | [../../../../packs/fintech/context](../../../../packs/fintech/context/README.md) |
| `cmd/core` | composition | [../../cmd/core](../../cmd/core/) |
| CI | core workflow | [core.yml](../../../../.github/workflows/core.yml) |

## How to run its tests

`cd services/core && go test ./evidence/injection -skip '^TestDB'` (no database); `go test ./evidence/injection` needs the pgsodium PostgreSQL that CI provides.

## Sources and gaps

Read: old README, `detect.go`/`screen.go` headers, grep of importers, tasks.csv. The old line "not yet called from the read path" is stale: `payloadread` calls it. Not recorded: recall figures.
