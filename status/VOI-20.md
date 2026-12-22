# Status · VOI-20 (slice owner under the Integration Owner) · voice, in the lab only, then frozen

Updated 2026-12-22. Branch `feat/VOI-20-lab-voice-gate` (cut from `origin/main` f60475688). Founder decision F-4 (SoT v1.18 §32, §34.4, §37.5, §40.1, §48; PERD v1.41 REQ-VOI-002, REQ-VOI-005; plan v1.54 VOI-10, VOI-16 to VOI-20).

## State
Built: DEBT-15 wiring; VOI-10 as redefined (`voice/session.py`); VOI-17 lab simulation (`voice/simulation/lab.py`); the lab voice gate (`voice/lab_gate.py`, `voice/lab_measure.py`); the freeze guards. **The lab voice gate has NOT been passed or run on real inputs: its outcome today is BLOCKED** (no voice-subset scorecard, no live synthetic-audio run, no real-core latency report; see "Gate run").

## Audit and overlap (AGENTS §3a, §3b)

| done_when item (tasks.csv VOI-20 and the brief) | What `main` satisfied before this PR | Missing, built here |
|---|---|---|
| DEBT-15: guard called at start-up | `providers/speech/guard.py:check_modular_pipeline` and `tests/test_speech_guard.py` (function only). No speech configuration loader; `main.py` never called it | `providers/speech/startup.py`, `voice/startup.py`, call first in `main.create_app` |
| VOI-10: barge-in | `voice/bargein.py` (monitor, `play_until_barge_in`; stand-in, DEBT-24 echo not handled) | session-level "new turn" and stale-turn refusal: `voice/session.py:speak` |
| VOI-10: recovery | none (`degrade.py` is one attempt) | `VoiceSession.listen` restart on fresh audio; turn tokens; slot ledger |
| VOI-10: controlled retry | none; no speech retry budget in any config (`bench/baseline-settings.json` `connections_per_session` is a pacing count of 2 connections, not a retry budget) | bounded retry of listen and of synthesis; `max_attempts` required in the speech config, no value committed |
| VOI-10: degrade to text | `voice/degrade.py` (one attempt), `voice/answer.py` | sticky channel degradation, no further provider call: `VoiceSession` |
| VOI-17 | `voice/simulation/{noise,channel,report}.py` (field-oriented: 3G, five locales) | English-only seeded conditions incl. accent-like: `simulation/lab.py`, `benchmark/voice/lab_conditions.json` |
| Lab gate (REQ-VOI-005) | `voice/field.py` (field gate, cut by F-4), `voice/latency.py`, `voice/baseline.py:build_report` | `voice/lab_gate.py`, `lab_measure.py`, `benchmark/voice/lab_gate.json` |
| Freeze | nothing | `tests/test_voice_freeze.py`, `.gitignore` audio block, README freeze notes |

Overlap: all 70 open PRs listed at start were checked (`/pulls/N/files`); none touches `services/model/noema_model/voice`, `providers/speech`, `benchmark/voice`, `status/VOI-*` or `status/RCV-*` except noema#1539 (`status/VOI-01.md` only). #1607, #1578, #1575, #1570, #1568, #1567, #1464, #1191, #1078 touch `services/model/noema_model/contracts/*` or `understanding/*`, none of which I edit; the one shared file is `noema_model/main.py` (no open PR edits it). Cut from `origin/main`; no stacking. `core-frozen-diff` (coordinator's note): my paths are `.gitignore`, `benchmark/voice/*`, `services/model/*`, `status/VOI-20.md`; no pack, no connector, no `services/core`, no `contracts/`, so the rule does not fire. The CI result is read after push (see the PR).

## Red-first record (each red its own commit, seen failing locally; CI red is not observed, only local)
| Concern | Red commit | Failed at the red | Green commit |
|---|---|---|---|
| DEBT-15 start-up | c8d58b253 | ImportError (`test_speech_startup.py`); 7 failed + 5 errors (`test_main_speech_startup.py`: the service started with voice configured and no known profile) | 53ecb33d0 |
| VOI-10 session | 47ebbd3ca | ImportError (`voice.session` absent) | b128db97f |
| max_attempts in config | 3800ac139 | 19 failed (unknown key `max_attempts`) | bca89ec1f |
| VOI-17 lab sim | 6258a4c34 | ImportError | 7a800d32c |
| Lab gate | 13d03a271 | ImportError | 5d230b4f2 |
| Lab measure | 9a48d2fbf | ImportError | 166c1bc68 |
| Freeze | a72bc9382 | 1 failed (`test_the_gitignore_keeps_audio_out`); six others pin the existing state | b54880661 |
Tests edited with their green (disclosed): the matrix monkeypatch target in `test_main_speech_startup.py` moved to `voice.startup`; the intent-gap table in `test_voice_lab_gate.py` was corrected to the 29-case arithmetic; `test_voice_lab_measure.py` changed with the design correction (unmatched slots, distinct cases). No test was weakened, skipped or deleted.

