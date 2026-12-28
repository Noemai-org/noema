# Signed qualification records (DEBT-17)

Date: 2026-12-22 · Status: describes the current state and the removal condition; **signing is not built here** · Task: GOV-41 (P11) · Builds on: DEBT-17, UND-13, OD-P-158, AGENT-28, BD-16

## 1. The current state

A **qualification record** says that one model or speech version (a provider, a model ID and a version) may be used. Today the record is **plain JSON in the repository**, with no signature.

- Format: `contracts/schemas/qualification-record.v1.json`. It binds the record to its evidence by two digests (`scorecard_sha256`, and the drift run's `run_sha256`) and lists the five runs it rests on.
- Maker and lookup: `benchmark/qualification/record.py` (`build_record`, `validate_record`, `check_model`). `validate_record` refuses a QUALIFIED verdict that its own fields do not support. `check_model` refuses any identity that has an invalid record.
- Where records live: `benchmark/qualification/records/`. **It is empty**: no record is committed, so the lookup refuses every identity today.
- Who may change it: both Founders, by `.github/CODEOWNERS` line 21 (`/benchmark/qualification/records/`). One approval from a Founder who did not drive the pull request is enough (A111, A1614, as DEBT-17 states).
- The evidence files themselves (scorecards, drift runs) are **not stored in the repository**, so a record cannot be re-derived from the repository alone.

## 2. Why it is debt

A reviewed pull request could add a record that looks consistent but was made from different evidence, so an unqualified version appears qualified. The consistency checks cannot detect a self-consistent forgery. No test guards that scenario; DEBT-17 says one is to be written with the removal.

How much it matters today: the model service's run-time check that would use the record (`require_qualified`) is **not wired** (`model-pinning.md`, section 2), so no run-time control depends on a record yet. Once it is wired, a forged record would weaken a control on which provider choice rests (BD-16, AGENT-28). No Tier 0 gate or invariant depends on the record. DEBT-17 is **Open**, Tier 1, owner B (the Benchmark Owner, with the Founders), filed 6 Nov 2026 with noema#199.

## 3. The removal condition (DEBT-17, as written)

The records and the baselines are **signed** by a key held outside the benchmark, **or** the evidence bundle is stored and the record is **re-derived and compared in CI**. DEBT-17 names HMAC over canonical JSON with a domain label, "the pattern of ruling A5". The Security Reviewer validates the signing or the re-derivation. A test for a self-consistent forged record is written with the removal.

This document does not build either route. Nothing in `benchmark/` or `contracts/` changes in this slice.

## 4. Questions the removal needs answered

1. **Which key and which algorithm.** DEBT-17 was written when HMAC was the POC's signing design. The SoT now (v1.18, §47.4) moves signing to per-power Ed25519 and removes HMAC from the live authorisation path (grant issuance, execution, dispatch). A qualification record is not on that path, but the pattern DEBT-17 names is HMAC. Whether the removal uses HMAC or Ed25519, and whose key, is a Founder decision. It is the same key question as OD-P-158 (who signs the REL-03 attestation), so the two should be decided together.
2. **Sign or re-derive.** Re-derivation needs the evidence stored somewhere the CI can read, which raises the question of where and for how long (`data-classes-and-retention.md`).
3. **Baselines.** The drift canary's pinned baseline answers are plain files too; the removal must cover them.

## 5. A different record that is already signed

A **connector** qualification record (a connector command's tier A, B or C) is not this record. It is signed: `services/core/execution/connector/qualsig` verifies an HMAC-SHA-256 signature before the tier gate reads the tier, with key files in a directory named by `NOEMA_QUALIFICATION_KEY_DIR` (EXE-15, A1024). Its README says no process loads the key ring yet. Whether the HMAC removal of SoT §47.4 reaches connector records is not stated in the SoT text I read, and I have not decided it. It is flagged for the Founder. DEBT-112 (a third copy of the key-file reader) is about that ring, not about model records.

## 6. For the next engineer

Read `benchmark/qualification/README.md` first, then this file. Do not add a record by hand: make it with `python -m benchmark.qualification record` from a scorecard and a run record, and commit its decision record. Do not weaken `validate_record`.

## Sources

`docs/poc/execution/debt.md` row DEBT-17 (docs repository); `benchmark/qualification/README.md`, `records/README.md`, `record.py`; `services/model/noema_model/qualification/README.md`; `contracts/schemas/qualification-record.v1.json`; `.github/CODEOWNERS`; SoT §47.4 (v1.18, docs branch `docs/IO-01-founder-decisions-sot-v1-18`); `services/core/execution/connector/qualsig/README.md`.
