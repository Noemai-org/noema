# ui/scripts

Date: 2026-12-06 · Status: built; one build script

## What this is for

`build.mjs` builds the static page into `ui/dist`: it renders the overlay to static HTML with React, writes `dist/index.html` from the template, copies `tokens.css` and bundles `src/browser.ts` to `dist/app.js` with esbuild. `npm run build` runs it after `tsc`.

## Tasks and requirements

Task rows are from `docs/poc/execution/tasks.csv` in the `docs` repository; `current_status` can lag the code.

- UI-01 – Overlay skeleton embedded in a host page – tasks.csv says In progress, blocked: true

- PERD REQs: REQ-UI-001.
- SoT IDs cited by the code: None cited in the file.

## What is done

`build.mjs`. The Dockerfile runs it as `npm run build`; `test/build.test.mjs` and `browser/browser-build.spec.mjs` check its output.

## What is not done

Nothing recorded as missing. No hashing, minification or CDN use is done; no runtime CDN is required.

## Blockers and constraints

No new dependency (AGENT-14): esbuild is pinned at 0.28.2 (approved in noema#696 per status/UI-01.md).

## What it needs

The output folder `dist/` is build output and is not documented as a folder.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| UI (parent) | build and test | [ui/README.md](../README.md) |
| Dockerfile | runs the build in the image | [ui/Dockerfile](../Dockerfile) |
| Build test | checks the output | [ui/test/build.test.mjs](../test/build.test.mjs) |
| CI `ui` | installs, runs `npm test` and `npm run build`, then builds the image | [.github/workflows/ui.yml](../../.github/workflows/ui.yml) |

## How to run its tests

From `ui/`: `npm run build`; `node --test test/build.test.mjs` after it.

## Sources and gaps

Read: `build.mjs`, `package.json`. Not recorded: the bundle size.
