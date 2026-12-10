# ui/browser-stack

Date: 2026-12-06 · Status: built; one opt-in smoke spec against a running stack

## What this is for

This holds the Playwright spec that checks the deployed overlay in the running Compose stack. It runs only when the stack job supplies `NOEMA_UI_URL` (a loopback address); it never substitutes a local test server.

## Tasks and requirements

Task rows are from `docs/poc/execution/tasks.csv` in the `docs` repository; `current_status` can lag the code.

- UI-01 – Overlay skeleton embedded in a host page – tasks.csv says In progress, blocked: true

- PERD REQs: REQ-UI-001.
- SoT IDs cited by the code: A388.

## What is done

`shell.spec.mjs` (checks the deployed shell exposes its message control without inventing an answer, then runs the DOM privacy and axe scans). Its config is `ui/playwright.stack.config.mjs`, which throws unless `NOEMA_UI_URL` is a loopback http URL and a browser is installed.

## What is not done

It is not real-stack, US-01, physical Android or G1 evidence (status/UI-01.md). The workflow step in `bench-g1-stack.yml` prints NOT RUN when the config file is absent.

## Blockers and constraints

Explicit opt-in only (A388). Loopback URL only. A skipped run is not a pass.

## What it needs

A running stack with the `ui` service, `NOEMA_UI_URL`, and a pre-installed browser.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| UI (parent) | build and test | [ui/README.md](../README.md) |
| Stack config | Playwright configuration | [ui/playwright.stack.config.mjs](../playwright.stack.config.mjs) |
| CI `bench-g1-stack` | runs the step | [.github/workflows/bench-g1-stack.yml](../../.github/workflows/bench-g1-stack.yml) |

## How to run its tests

From `ui/`: `NOEMA_UI_URL=http://127.0.0.1:8082 npx playwright test -c playwright.stack.config.mjs` (the form the workflow step uses; the stack must be running).

## Sources and gaps

Read: the config, `shell.spec.mjs` header, the workflow step, status/UI-01.md. The task is tied through status/UI-01.md ("synthetic stack browser smoke").
