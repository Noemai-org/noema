# docs/voice

Date: 2026-12-06 · Status: five working drafts about the voice study and speech provider (none adopted)

## What this is for
These drafts plan the voice part of the POC: how to record a subset of speakers, how to run field sessions, how to run a first accuracy and latency baseline on the chosen speech provider, and one dependency write-up. They are drafts by the Voice Engineer role. They set no thresholds; the numbers belong to the Founders or the Architect. Terms are in the [SoT glossary](https://github.com/Noemai-org/docs/blob/main/docs/NOEMA_SOURCE_OF_TRUTH.md).

## Tasks and requirements
- VOI-01 – SpeechProvider interface; adapter scaffolds; provider capability matrix – In progress, blocked true (tasks.csv)
- VOI-05 – Voice subset recording plan – In progress (tasks.csv)
- VOI-08 – Field-session protocol ready (OQ-08) – In progress, blocked true (tasks.csv)
- VOI-16 – Voice latency in isolation – In progress, blocked true (tasks.csv)
- REQ-VOI-001, REQ-VOI-004, REQ-VOI-005, REQ-VOI-007, REQ-NFR-003 (cited in the drafts); rulings A377 to A383 (in force once docs#211 merged, per git log).

## What is done
- [`recording-plan-DRAFT.md`](recording-plan-DRAFT.md) (VOI-05), [`field-protocol-DRAFT.md`](field-protocol-DRAFT.md) (VOI-08, turns PERD 45.4 into a checklist), [`intron-baseline-run-plan-DRAFT.md`](intron-baseline-run-plan-DRAFT.md) (VOI-16), [`intron-docs-notes-DRAFT.md`](intron-docs-notes-DRAFT.md) (notes from the provider's public documentation, each marked VERIFIED or UNVERIFIED) and [`opus-agent14-draft.md`](opus-agent14-draft.md) (an AGENT-14 write-up; nothing added, nothing built).

## What is not done
- Every file is marked DRAFT; none is signed or in force. The recording plan is to be filed as a governance document in the `docs` repository and this draft closed (its own text).
- Opus decoding: the POC phone sends PCM16 at 16 kHz (ruling A19), so no codec is added; no decision to add one is recorded.

## Blockers and constraints
- No new dependency without an [OPEN] entry and approval (AGENT-14). Raw audio and data terms follow the rules in the plans (retention, access); no real personal data in the repository (AGENTS section 10). Thresholds are not set by agents (AGENT-16).

## What it needs
- Founder adoption of the plans; PRE-05 and devices for the field protocol (per its text); Intron data terms of record (A377 to A379).

## Works with
| Folder or component | Relationship | Link |
|---|---|---|
| Voice code in the model service | Implements the pipeline the plans use | [`../../services/model/noema_model/voice`](../../services/model/noema_model/voice/README.md) |
| Speech providers | Provider adapters | [`../../services/model/noema_model/providers`](../../services/model/noema_model/providers) |
| Status notes | Task state | [`../../status/VOI-05.md`](../../status/VOI-05.md), [`../../status/VOI-08.md`](../../status/VOI-08.md), [`../../status/VOI-01.md`](../../status/VOI-01.md) |
| Docs overview | Parent | [`../README.md`](../README.md) |

## How to run its tests
No test command found for this folder. Code that cites these drafts (`voice/baseline.py`, `voice/study.py`, `voice/retention.py`) has tests under `services/model/tests` (not run here).

## Sources and gaps
- Read: the opening lines of all five drafts, tasks.csv rows, `git log`.
- Not read: the full body of each draft. Whether the Founders adopted any plan is not recorded in these files.
