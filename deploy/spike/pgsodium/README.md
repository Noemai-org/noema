# deploy/spike/pgsodium

Date: 2026-12-06 · Status: pinned image build and spike checks; now also the Postgres image Compose builds (EXE-08 slice B)

## What this is for

This folder builds PostgreSQL 17.11 with libsodium and pgsodium, and holds the SEC-12 checks T1 to T6 that show Ed25519 receipt verification inside the database works and fails closed. It began as a spike. Compose now builds the `noema-postgres:dev` image from it, and the core and nightly Record-verify CI jobs build it too, so a change here affects the real stack. The folder name still says spike; the Compose comment says moving it is a follow-up.

## Tasks and requirements

- SEC-12 – W2 evaluation of PostgreSQL Ed25519 verification extensions – Done (tasks.csv)
- EXE-08 – W4 database-side verification of receipts with the approved extension – In progress, blocked true (tasks.csv)
- GOV-28 – W1 one Ed25519 signing design – In progress, blocked true (the receipt byte layout here is a placeholder)
- PERD REQs: REQ-AUD-006, REQ-EXE-004; decisions DEC-2026-11-01 D10, D10a; AGENT-14 (OD-P-72)

## What is done

- `Dockerfile` (base image by digest, libsodium from the distro, pgsodium from the pinned archive in `vendor/`), `gen_vectors.py` (RFC 8032 vectors), `run.sh` (T1 to T6, job summary table), `tests/00_setup.sql`, `tests/vectors.sql` (generated; do not hand-edit); workflow `pgsodium-spike.yml`.
- `init.sh` in `deploy/compose/postgres` creates the extension, disables its event triggers and revokes it from PUBLIC (D10a).

## What is not done

- T6 does not test an alert; a superuser or the migration role can still change the control; `now()` stands in for event time; performance was not measured (old README).
- The open-decisions register still lists OD-P-72 (adopt pgsodium) as PROPOSED, while Compose already builds from this folder (ruling A2/A16 per the Compose comment). I did not resolve this.

## Blockers and constraints

- Adoption of a new extension needs approval (AGENT-14); this folder is an input to a Tier 1 database path (`deploy/`).
- Keys in the test vectors are SYNTHETIC. Never hand-edit `vectors.sql`.

## What it needs

- Resolution of the OD-P-72 status; the W1 design (GOV-28) for real canonical receipt bytes.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| deploy/spike | parent | [deploy/spike](..) |
| tests/ | SQL fixtures | [deploy/spike/pgsodium/tests](tests) |
| deploy/compose/docker-compose.yml | builds the Postgres image from here | [deploy/compose/docker-compose.yml](../../compose/docker-compose.yml) |
| deploy/compose/postgres | init script that uses the extension | [deploy/compose/postgres](../../compose/postgres) |
| pgsodium-spike workflow | runs `run.sh` | [.github/workflows/pgsodium-spike.yml](../../../.github/workflows/pgsodium-spike.yml) |
| core workflow | builds the image for database tests | [.github/workflows/core.yml](../../../.github/workflows/core.yml) |
| compose-scripts workflow | builds the image for script tests | [.github/workflows/compose-scripts.yml](../../../.github/workflows/compose-scripts.yml) |
| record-verify-nightly workflow | builds the image | [.github/workflows/record-verify-nightly.yml](../../../.github/workflows/record-verify-nightly.yml) |

## How to run its tests

`docker build -t pgsodium-spike:ci deploy/spike/pgsodium` then `deploy/spike/pgsodium/run.sh pgsodium-spike:ci` (the steps in `.github/workflows/pgsodium-spike.yml`). Needs docker.

## Sources and gaps

- Read: old README (kept below), `run.sh` head, `docker-compose.yml` comment, `compose-scripts.yml`, `core.yml`, `status/EXE-08.md` mentions, the open-decisions register line.
- Not recorded: OD-P-72 final status.

## Reference detail (kept from earlier sessions)

(Original header of 2026-11-01, kept for history: 'Test infrastructure only. Nothing here is adopted.' That is no longer the whole picture; see the sections above.)

It tests checks T1 to T6 of `docs/security/w2-ed25519-extension-evaluation.md` (docs repository, section 7) on the
Postgres major Compose runs today: **17.11 on Alpine**, same digest as `deploy/compose/docker-compose.yml`. The task
text said 16; the Architect confirmed 17.11. The base image is unchanged (Alpine); if pgsodium does not build on it,
the CI log says so and the choice of another base is recorded in the PR.

### Pins (nothing is fetched from github.com, A1036; updated 2026-12-09)

| Input | Pin | How it is checked |
|---|---|---|
| Base image | `postgres:17.11-alpine@sha256:b0f9560a...` | Same digest as Compose; `check_pins.py` enforces a digest |
| libsodium 1.0.22 | Alpine package `libsodium-dev~=1.0.22` | `apk` checks the package against the keys in the pinned base image |
| pgsodium v3.1.11 | `vendor/pgsodium-a8b8a273.tar.gz`, SHA-256 `aee8e6cabf9056c0dc39874d8a7849441a354873b9603e052e9643bb941b4674` | The build checks the hash before unpacking; `tools/ci/test_pgsodium_dockerfile.py` checks the hash and the commit id the archive records |
| GitHub Actions | full commit ids | `check_pins.py` |

To check the archive against upstream, in a clone of pgsodium (the two hashes must be identical):

```
git -c core.autocrlf=false archive --format=tar a8b8a2739bab1f7a07445b1c911e2bd1abf67784 LICENSE Makefile pgsodium.control src extension | tar -xO | sha256sum
tar -xzOf vendor/pgsodium-a8b8a273.tar.gz | sha256sum
```

Limits: the libsodium package revision may change with Alpine's rebuilds, so the library is held to a version, not to bytes. The package mirror is still
fetched at build time, as it was for the compiler. The commit id of pgsodium is a SHA-1 object id.

### Files

- `vendor/pgsodium-a8b8a273.tar.gz`: pgsodium's own source and licence at the pinned commit. Never edit it; a version bump replaces it.
- `Dockerfile`: builds pgsodium against the distro's libsodium, copies only the library and the extension files into a fresh Postgres image.
- `gen_vectors.py`: standard-library RFC 8032 implementation. It asserts RFC 8032 section 7.1 TEST 1 and TEST 2 before it writes `tests/vectors.sql`. Run by hand; CI runs the committed output. Keys are labelled SYNTHETIC.
- `tests/00_setup.sql`: the evaluation's trust model: a key table, a `SECURITY DEFINER` verifier with a pinned `search_path`, and an always-enabled trigger, all owned by a migration role; the runtime role `execution_rw` owns nothing. The receipt byte layout here is a spike placeholder; the real canonical bytes are the W1 design (GOV-28).
- `run.sh`: runs the checks and writes a table to the job summary. Authentication (the trigger refuses a forged receipt) and restriction (the role cannot change the control) are tested separately, and one test shows restriction alone refusing a valid receipt, to keep the two apart.

### Known limits of this spike

- T6 shows the insert fails closed and the writer sees the error. It does not test an alert; the `SECURITY_EVENT` and the DEBT-02 channel are the Controller's (W4).
- A superuser or the migration role can still change the control. That is outside what an extension can address (evaluation, section 3).
- `now()` stands in for the event time in key-validity checks. The W1 design decides which clock.
- Performance was not measured here.
