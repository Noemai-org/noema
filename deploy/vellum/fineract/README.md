# deploy/vellum/fineract

Date: 2026-12-06 · Status: built: the pin file and its verifier, with tests

## What this is for

Holds the pin for Apache Fineract: version, SHA-512 of the official source tarball, the signer's fingerprints, the licence record, and base images by digest. `verify_pin.py` checks a tarball against it and against Apache's published digest and signature. It is run by CI whenever `deploy/vellum/**` changes.

## Tasks and requirements

- ENV-22 – Vellum Bank on Fineract (A861) – Unassessed (tasks.csv); `status/ENV-22.md` has the pin session
- PERD REQs: REQ-ENV-010; A861, A862, OD-P-161, AGENT-14

## What is done

- `pin.json`, `verify_pin.py`, `test_pin.py` (9 test functions: full-length digests, licence record, no `latest`, no image without a digest, verifier behaviour).

## What is not done

- No build files that use the pin yet.

## Blockers and constraints

- `pin.json` changes only after re-running `verify_pin.py --fetch` (do-not-touch note in `status/ENV-22.md`).
- Fineract is never patched; Noema distributes none of it.

## What it needs

- Network access to the pinned Apache URLs for the `--fetch` check.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| vellum | parent | [deploy/vellum](..) |
| vellum-pin workflow | CI | [.github/workflows/vellum-pin.yml](../../../.github/workflows/vellum-pin.yml) |

## How to run its tests

`python3 -I deploy/vellum/fineract/test_pin.py` (from the workflow).

## Sources and gaps

- Read: file list, `status/ENV-22.md`, workflow lines.