## What was built, in the order of the brief
1. **DEBT-15.** `assemble_speech(environ)` (voice/startup.py): read `NOEMA_MODEL_SPEECH_CONFIG` (none named = voice off, `app.state.speech = None`), resolve matrix rows, `check_modular_pipeline(NOEMA_PROFILE, rows)`, and only then read credentials and call factories. `create_app` calls it before the harness or any transport. Absent, unknown, mis-cased or padded profile with voice configured refuses (fail closed). Not bypassable: the guard is the only road to a factory (M01, M02, M04, M05 killed) and a structural test pins the order in `create_app`. The core has no speech configuration, so no core change.
2. **VOI-10.** `VoiceSession(provider, *, max_attempts, ...)`: `listen` (restart on fresh audio after TIMEOUT or UNAVAILABLE only, `on_restart` prompt, degrade to TEXT, no further provider call or microphone), `apply_slot` (final turn only, current turn only, once per turn), `speak` (barge-in stops the answer, begins a new turn), `deliver` (synthesis retried under the same bound; text never lost; unmasked digits never sent or retried). Recovery is a restart, not a resume: audio is never kept or replayed (A249). No failover.
3. **VOI-17.** `simulation/lab.py` + `benchmark/voice/lab_conditions.json` (status PROPOSED; clean control, STREET 20 dB, MARKET 10 dB, GENERATOR 5 dB, slower 900 to 950 permille, faster 1050 to 1100 permille, faster plus MARKET 10 dB; seed 20261020 as the suite). English only by provider code, SYNTHETIC only, per-clip seed from base seed, label and condition name. Accent-like is a rate-and-pitch resample and models no real accent.
4. **Lab gate.** `python -m noema_model.voice.lab_gate` (see `benchmark/voice/README.md`); numbers in `benchmark/voice/lab_gate.json`: 95 (§38.2 key slots), 3 points (§38.2 intent), 100% clarified (§38.2, REQ-VOI-003), 1800 ms (§48). Criteria: TIER0_VOICE_SUBSET, TIER0_DEMO_SCRIPT, KEY_SLOT_ACCURACY, LOW_CONFIDENCE_CLARIFIES, INTENT_ACCURACY_GAP, LATENCY_BY_STAGE (REPORTED, never judged), SYNTHETIC_ONLY. FAIL beats BLOCKED beats PASS; missing, malformed, incomplete or not comparable input is BLOCKED (A1473 C3). `lab_measure.py` builds the key-slot document from a final transcript and the script's expected slots (no oracle).
5. **Freeze.** README sections "Frozen" in `voice/README.md` and `providers/speech/README.md`; `tests/test_voice_freeze.py` pins the speech and voice module sets, the three scaffold kinds (none qualified), no `failover` identifier, no audio file in the tree; `.gitignore` audio block.

## Gate run (what could and could not run here)
- Ran: the gate command with no inputs: outcome **BLOCKED**, exit 2, all seven criteria BLOCKED with named reasons (record kept in the scratchpad, not committed). The lab simulation over a synthetic tone under all 7 conditions: 7 clips, manifest digest stable on repeat (e33dece3253d3961).
- **BLOCKED, not run, and why:** TIER0 on the voice subset and the demo script and the text scorecard need the benchmark runner against a core stack (Docker; none here). The key-slot document needs the 29 generated voice cases spoken as synthetic audio by Intron TTS and transcribed by Intron STT (paid live calls and a Founder-approved host list; not made; never re-recorded g1-compile, never ran bench-live-compile). Latency needs the real core in the response stage (`baseline_run.py` uses a stand-in response stage, so a baseline report is `STAND_IN` and BLOCKED). The baseline run also needs the key. No result was fabricated.

