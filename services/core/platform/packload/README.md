# services/core/platform/packload

Date: 2026-12-06 · Status: built and used by `cmd/core`

## What this is for

Packs (the vertical-specific data: intents, rules, limits, patterns) are data, never code. This package loads a pack through its manifest and verifies everything before any parser sees a byte. `packload.Load(dir, manifest, maxBytes)` reads the manifest, then each listed file, and refuses the whole pack if anything differs from what the manifest pins (hash, path, link, missing or unlisted file, wrong ID). It returns the verified bytes by kind (pack, evidence mapping, reconciliation rules, injection patterns, action graphs, limits, priority routing, recipient matcher data). On any refusal it returns nothing.

## Tasks and requirements

- UND-04 – Schema gate in the model service and again in core – Done (tasks.csv; the code cites "UND-04 wiring slice 1")
- EVD-06 – Event time, ingestion time, strings delimited – Done
- PCK-09 – cited in code for priority routing; tasks.csv's PCK-09 is "acct pack v1 ...", so the link is not confirmed
- PERD: REQ-OPS-003. SoT: INV-14, INV-21, AGENT-13, AGENT-16, SoT section 51. Rulings A320, A333, A510, A544, A579, A644, A664, A695, A710.

## What is done

`packload.go` with error kinds `ErrConfig`, `ErrManifest`, `ErrPath`, `ErrLink`, `ErrFile`, `ErrHash`, `ErrUnlisted`, `ErrID`, `ErrGraph`. Reads through `os.Root`; error text is fixed and never holds a path, digest or content. Manifest versions up to 5 are handled (injection patterns required from 4, recipient matcher from 5). Seven test files cover real files in real directories: changed bytes, symlinks in each position, stray second files, escaping paths, limits, graphs, matcher, priority.

## What is not done

- No signature verification (A320: hash-pinned now, signatures later).
- It parses nothing: the gate, rule-set and mapping parsers are other packages.
- Where a kind belongs is checked by `tools/packcheck`, not here.

## Blockers and constraints

INV-14: names no vertical, folder or file (the manifest does). Packs are loaded as data, never imported (SoT section 51). The size bound has no default. `packs/` is Tier 1.

## What it needs

Nothing for this folder; new file kinds need a manifest version change in `packs/schemas/manifest.v1.json` and `tools/packcheck`.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| `cmd/core` | calls `Load` at start-up | [cmd/core](../../cmd/core/) |
| `platform/trustlimits`, `platform/priorityrouting` | parse the bytes this returns | [trustlimits](../trustlimits/), [priorityrouting](../priorityrouting/) |
| `evidence/recipientmatch`, `evidence/injection` | build from the verified bytes | [evidence](../../evidence/) |
| Packs and manifest schema | the data and its schema | [packs](../../../../packs/) |
| Pack checker | CI side of the same rules | [tools/packcheck](../../../../tools/packcheck/) |
| CI | `core` workflow | [core.yml](../../../../.github/workflows/core.yml) |

## How to run its tests

`cd services/core && go test -count=1 ./platform/packload/`.

## Sources and gaps

Read: old README (kept), file list, import grep, tasks.csv. Not run: tests. The `ErrGraph` name is from the old README.
