# ui/overlay

Date: 2026-12-06 · Status: documentation only; the overlay code is in `ui/src`

## What this is for

This folder holds the written acceptance material for the customer overlay: the physical Android webview checklist and the host interface of push-to-talk capture. The overlay itself is built from `ui/src` and `ui/index.html`; no code lives here.

## Tasks and requirements

Task rows are from `docs/poc/execution/tasks.csv` in the `docs` repository; `current_status` can lag the code.

- UI-04 – Overlay complete – tasks.csv says In progress, blocked: true
- UI-01 – Overlay skeleton embedded in a host page – tasks.csv says In progress, blocked: true
- VOI-15 – If G5 passes – tasks.csv says Backlog, blocked: true

- PERD REQs: REQ-UI-001, REQ-VOI-001.
- SoT IDs cited by the code: POC-FR-11; SoT §18.4; A515, A516, A19, A97.

## What is done

- `ANDROID-WEBVIEW-CHECKLIST.md`: the steps to record a physical Android run (status: not run).
- `VOICE-CAPTURE.md`: how a host renders `PushToTalk` (`onPcm`, `maxRecordingMs`, PCM16 mono 16 kHz, frames of at most 32,000 bytes). The earlier README of this folder described the first skeleton and said no voice was wired; its still-true facts are in `ui/README.md`.

## What is not done

The physical Android webview run (UI-04) and the live voice sink (VOI-15) are not done. Neither document records a result.

## Blockers and constraints

Never record bearer tokens, raw responses or personal data in checklist evidence. Capture code must not log or persist audio.

## What it needs

A physical device, a real core and synthetic account; a production maximum recording duration.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| UI | the page these documents describe | [ui/README.md](../README.md) |
| Push-to-talk source | the component | [ui/src/push-to-talk.ts](../src/push-to-talk.ts) |
| Voice package | the model service side | [services/model/noema_model/voice/README.md](../../services/model/noema_model/voice/README.md) |
| CI `ui` | installs, runs `npm test` and `npm run build`, then builds the image | [.github/workflows/ui.yml](../../.github/workflows/ui.yml) |

## How to run its tests

No test command found in this folder; the flows it describes are tested under `ui/browser` (see `ui/browser/README.md`).

## Sources and gaps

Read: the old README (replaced: it described a skeleton with no routes), both documents' first lines, status/UI-04*.md.
