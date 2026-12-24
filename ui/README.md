# ui

Date: 2026-12-06 · Status: thin customer page built and served as static files; live flows are host-driven and only tested locally

## What this is for

This is the customer-facing page and its tests. It is deliberately thin: it shows only what the core has verified and issued, never computes a state, and never shows anything on the PERD §40.1 "Never shown" list. A host page supplies the session and the API origin; the page then polls an existing investigation or starts a conversation, shows progress and a customer answer, and holds disabled or unmounted controls for features not yet integrated. It is built to static files and served by nginx.

## Tasks and requirements

Task rows are from `docs/poc/execution/tasks.csv` in the `docs` repository; `current_status` can lag the code.

- UI-01 – Overlay skeleton embedded in a host page – tasks.csv says In progress, blocked: true
- UI-02 – Clarification and confirmation cards – tasks.csv says In progress, blocked: true
- UI-03 – Evidence panel – tasks.csv says In progress, blocked: true
- UI-04 – Overlay complete – tasks.csv says In progress, blocked: true
- UI-05 – Benchmark inspector – tasks.csv says Backlog, blocked: true
- UI-06 – Benchmark inspector complete – tasks.csv says Backlog, blocked: true
- UI-07 – Approval card with the full packet – tasks.csv says Unassessed
- VOI-15 – If G5 passes – tasks.csv says Backlog, blocked: true
- CON-03 – Codegen to Go and Pydantic – tasks.csv says Done, blocked: false

- PERD REQs: REQ-UI-001, REQ-UI-002, REQ-UI-003, REQ-UI-004, REQ-UI-005, REQ-API-001, REQ-VOI-001.
- SoT IDs cited by the code: INV-12, INV-25, PERD §40.1 and §40.4; POC-FR-11, POC-FR-17; AGENT-15.

## What is done

- `index.html` (strict Content Security Policy: scripts, styles and connections to its own origin), `scripts/build.mjs` (esbuild 0.28.2 bundle `dist/app.js`, static render of the overlay, tokens copied), `Dockerfile` (Node 22.22.0 build, then nginx-unprivileged on port 8082 with `/healthz`), `nginx.conf` (adds `frame-ancestors 'none'`).
- Folders, one README each: [src](src/README.md), [overlay](overlay/README.md), [inspector](inspector/README.md), [bench](bench/README.md), [browser](browser/README.md), [browser-stack](browser-stack/README.md), [test](test/README.md), [test-support](test-support/README.md), [scripts](scripts/README.md), [src/contract_types](src/contract_types/README.md). `test/support` is covered in the test README.
- The built entry point is `src/browser.ts`: it hydrates the overlay and exports `configureOverlay(context)` for the host. It starts a conversation, follows it from the core's state and events, shows the clarification and confirmation cards, takes the person's reply and shows the answer (2026-12-24). Push-to-talk and the evidence panel exist as tested modules but `browser.ts` does not import them.

## What is not done

- The live journeys (`browser/live-journeys.spec.mjs`) run against a scripted contract server, not the core.
- Live routes and the real-core runs: the opt-in tests that need a real core (`browser/real-investigation.spec.mjs`, `browser/evidence-real-access.spec.mjs`) need dedicated synthetic credentials and are skipped without them (status/UI-01.md, status/UI-03.md). No run against a real core is recorded here.
- Physical Android webview acceptance is not run; the checklist is `overlay/ANDROID-WEBVIEW-CHECKLIST.md`. The Pixel 5 emulation is not a webview.
- No voice sink exists, so push-to-talk is disabled in the shipped page; `ScriptProcessorNode` replacement is tracked debt (overlay/VOICE-CAPTURE.md).
- The evidence panel is unmounted; the benchmark inspector and benchmark view (`inspector/`, `bench/`) are empty; the approver card and tier views (UI-07) are not started.
- `src/main.ts` is an older static shell that the build does not use (`scripts/build.mjs` bundles `src/browser.ts`).

## Blockers and constraints

- UI shows only state the backend has verified; no business logic in the UI (AGENTS section 7, PERD §40.1).
- Identity is never in a request body (INV-12). A confirmation answer leads to a fresh Trust evaluation, not a grant (INV-25). Cards use only server-issued IDs; the clock on the device never decides expiry.
- No secrets or tokens in the bundle; the host supplies the bearer and origin and the UI never stores or logs them. No `console.log`.
- No new dependency without an [OPEN] entry (AGENT-14); esbuild 0.28.2 was approved in noema#696 and axe in A252 as recorded in `status/`.
- `.github/CODEOWNERS` has no line for `ui/`; the contracts it reads are under the protected `/contracts/`.

## What it needs

A host page or route that provides `configureOverlay` its context; core routes for live flows; a voice sink; dedicated synthetic credentials for the opt-in real-core tests; a physical Android run; production values for the polling deadline and maximum recording time (the code supplies no default).

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| Core service | serves the API the page calls | [services/core](../services/core) |
| Contracts | schemas the parsers come from | [contracts/README.md](../contracts/README.md) |
| Codegen | generates `src/contract_types` | [tools/codegen/README.md](../tools/codegen/README.md) |
| Compose | runs the `ui` service on port 8082 | [deploy/compose/docker-compose.yml](../deploy/compose/docker-compose.yml) |
| CI `ui` | installs, runs `npm test` and `npm run build`, then builds the image | [.github/workflows/ui.yml](../.github/workflows/ui.yml) |
| CI `bench-g1-stack` | opt-in stack browser checks (`browser-stack/`) | [.github/workflows/bench-g1-stack.yml](../.github/workflows/bench-g1-stack.yml) |
| Model service | receives PCM audio only via the core, once a voice route exists | [services/model/README.md](../services/model/README.md) |

## How to run its tests

From `ui/`: `npm ci --ignore-scripts && npm test` (builds, runs the Node tests and the Playwright flows; needs Node 22.22.0 from `.nvmrc` and a pre-installed Chrome or Chromium). `npm run typecheck` runs `tsc --noEmit`. The `ui` job in `.github/workflows/ui.yml` runs `npm test` and `npm run build`; `make test` and `make lint` at the repository root run them too.

## Sources and gaps

Read: `package.json`, `index.html`, `scripts/build.mjs`, `Dockerfile`, `nginx.conf`, `src/browser.ts`, `src/main.ts`, status/UI-*.md, tasks.csv, `git log`. tasks.csv says UI-01 to UI-04 are In progress; the code has a working local flow for each but with no real-core evidence, consistent. Not recorded: the test count or a current CI result.
