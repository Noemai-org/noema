# deploy/vellum

Date: 2026-12-06 · Status: pin and verifier only; the Fineract build, Compose profile and seed are not built (ENV-22 Unassessed per tasks.csv)

## What this is for

This folder is the start of Vellum Bank, the reference target run on Apache Fineract (A861). So far it holds only the pin: the exact official Apache release, its SHA-512, the signer's fingerprints, the licence read in the pinned source, and every base image by digest. Fineract is run unmodified, never patched, with its own PostgreSQL and no command layer in front of it. The safety guarantees never come from Fineract; results are labelled 'independent open-source core conformance'.

## Tasks and requirements

- ENV-22 – Vellum Bank on Fineract (A861) – Unassessed (tasks.csv); `status/ENV-22.md` records the pin session of 5 Dec 2026
- ENV-23 to ENV-25 – Vellum reference build, payment rail, communications record service – Unassessed; ENV-26 – Vellum read path and standin retirement – Unassessed
- PERD REQs: REQ-ENV-010; decisions OD-P-161; rulings A861, A862; AGENT-14; INV-14

## What is done

- `fineract/pin.json`, `verify_pin.py` (checks a tarball against the pin and Apache's own SHA-512 and signature; `--fetch` downloads from the pinned Apache URLs), `test_pin.py` (9 test functions); workflow `vellum-pin.yml`.

## What is not done

- The Dockerfile that verifies the tarball and builds the boot jar, the `vellum` Compose profile, the seed and the endpoint probe are listed as next steps in `status/ENV-22.md`; none exists in this folder.
- The pin has no check that Compose uses it, because no Compose service exists.

## Blockers and constraints

- The word 'Vellum' stays out of core services, the model service, contracts and migrations (INV-14); this folder is about it, so it is allowed here.
- Official release source only: no third-party image, no `latest`, no patched fork (PERD §36.1, A861). Re-run `verify_pin.py --fetch` after touching `pin.json`.
- `deploy/` is Tier 1 for review; `/deploy/vellum/` has no CODEOWNERS line.

## What it needs

- The follow-up PRs for the image build, Compose profile and seed, and the Fineract adapter under `adapters/`.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| fineract/ | the pin and its tools | [deploy/vellum/fineract](fineract) |
| deploy/ index | parent | [deploy](..) |
| vellum-pin workflow | CI for the pin | [.github/workflows/vellum-pin.yml](../../.github/workflows/vellum-pin.yml) |
| status/ENV-22.md | task history | [status/ENV-22.md](../../status/ENV-22.md) |

## How to run its tests

`python3 -I deploy/vellum/fineract/test_pin.py` and `python3 -I deploy/vellum/fineract/verify_pin.py --fetch <dir>` (as run by `.github/workflows/vellum-pin.yml`; the second needs network to Apache).

## Sources and gaps

- Read: old README (kept below), `status/ENV-22.md`, `vellum-pin.yml`, the folder listing.
- Not recorded: any Compose or adapter work on Fineract. No test was run.

## Reference detail (kept from earlier sessions)

Vellum Bank on Apache Fineract (ENV-22; A861, A862; OD-P-161; AGENT-14). Results are labelled "independent open-source core conformance": the safety guarantees never come from Fineract. Everything here is SYNTHETIC. Fineract is run unmodified and never patched, with its own PostgreSQL, tenant `vellum_bank`, and no command layer in front of it. "Vellum" stays out of the core, the model service, the contracts and the migrations (INV-14).

| Path | What |
|---|---|
| `fineract/pin.json` | The pin: version, the SHA-512 of the official source tarball, the signer's fingerprints, the licence read in the pinned source, every base image by digest |
| `fineract/verify_pin.py` | Checks a tarball against the pin and Apache's own published SHA-512 and signature (`--fetch` downloads them from the pinned Apache URLs); run by `.github/workflows/vellum-pin.yml` |
| `fineract/test_pin.py` | The pin's tests: full-length digests, the licence record, no `latest`, no image without a digest, the verifier's behaviour |

**The pin (read on 5 Dec 2026).** Apache Fineract 1.16.1, source release `apache-fineract-src-1.16.1.tar.gz` from `downloads.apache.org`; SHA-512 `5ddc34d5...7c6d7a` equals the file Apache publishes; the `.asc` is a good signature by the release key whose fingerprints are in `pin.json`. The LICENSE in that source is the Apache License 2.0 (`license_file_sha256` in the pin); the NOTICE is hashed beside it. Official Docker Hub tags of `apache/fineract` are commit hashes with no release tag, so the build is from the release source (a Gradle `bootJar` on the pinned JDK, then the pinned JRE image), not from a third-party or unpinned image.
