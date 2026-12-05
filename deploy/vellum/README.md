# deploy/vellum

Vellum Bank on Apache Fineract (ENV-22; A861, A862; OD-P-161; AGENT-14). Results are labelled "independent open-source core conformance": the safety guarantees never come from Fineract. Everything here is SYNTHETIC. Fineract is run unmodified and never patched, with its own PostgreSQL, tenant `vellum_bank`, and no command layer in front of it. "Vellum" stays out of the core, the model service, the contracts and the migrations (INV-14).

| Path | What |
|---|---|
| `fineract/pin.json` | The pin: version, the SHA-512 of the official source tarball, the signer's fingerprints, the licence read in the pinned source, every base image by digest |
| `fineract/verify_pin.py` | Checks a tarball against the pin and Apache's own published SHA-512 and signature (`--fetch` downloads them from the pinned Apache URLs); run by `.github/workflows/vellum-pin.yml` |
| `fineract/test_pin.py` | The pin's tests: full-length digests, the licence record, no `latest`, no image without a digest, the verifier's behaviour |

**The pin (read on 5 Dec 2026).** Apache Fineract 1.16.1, source release `apache-fineract-src-1.16.1.tar.gz` from `downloads.apache.org`; SHA-512 `5ddc34d5...7c6d7a` equals the file Apache publishes; the `.asc` is a good signature by the release key whose fingerprints are in `pin.json`. The LICENSE in that source is the Apache License 2.0 (`license_file_sha256` in the pin); the NOTICE is hashed beside it. Official Docker Hub tags of `apache/fineract` are commit hashes with no release tag, so the build is from the release source (a Gradle `bootJar` on the pinned JDK, then the pinned JRE image), not from a third-party or unpinned image.