## Hand mutants (script in the scratchpad; each applied to the green tree, tests run, tree restored)
40 mutants: guard not called; guard after build; profile defaulting to dev; create_app not assembling; credential read before guard; barge-in ignored; slot from non-final turn; retry of REJECTED; one attempt too many; a failover identifier; duplicate slot re-applied; channel never degrades; synthesis retried on any failure; no restart prompt; stale token accepted; foreign token accepted; text into telemetry; degraded channel still calls provider; unexpected error retried; overlapping listens; lab accepts a team recording; lab seed ignoring condition; lab accepts non-English; lab unseeded; gate ignores a nonzero row; passes an incomplete run; key-slot boundary; intent boundary; stand-in core accepted; zero low-confidence slots passes; acted-on ignored; non-synthetic ignored; BLOCKED over FAIL; latency target `<=`; held-out path read; unmatched counted as low; low slot proceeds; fail-open threshold; second speech kind; unmatched not validated.
Result: **all 40 killed.** Two survived the first run (M22 seed ignoring the condition name, M38 fail-open threshold when no slot is found) and each got a test (`test_the_seed_of_a_clip_depends_on_...`, `test_the_threshold_is_checked_even_when_no_slot_was_found`) and was then killed. A third gap (a forged token for a current non-final turn) got `test_a_turn_that_is_current_but_not_final_...` before the run (M07 killed).

## Adversarial QA checklist (evidence)
- Empty, huge, malformed: empty/odd/silent audio refused; over-limit clip refused before work; empty slot name or value refused; bad `max_attempts` (0, -1, True, 1.5, None, "2") refused; malformed speech config (12 mutations), gate config (10), lab conditions (19), key-slot, latency and scorecard documents (many) each refused or BLOCKED.
- Concurrent, replayed, crash points: two listens at once refused; speak versus listen refused; cancellation mid-listen releases the microphone and leaves channel VOICE; duplicate slot delivery is a no-op; a stale or foreign token is refused; each failed attempt's microphone is closed.
- Wrong tenant / identity: not applicable in the voice package (identity comes from the session at the gateway, INV-12); a token from another session is refused.
- Try to break it: a profile of `BENCH`, `bench `, `bench\n`, `dev\x00`, `test` is refused (property test over 200 random strings: starts only in dev and ci); a speech-to-speech row hidden behind a transcribing one stops the whole start; credential file absent still gives the guard's refusal, not a read; the credential never appears in a message or repr; a wrong-but-confident slot is reported as unmatched, never turned into a clarification; a Tier 0 zero on an incomplete run is BLOCKED; a scorecard claiming all-zero over a nonzero row FAILs; held-out and oracle paths refused by the command.
- Gates run: `mypy --strict` over services/model: no issues in 363 files; `python3 -I tools/lint/run.py`: lint OK; affected tests pass (see PR for the full-suite comparison). gitleaks, `check_pr_trace.py` and `neutrality_guard.py`: see PR body.

## CONFLICT / notes
- No CONFLICT block. Two notes: (1) `providers/llm/profile.py` allows the profile `test` while `guard.py` knows only dev, ci, bench, demo (PERD §65.1); the safer reading is kept: voice configured in profile `test` is refused. (2) "Intent accuracy" has no finer definition in SoT §38.2, so the gate reads it as the scorer's correct-terminal-handling rate and says so in the record.

## Open questions for the Founder / owners
1. `max_attempts` (speech retry bound): no value exists anywhere; the deployer must set it in the speech configuration (required). Which value?
2. The lab conditions (levels, rate ranges) are PROPOSED stand-ins; confirm or replace (Benchmark Owner / Founder).
3. Intent accuracy definition (above).
4. Intron is not a registry kind or matrix row, so the speech configuration cannot name it; adding it needs a pinned model version (A182). Out of this slice.
5. How the text scorecard of the same cases is produced (the runner does not flip a case's channel today).

## Index rows to add (for the IO; I edited none of the shared index files)
- `docs/architecture.md`: voice start-up | `noema_model/voice/startup.py`, `providers/speech/startup.py` | REQ-VOI-006, DEBT-15 | SoT §37.5, F-4.
- `docs/architecture.md`: voice session | `noema_model/voice/session.py` | REQ-VOI-002 | SoT §34.4, §37.5.
- `docs/architecture.md`: lab voice gate | `noema_model/voice/lab_gate.py`, `lab_measure.py`, `simulation/lab.py`, `benchmark/voice/lab_*.json` | REQ-VOI-005, REQ-VOI-007 | SoT §37.5, §38.2, §48.

## Debt
DEBT-15 is closed by this PR once merged (the start-up test exists and passes; the register is the Steward's). DEBT-24 (echo) stays open, out of scope with the field work.

## Pre-work for the next agent
- Exact next step: produce the five gate inputs (needs a core stack and a Founder-approved Intron run), run the gate, hand the record to the deciders.
- Do not touch: `voice/baseline_run.py` provider coupling (DEBT-104), any threshold, `benchmark/voice/parameters.json` (pinned), the freeze set.
