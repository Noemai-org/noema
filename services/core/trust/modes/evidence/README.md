# trust/modes/evidence

Date: 2026-12-22 · Status: the committed home of capability evidence records (TRU-22); **empty by default**

A capability evidence record (`contracts/schemas/capability-evidence-record.v1.json`, D-25) is committed here as plain data, one file for each capability: `<capability id>.json`. It is the evidence that lets a **real** tenant set `GOVERNED` on that capability; the other way is a recorded Founder waiver (`founder_waiver`, the id of a committed decision record, never free text).

- Empty by default. No record is committed by this change, and no number or threshold is set here: every value of `evidence_to_enter_governed` is the Founders' data (AGENT-16).
- A record counts only when it is committed (`record_committed_in`), labelled `VALIDATED` (a `SYNTHETIC` record satisfies nothing on a real tenant), for this capability, gathered under the pack version, connector and connector qualification tier the capability runs under now, and with every value set. The check is `trust/modes.CheckGoverned`; the source is `orchestrator/portadapters/modesource`.
- Read once at start of the `ops` process and of `modeinit`, from the directory their `NOEMA_OPS_MODE_EVIDENCE_DIR` and `--evidence-dir` name (a deployment mounts this directory read-only). The runtime never writes a record, and a record the core cannot read stops the start.
- Adding a record is a change to this directory, reviewed like any other (Tier 1 path); it is never made by an agent or by the operator who changes a mode.
