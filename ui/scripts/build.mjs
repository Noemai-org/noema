import { cpSync, mkdirSync, rmSync } from "node:fs";
import { readFileSync, writeFileSync } from "node:fs";
import { createElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { Overlay } from "../build/js/overlay.js";
import { build } from "esbuild";

rmSync("dist", { recursive: true, force: true });
mkdirSync("dist", { recursive: true });
const template = readFileSync("index.html", "utf8");
const app = renderToStaticMarkup(createElement(Overlay));
writeFileSync("dist/index.html", template.replace("<!-- OVERLAY -->", app));
cpSync("src/tokens.css", "dist/tokens.css");
await build({
  entryPoints: ["src/browser.ts"],
  outfile: "dist/app.js",
  bundle: true,
  format: "esm",
  platform: "browser",
  target: ["es2022"],
  define: { "process.env.NODE_ENV": '"production"' },
});

// UI-08: the operator console is its own bundle and host, separate from the customer overlay (design note 3): its own page, script and style in dist/console. It shares only the one tokens file.
mkdirSync("dist/console", { recursive: true });
writeFileSync("dist/console/index.html", readFileSync("console/index.html", "utf8").replace("<!-- CONSOLE -->", "<p>Loading the console</p>"));
cpSync("src/tokens.css", "dist/console/tokens.css");
await build({
  entryPoints: ["console/src/main.ts"],
  outfile: "dist/console/app.js",
  bundle: true,
  format: "esm",
  platform: "browser",
  target: ["es2022"],
  define: { "process.env.NODE_ENV": '"production"' },
});
