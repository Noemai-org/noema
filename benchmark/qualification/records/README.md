# benchmark/qualification/records

Date: 2026-12-06 · Status: empty on purpose; no qualification record is committed

## What this is for
One JSON file per qualification run, written by `python -m benchmark.qualification record` and read by `check` and by the model service's configuration check. A record says whether a given provider, model ID and version may be used. A file is named `<provider>__<model_id>__<version>__<qualified_on>.json`. The format is `contracts/schemas/qualification-record.v1.json`.

## Tasks and requirements
- UND-13 – Model-drift canary – In progress, blocked = true per tasks.csv. REQ-INT-006, ruling A17.

## What is done
Only this README (checked with `ls`). The format and the maker live in the parent folder.

## What is not done
No record exists. Interim QUALIFIED needs a complete run, Tier 0 at zero in all five runs, a drift PASS, and pass^k not below the bar. With no baseline record and no founder-set floor, a first qualification is NOT_QUALIFIED and waits for the floor (A17). A NOT_QUALIFIED record is still written and committed: a failed qualification is on file, and a later one revokes an earlier qualification.

## Blockers and constraints
Changes here need both founders (`.github/CODEOWNERS`). A record is never hand-edited: it is recomputable from the scorecard and the run record, and `record.validate_record` refuses a QUALIFIED verdict its own fields do not support. Records are unsigned (DEBT-17). A baseline's own record must be here too (lineage check).

## What it needs
A founder-set floor; scored evidence for a first qualification.

## Works with
| Folder or component | Relationship | Link |
|---|---|---|
| benchmark/qualification | Makes and checks records | [README](../README.md) |
| services/model | Reads records through its own port | [README](../../../services/model/noema_model/qualification/README.md) |
| contract | Record schema | [qualification-record.v1.json](../../../contracts/schemas/qualification-record.v1.json) |

## How to run its tests
No test command found for this folder alone; see the parent README.

## Sources and gaps
Read: the old README, `ls`, CODEOWNERS lines. Not recorded: when the first record is expected.
