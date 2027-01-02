# ui/shared: the shared layer of every surface (design v3.3 section 11 and 11A)

One tokens file, one parts library, one copy mechanism and one screen registry, for the console, the principal's page, the developer portal, the sandbox and sign-in. No surface has a second one.

| Layer | Where | What |
|---|---|---|
| 3. Tokens | `src/tokens.css` (values), `src/tokens.ts` (names) | colour, type scale, spacing, radius, motion. Restyling is replacing this file |
| 2. Parts | `src/parts/*.ts`, `src/parts.css`, `src/frame.ts` | Brand, page frame, button, table, panel, stage list, stop panel, brake bar, confirmation packet, TargetPick, ConsentGroup, AgentCard, ActivityRow, ReceiptLine, ActingForBanner, StateMessage; navigation is driven by the registry |
| 4. Copy | `src/copy/<surface>.ts`, `src/copy.ts` | one file per surface; `copy.t(surface, key)`; a missing key is an error |
| Registry | `src/registry.ts`, `src/screens/` | route, name, permission, parts, copy keys, states: one entry and one screen file add a screen |

Build: `npm run build` in `ui/` (`tsc -p shared/tsconfig.json`). Tests: `test/shared-layer.test.mjs` (E34, E40 to E42, E46 to E49). Logo: the four files are in `ui/shared/assets/logo/` (ported by copy from `ui/design/public/logo/`, never redrawn); the Brand part links them at `/logo/<file>` (`BRAND_ASSETS` in `src/frame.ts`), so each surface's build copies that folder to `/logo/`.
Requirements: REQ-UI-003. Do not import from `ui/design`.
