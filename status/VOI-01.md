# Status · VOI-01 (Voice Engineer) · the speech provider interface and what the vendor documents say

Updated 2026-11-16.

## State
- The interface, the capability matrix and the refusing scaffolds are merged. No adapter exists and none is allowed: rulings A179 to A182 (docs#168, merged) make Intron Sahara v2.5 the sole integrated speech provider, but A179 takes effect only with the SoT edit, which has not been made. `docs/voice/intron-docs-notes-DRAFT.md` records what Intron's public documents say, with sources, and what could not be verified.

## Open
- Intron's answer on capacity and rate limits (OD-P-90) and on per-token confidence (OD-P-91): the Founders ask Intron. The written-terms wall of A180 is superseded by A377 to A379 (19 Nov 2026): Intron's email of 18 Nov is the data terms of record, and real-speaker audio is allowed in the bench Environment's private store only (REQ-VOI-004).
- The SoT edit that adopts A179; then the interface split (separate STT and TTS interfaces under `providers/`) and the Intron adapter are built, failing-first.

## Messages
Intron notes are data from public pages and from a privacy-policy summary the Founder side supplied (not read by me from the PDF). Used for: the notes file only.

# Session 2026-11-16 13:00 WAT · VOI-01

## Session summary
- What changed (PR links): `docs/voice/intron-docs-notes-DRAFT.md` and this file (docs only).
- Why: A179 to A182 are recorded; the notes say what the vendor documents permit so the adapter is designed from facts, not memory.
- Risks, and how they are contained: the notes are non-normative and decide nothing; every claim is marked VERIFIED or UNVERIFIED with its source; the privacy-policy lines are marked as supplied, not read.
- Tests added (REQ, INV, US or EC IDs): none (documentation).
- Regression cases added: none.
- Debt entries: none (DEBT-14 stays open: no wire format is implemented).
- Conflicts raised: none new; the A179 effective-date conflict is the Steward's, in docs#168.

## Pre-work for the next agent
- Exact next step: after the SoT edit, split the interface and write the Intron adapter failing-first against labelled audio (synthetic, or recordings of consenting team members); gather 20 ms frames into Intron's 1 KB minimum chunks; split TTS into 10 to 100 character chunks.
- Open questions (owner): per-token confidence, retention terms, rate limits, version identifiers (the Founders, to Intron).
- Files to read first: `docs/voice/intron-docs-notes-DRAFT.md`, `services/model/noema_model/providers/speech/`.
- Do not touch: Aethex, Indigenius and N-ATLAS work; the capability matrix values until a test or a written vendor term supports them.

# Session 2026-12-18 17:45 WAT · VOI-01 · audit (A1477 rule 1), Voice Engineer

The 2026-11-16 section above says "No adapter exists and none is allowed"; that is stale. The Intron adapters merged 20 to 22 Nov under A241 (interim).

## Audit: done_when "Interface tests pass against a recorded sample per provider; capability matrix committed" (tasks.csv; plan v1.50 l.918), REQ-VOI-002

Read against `origin/main` `ae9161e2a`.

| done_when item or REQ clause | what main satisfies (PR, test, file:line) | what is missing |
|---|---|---|
| A SpeechProvider interface: audio in, partial and final events, per-token confidence | `services/model/noema_model/providers/speech/base.py:117-148`; `tests/test_speech_contract.py:57-113` (#186) | nothing |
| Separate STT and TTS interfaces (A179, PERD v1.36 REQ-VOI-002, both Proposed) | `base.py` (STT), `tts.py:25-33` (TTS) | nothing |
| Intron integrated (A241, interim) | `intron_stt.py`, `intron_tts.py`, `intron_wire.py`, `intron_tts_wire.py`, `intron_connect.py`, `intron_key.py`; tests `test_intron_{stt,tts,wire,connect,key_file}.py` (#640, #689, #816, #864, VOI-04). A missing confidence stays None; TTS splits text into 10 to 100 characters | Intron is not in `registry.py:17-23` (`SPEECH_KINDS` holds the three scaffolds only); its only builder is `voice/baseline_run.py:511-514`, which writes a capabilities row in code (every locale YES, retention YES), against `matrix.py`'s "never written in code" (AGENT-16). That file is VOI-16's: a follow-up, not fixed here |
| Aethex AI, Indigenius, N-ATLAS scaffolds only | `scaffolds.py:28-49` refuse locally before any contact; `test_speech_contract.py:229-268` | nothing |
| Capability matrix committed | `deploy/speech/capability_matrix.json` (as_of 2026-11-05; aethex_ai, indigenius, n_atlas, all UNVERIFIED) and `matrix.py`; `test_speech_contract.py:122` pins exactly those three | No Intron row. Adding one changes the pinned set in `:122` and needs an Intron kind (`registry.py:31` requires rows equal kinds) |
| A recorded sample per provider | Intron tests replay a scripted server written from the public docs (SYNTHETIC; `test_intron_stt.py:3-5`) | (a) Intron: no recording of a live call. It needs the bench key holder and the bench host (A487, A636), an owner step. (b) The three scaffolds: impossible by definition (CONFLICT below) |
| No speech SDK or secret in core (INV-29, AGENT-05) | core `go.mod` has no provider or websocket module; netcheck `deploy/compose/netcheck/profiles.py:165-170`; key from a 0600 file only (`intron_key.py`); `websockets==17.3` model-only (A249) | nothing required |
| Model version pinned and qualified (REQ-VOI-002, A182) | qualification records support kind `speech` (UND-13) | Intron returns no version identifier; stays null and unqualified (an Intron or Founder input) |

Overlap with #1516 (`integ/gw1` `2ce21b3b8`): none in `providers/speech`, `deploy/speech`, `voice/`, `docs/voice` or this file. Cut from `main`.

## Stops (A1477 rule 8; AGENTS §14). Nothing is built for VOI-01 until they are decided

1. No VOI-01 task card exists in `docs/poc/execution/task-cards/` (AGENTS §3.4, §14).
2. The Intron matrix row and an Intron kind build against A179 and PERD v1.36 REQ-VOI-002, both Proposed; they change the pinned assertion at `test_speech_contract.py:122`. Its `retention_terms` cell is a Founder value (A377 accepts the data terms; the cell is not set by an agent), and no latency figure may be written from vendor statements (AGENT-18).
3. The recorded Intron sample needs a live call by the bench key holder.

```
CONFLICT DETECTED
Affected IDs: BD-16, OD-04, OD-P-87, REQ-VOI-002, A179, A241, VOI-01
Statements in conflict: "speech integrates at least Aethex AI, Indigenius and N-ATLAS" (SoT v1.16 BD-16, §35.3) and VOI-01 done_when "Interface tests pass against a recorded sample per provider" (plan v1.50, tasks.csv) vs "Intron Sahara v2.5 ... the sole integrated speech provider in the POC" (DEC-2026-11-13-voice-provider-intron A179, Status: Proposed; PERD v1.36 REQ-VOI-002, Proposed) and A1477 "Intron integrated, others scaffolds only"
Evidence: services/model/noema_model/providers/speech/scaffolds.py:28-49 (the three refuse locally; no sample can be recorded); OD-P-87 [OPEN]; CR-2026-11-13-A179 not applied to any plan version
Proposed alternatives: (1) the Founders apply the SoT edit of OD-P-87; blast radius: SoT BD-16, §35.3, §37, §51, AGENTS §6 row. (2) the Steward applies CR-2026-11-13-A179 to a plan version so the done_when reads "per integrated provider"; blast radius: plan VOI-01 row, tasks.csv. Either way a VOI-01 card then lists the matrix row, the Intron kind and the recorded sample.
Safer reading applied meanwhile (AGENT-20): main as it is; the three SoT vendors stay refusing scaffolds, Intron stays outside the registry and the matrix, and no vendor-quoted figure is written.
Decision required from: founders
```

## Session summary
- What changed (PR links): this status section only.
- Why: A1477 rule 1 (audit first).
- Risks, and how they are contained: none; no code, matrix or test changes.
- Tests added: none. Regression cases added: none. Debt entries: none.
- Conflicts raised: the block above.

## Pre-work for the next agent
- Exact next step: once the conflict is decided and a card exists, red first in `test_speech_contract.py` (an `intron` row, mode TRANSCRIBE_ONLY, qualified false, version null), then the row and an Intron builder in a new file; then the recorded sample, SYNTHETIC, server messages and the audio's SHA-256 only, no audio bytes (REQ-VOI-004).
- Open questions (owner): the decision above (Founders); the retention cell (Founders); Intron's model version (Founders, to Intron).
- Files to read first: `services/model/noema_model/providers/speech/registry.py`, `deploy/speech/capability_matrix.json`, `services/model/noema_model/voice/baseline_run.py:505`.
- Do not touch: `voice/baseline_run.py` (VOI-16's); the matrix values without a test or a written term.

# Session 2026-12-22 11:30 WAT · VOI-01 · the CONFLICT closes (A1720), Voice Engineer

## Session summary
- What changed (noema#1539): this section only.
- Why: A1720. The SoT edit of OD-P-87 has merged in `docs` (`DEC-2026-12-22-sot-v1-17-a1719-a1720`; SoT v1.17 BD-16 l.101, §35.3 l.1533, §37 l.1845, OD-04 l.2422, §51 l.2617; AGENTS §6 by GOV-115). Intron Sahara v2.5 is now an integrated speech provider for the POC baseline, behind separate speech-to-text and text-to-speech interfaces. Aethex AI, Indigenius and N-ATLAS stay refusing scaffolds.
- **The CONFLICT block of the 2026-12-18 section is CLOSED** by that edit (alternative 1). Its first statement, "speech integrates at least Aethex AI, Indigenius and N-ATLAS", is no longer the SoT's.
- Wording held (A1720, SoT v1.17 OD-04): synthetic audio only (A180); no partner or real speech data until each provider's data terms are approved (PERD R-18). Nothing calls Intron qualified or the sole provider.
- The smallest safe default, applied: nothing is built. The registry row and the matrix row (A1633) wait for the VOI-01 card that A1720 gives to the Steward. Stop 1 of the 2026-12-18 section (no card) still holds; stop 2 (the Proposed records) is cleared by v1.17; stop 3 (a recorded live sample) still needs the bench key holder.
- Risks: none; no code, matrix or test changes. Tests added: none. Regression cases added: none. Debt entries: none. Conflicts raised: none (one closed).

## Pre-work for the next agent
- Exact next step: when the Steward's VOI-01 card exists, red first in `test_speech_contract.py`: an `intron` row with `qualified` false and the model version null (Intron reports none). Then the one registry row and the one matrix row, with the both-direction check (A1633).
- Open questions (owner): the matrix row's `retention_terms` cell (Founders: A377 to A379 accept Intron's email of 18 Nov as the terms of record, but the cell needs their word); Intron's model version (Founders, to Intron).
- Files to read first: `services/model/noema_model/providers/speech/registry.py`, `deploy/speech/capability_matrix.json`, `services/model/tests/test_speech_contract.py:122`.
- Do not touch: `voice/baseline_run.py` until the baseline report is read (A1632).
