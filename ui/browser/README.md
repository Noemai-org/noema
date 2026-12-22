# ui/browser

Date: 2026-12-06 · Status: built Playwright browser flows (local synthetic servers); real-core flows are opt-in

## What this is for

These are the end-to-end browser tests of the built page, run with Playwright on a pre-installed Chrome or Chromium. They load the built `dist` assets from a local static or fault server and, after every flow, run a DOM privacy scan and a local axe WCAG A/AA scan. They prove the page shows only backend-issued state and survives real HTTP faults.

## Tasks and requirements

Task rows are from `docs/poc/execution/tasks.csv` in the `docs` repository; `current_status` can lag the code.

- UI-01 – Overlay skeleton embedded in a host page – tasks.csv says In progress, blocked: true
- UI-02 – Clarification and confirmation cards – tasks.csv says In progress, blocked: true
- UI-03 – Evidence panel – tasks.csv says In progress, blocked: true
- UI-04 – Overlay complete – tasks.csv says In progress, blocked: true
- VOI-15 – If G5 passes – tasks.csv says Backlog, blocked: true

- PERD REQs: REQ-UI-001, REQ-UI-002, REQ-UI-003, REQ-VOI-001, REQ-AUD-003.
- SoT IDs cited by the code: A275, A479, A491, A515, A516 (named in test titles).

## What is done

- Static and accessibility: `overlay.spec.mjs`, `accessibility.spec.mjs`, `accessibility-flow.spec.mjs` (with the helper `flow-a11y.mjs`), `android-emulation.spec.mjs` (Pixel 5 profile, not a webview), `browser-build.spec.mjs`.
- Flows: `polling-overlay.spec.mjs`, `card-actions.spec.mjs`, `real-ui-failures.spec.mjs` (503, malformed JSON, wrong content type, oversized body, closed socket against `test-support/ui-failure-server.mjs`).
- Voice: `voice-capture.spec.mjs`, `voice-host.spec.mjs` (synthetic microphone and in-memory sink).
- Opt-in against a real core, skipped without credentials: `real-investigation.spec.mjs`, `evidence-real-access.spec.mjs`.

## What is not done

No test here runs against a physical Android device. The real-core specs have not been run in this repository's recorded history (status/UI-01.md, UI-03.md say they are skipped without dedicated synthetic role credentials).

## Blockers and constraints

Playwright's config (`ui/playwright.config.mjs`) fails without a browser at `/usr/bin/google-chrome` or `/usr/bin/chromium`. The axe scan is automated only; manual WCAG and device acceptance are separate. No network fetch of a browser.

## What it needs

A pre-installed Chrome or Chromium; for the real-core specs, a core and synthetic role credentials.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| UI (parent) | build and test | [ui/README.md](../README.md) |
| Test support | local contract and fault servers | [ui/test-support/README.md](../test-support/README.md) |
| Browser-stack | opt-in stack run | [ui/browser-stack/README.md](../browser-stack/README.md) |
| Playwright config | the runner config | [ui/playwright.config.mjs](../playwright.config.mjs) |
| CI `ui` | installs, runs `npm test` and `npm run build`, then builds the image | [.github/workflows/ui.yml](../../.github/workflows/ui.yml) |

## How to run its tests

From `ui/`: `npm test` (runs `npm run build`, the Node tests, then `playwright test`). `npx playwright test browser/<file>` runs one file after `npm run build`.

## Sources and gaps

Read: file list, first test titles, `playwright.config.mjs`, status/UI-*.md. Not read line by line.
