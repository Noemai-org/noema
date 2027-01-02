import { createElement as h, Fragment, type ReactNode } from "react";
import { Button, Panel, StageList, Table } from "../parts/index.js";
import type { StateWords } from "../parts/index.js";
import type { ScreenContext } from "../registry.js";

/** The words every part says for its states, from the surface's own copy file. */
export const stateWordsOf = (ctx: ScreenContext): StateWords => ({
  loading: ctx.copy.t(ctx.surface, "state.loading"), empty: ctx.copy.t(ctx.surface, "state.empty"), partial: ctx.copy.t(ctx.surface, "state.partial"), stale: ctx.copy.t(ctx.surface, "state.stale"),
  denied: ctx.copy.t(ctx.surface, "state.denied"), refused: ctx.copy.t(ctx.surface, "state.refused"), held: ctx.copy.t(ctx.surface, "state.held"), unknown: ctx.copy.t(ctx.surface, "state.unknown"),
  running: ctx.copy.t(ctx.surface, "state.running"), next: { label: ctx.copy.t(ctx.surface, "state.next"), href: "/" },
});

// A sample console screen: assembled from the shared parts only, every word by key, every state through the parts' own states (E47).
export function consoleSample(ctx: ScreenContext): ReactNode {
  const t = (k: string) => ctx.copy.t("console", k);
  const stateWords = stateWordsOf(ctx);
  const state = ctx.state;
  return h(Fragment, null,
    h(Panel, { title: t("sample.title"), state, stateWords }, h(Table, { caption: t("home.table.caption"), columns: [t("home.table.action"), t("home.table.state")], rows: [], state: "empty", stateWords })),
    h(StageList, { label: t("stages.label"), stages: [], notReached: t("stages.rest"), state, stateWords }),
    h(Button, { label: t("state.next"), href: "/console/sample" }));
}
