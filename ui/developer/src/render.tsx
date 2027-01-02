import { renderToStaticMarkup } from "react-dom/server";
import { CopyContext, str, type Copy } from "./copy.js";
import { DataContext, type PortalData } from "./data.js";
import { ScreenView } from "./screens.js";
import type { Screen, StateName } from "./registry.js";

export interface Theme { name: "dark" | "light"; tokensHref: string; partsHref: string }

/** One whole page document. The title is "Decurrent" plus the screen's name (design 11B); the favicon is the product's. */
export function renderPage(screen: Screen, state: StateName, copy: Copy, data: PortalData, theme: Theme): string {
  const brand = str(copy, "brand.name");
  const title = `${brand} · ${str(copy, `screen.${screen.id}.name`)}`;
  const body = renderToStaticMarkup(
    <CopyContext.Provider value={copy}>
      <DataContext.Provider value={data}>
        <ScreenView screen={screen} state={state} apiVersion={data.apiVersion} reversed={theme.name === "dark"} />
      </DataContext.Provider>
    </CopyContext.Provider>,
  );
  const lang = str(copy, "meta.lang");
  return `<!doctype html><html lang="${lang}" data-theme="${theme.name}"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><title>${escape(title)}</title><link rel="icon" href="/assets/favicon.svg"><link rel="stylesheet" href="${theme.tokensHref}"><link rel="stylesheet" href="${theme.partsHref}"></head><body>${body}${hasForm(screen, state) ? '<script type="module" src="/forms.js"></script>' : ""}</body></html>`;
}
function hasForm(screen: Screen, state: StateName): boolean {
  return state === "normal" && (screen.blocks ?? []).some((b) => b.startsWith("form-"));
}
function escape(s: string): string {
  return s.replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;").replace(/"/g, "&quot;");
}
