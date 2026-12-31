// DPT-01: pre-renders every registered screen to plain HTML (design v3.2 11A: plain HTML first). The portal is a static build, not a service (design 12B).
import { mkdirSync, writeFileSync, cpSync, rmSync } from "node:fs";
import { REGISTRY, ALL_STATES } from "../build/developer/registry.js";
import { renderPage } from "../build/developer/render.js";
import { loadCopy, loadData } from "./load-developer.mjs";

const out = "dist/developer";
rmSync(out, { recursive: true, force: true });
mkdirSync(out, { recursive: true });
cpSync("developer/src/tokens.css", `${out}/tokens.css`);
cpSync("developer/src/parts.css", `${out}/parts.css`);
cpSync("build/developer/forms.js", `${out}/forms.js`);
cpSync("build/developer/forms-core.js", `${out}/forms-core.js`);
cpSync("developer/assets", `${out}/assets`, { recursive: true });
const copy = loadCopy();
const data = loadData();
const theme = { name: "dark", tokensHref: "/tokens.css", partsHref: "/parts.css" };
const dir = (p) => `${out}${p.replace(":requestId", "_")}`;
for (const s of REGISTRY) {
  mkdirSync(dir(s.path), { recursive: true });
  writeFileSync(`${dir(s.path)}/index.html`, renderPage(s, "normal", copy, data, theme));
  for (const st of s.states.filter((x) => x !== "normal")) {
    mkdirSync(`${dir(s.path)}/_state`, { recursive: true });
    writeFileSync(`${dir(s.path)}/_state/${st}.html`, renderPage(s, st, copy, data, theme));
  }
}
void ALL_STATES;
