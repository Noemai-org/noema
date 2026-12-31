# ui/developer

The developer portal and its docs (DPT-01, DPT-02; REQ-DPT-001, REQ-DPT-002). A static build, not a service (design v3.2 section 12B). Dark by default (unified spec 3.8).

## Layers (design v3.2 section 11A)

| Layer | Where |
|---|---|
| Data and behaviour | `src/data.ts`, `data/*.json`, `scripts/gen-developer-data.mjs` (the schema browser is generated from `contracts/schemas`) |
| Parts and layout | `src/parts/`, `src/blocks.tsx`, `src/screens.tsx`, `src/parts.css` |
| Tokens | `src/tokens.css` (the only file with a colour or a size) |
| Copy | `copy/developer.json` (the only file with a word) |
| Registry | `src/registry.ts`: one entry per screen |

## Run

```bash
cd ui && npm ci && npm run build && node --test test/developer-portal.test.mjs
```

`npm run build` writes every screen, and every non-normal state of it, to `ui/dist/developer`.

## Tests

`ui/test/developer-portal.test.mjs`: E34, E40, E41, E42, E45 (stages), E46, E47, E48, E49.

## Not done

See `status/DPT-01.md`.
