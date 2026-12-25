# ui/src

Date: 2026-12-06 · Status: built TypeScript source of the page; only part is mounted

## What this is for

The source of the customer page: React components, small pure helpers and the transport code that fetches an investigation or reads a server-sent event stream. Every response is parsed by a generated contract parser before anything is shown. Pure helpers hold no network access.

## Tasks and requirements

Task rows are from `docs/poc/execution/tasks.csv` in the `docs` repository; `current_status` can lag the code.

- UI-01 – Overlay skeleton embedded in a host page – tasks.csv says In progress, blocked: true
- UI-02 – Clarification and confirmation cards – tasks.csv says In progress, blocked: true
- UI-03 – Evidence panel – tasks.csv says In progress, blocked: true
- UI-04 – Overlay complete – tasks.csv says In progress, blocked: true
- VOI-15 – If G5 passes – tasks.csv says Backlog, blocked: true

- PERD REQs: REQ-UI-001, REQ-UI-002, REQ-UI-003, REQ-VOI-001.
- SoT IDs cited by the code: A187, A207, A275, A433, A446, A479, A491, A515, A516, A19, A97, A191 (named in comments); INV-12, INV-25.

## What is done

- Mounted by `browser.ts`: `overlay.ts` (static shell), `live-conversation.ts` (one conversation from the core's state and events: state first, then the stream after the last event told, the state alone when the stream is refused, for at most 60,000 ms), `sse-reader.ts`, `polling.ts`, `card-flow.ts` with `cards.ts`, `slot-card.ts` and `card-submit.ts` (clarification and confirmation cards bound to server-issued IDs; HTTPS target check), `card-expiry.ts`, `confirmation.ts`, `investigation-client.ts`, `conversation-start.ts` (checks the returned investigation is the one polled, A479), `progress-copy.ts` (labels for backend-issued stages only), `customer-answer.ts`, `transport-limits.ts` (65,536 bytes per response or SSE frame, A446).
- Built and tested, not mounted by `browser.ts`: `reconnect.ts`, `push-to-talk.ts` and `pcm-capture.ts` (16 kHz PCM16 frames of at most 32,000 bytes, a host-supplied maximum recording time), `evidence-panel.ts` and `evidence-access.ts` (audit-only reconstruction view), `verified.ts`.
- `privacy.ts`: a test aid scanner (digit runs, selected leak phrases); not shipped in the page. `tokens.css`: the one palette and type scale. `contract_types/`: generated.

## What is not done

The live wiring of push-to-talk and the evidence panel into `browser.ts` is not done (per the status notes: "The panel is not mounted"). `main.ts` and `shell.ts` are the old static shell and are not the build entry.

## Blockers and constraints

- UI shows only state the backend has verified; no business logic in the UI (AGENTS section 7, PERD §40.1).
- No fabricated state, answer or progress (UI-01). "Verified" appears only for a backend `ACHIEVED` verdict (UI-03). The server message of an error is never shown.
- Never edit `contract_types/` by hand.

## What it needs

Host context (base URL, session token, polling deadline, maximum response bytes, maximum recording duration); core routes.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| Generated types | parsers every response goes through | [ui/src/contract_types/README.md](contract_types/README.md) |
| UI (parent) | build and test | [ui/README.md](../README.md) |
| Unit tests | Node tests of these modules | [ui/test/README.md](../test/README.md) |
| Browser tests | Playwright flows | [ui/browser/README.md](../browser/README.md) |
| Core service | serves the API the page calls | [services/core](../../services/core) |
| CI `ui` | installs, runs `npm test` and `npm run build`, then builds the image | [.github/workflows/ui.yml](../../.github/workflows/ui.yml) |

## How to run its tests

From `ui/`: `npm ci --ignore-scripts && npm test` (builds, runs the Node tests and the Playwright flows; needs Node 22.22.0 from `.nvmrc` and a pre-installed Chrome or Chromium). `npm run typecheck` runs `tsc --noEmit`. The `ui` job in `.github/workflows/ui.yml` runs `npm test` and `npm run build`; `make test` and `make lint` at the repository root run them too.

## Sources and gaps

Read: all module headers and `browser.ts`, `main.ts`, status/UI-*.md. No README existed here before. Import relationships were found by grep of import specifiers.
