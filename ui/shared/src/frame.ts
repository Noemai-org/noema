import { createElement as h, type ReactNode } from "react";
import type { Copy, Surface } from "./copy.js";
import { BrakeBar, Brand, type BrakeStatus, type PartState } from "./parts/index.js";
import type { ScreenEntry } from "./registry.js";

// The page frame, the navigation and the brake bar are parts driven by the registry (design v3.3 11A), so the layout can be reshaped in one place. The frame draws the Brand part on every screen and a screen
// cannot omit it or add a second (11B); the page title is "<screen name> · Decurrent", from the copy file.

/** The one source of the logo: the assets of ui/shared/assets/logo, served at these paths. A later logo change replaces those files and nothing else. */
export const BRAND_ASSETS = { logo: "/logo/decurrent-logo.svg", logoReversed: "/logo/decurrent-logo-reversed.svg" } as const;
export const HOMES: Readonly<Record<Surface, string>> = { console: "/console", person: "/person", developer: "/developer", sandbox: "/sandbox", signin: "/signin" };

export interface Session { permissions: readonly string[] }
export interface BrakeData { status: BrakeStatus; count: number }

const allowed = (e: ScreenEntry, s: Session): boolean => e.permission === null || s.permissions.includes(e.permission);

/** The navigation: the registry's own entries for this surface that the session may use, in the registry's order. Reordering or removing navigation is a registry edit. */
export function Navigation(p: { registry: readonly ScreenEntry[]; surface: Surface; session: Session; copy: Copy; current: string }): ReactNode {
  const items = p.registry.filter((e) => e.surface === p.surface && e.nav && allowed(e, p.session));
  return h("nav", { className: "ds-nav", "aria-label": p.copy.t(p.surface, "frame.nav") }, h("ul", null, ...items.map((e) => h("li", { key: e.route }, h("a", { className: "ds-link", href: e.route, "aria-current": e.route === p.current ? "page" : undefined }, p.copy.t(p.surface, e.nameKey))))));
}

export interface FrameProps { registry: readonly ScreenEntry[]; surface: Surface; session: Session; copy: Copy; current: string; title: string; brake?: BrakeData; children?: ReactNode }

export function PageFrame(p: FrameProps): ReactNode {
  const t = (k: string) => p.copy.t(p.surface, k);
  const name = t("brand.name");
  return h("div", { className: "ds-frame", "data-surface": p.surface },
    h("title", null, `${p.title} · ${name}`),
    h("header", { className: "ds-header" }, h(Brand, { home: HOMES[p.surface], logoSrc: BRAND_ASSETS.logo, logoReversedSrc: BRAND_ASSETS.logoReversed, name, surface: t("brand.surface") }),
      p.brake ? h(BrakeBar, { status: p.brake.status, count: p.brake.count, label: t("brake.label"), words: { on: t("brake.on"), off: t("brake.off"), finishing: t("brake.finishing"), settled: t("brake.settled") }, stopLabel: t("brake.stop"), stopHref: `${HOMES[p.surface]}/stop` }) : null),
    h(Navigation, { registry: p.registry, surface: p.surface, session: p.session, copy: p.copy, current: p.current }),
    h("main", { className: "ds-main" }, p.children));
}

export interface RenderInput { registry: readonly ScreenEntry[]; route: string; copy: Copy; session: Session; state?: PartState; data?: unknown; brake?: BrakeData }

/** Renders one route through the registry. No access and no such page are one answer (the same page, said once): the person learns nothing of which it was. */
export function renderScreen(i: RenderInput): ReactNode {
  const entry = i.registry.find((e) => e.route === i.route);
  const surface: Surface = entry?.surface ?? surfaceOfRoute(i.route);
  if (!entry || !allowed(entry, i.session)) {
    const t = (k: string) => i.copy.t(surface, k);
    return h(PageFrame, { registry: i.registry, surface, session: i.session, copy: i.copy, current: "", title: t("frame.not-found"), brake: surface === "console" ? i.brake : undefined },
      h("p", null, t("frame.not-found")), h("a", { className: "ds-link", href: HOMES[surface] }, t("frame.not-found.next")));
  }
  const state = i.state ?? "normal";
  return h(PageFrame, { registry: i.registry, surface, session: i.session, copy: i.copy, current: entry.route, title: i.copy.t(surface, entry.nameKey), brake: surface === "console" ? i.brake : undefined },
    entry.render({ copy: i.copy, state, data: i.data, surface }));
}

function surfaceOfRoute(route: string): Surface {
  const first = route.split("/")[1];
  return first === "person" || first === "developer" || first === "sandbox" || first === "signin" ? first : "console";
}
