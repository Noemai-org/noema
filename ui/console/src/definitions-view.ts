// UI-08 CONSOLE-5 (REQ-UI-003; A1903; WCAG 2.2 AA): the one definitions file in plain words. A figure's Definition link opens this page at the figure's id.
import { createElement as h, useEffect, useState, type ReactNode } from "react";
import { loadDefinitions, type Definitions } from "./definitions.js";

const WORDS = { COMPUTABLE: "Counted from what Decurrent stores.", COMPUTABLE_WITH_CAVEAT: "Counted from what Decurrent stores, with a caveat the figure states.", NOT_COMPUTABLE: "Not counted: no stored fact gives it, so it says No source." } as const;

export function DefinitionsScreen({ f }: { f: typeof fetch }) {
  const [d, setD] = useState<Definitions | undefined>();
  const [state, setState] = useState<"loading" | "ready" | "failed">("loading");
  useEffect(() => {
    void loadDefinitions(f).then((r) => { if (r.status === "ok") { setD(r.value); setState("ready"); } else setState("failed"); });
  }, [f]);
  useEffect(() => {
    if (!d) return;
    const id = decodeURIComponent(window.location.hash.slice(1));
    const el = id ? document.getElementById(id) : null;
    if (el) { el.scrollIntoView(); el.focus(); }
  }, [d]);
  let body: ReactNode;
  if (state === "loading") body = h("p", null, "Loading the definitions");
  else if (state === "failed" || !d) body = h("section", { className: "console-empty" }, h("h2", null, "The definitions could not be loaded"), h("p", null, "Try again in a moment."));
  else {
    const sections = [...new Set(d.items.map((i) => i.section))];
    body = h("div", null, sections.map((s) => h("section", { key: s, "aria-labelledby": `sec-${s}` }, h("h2", { id: `sec-${s}` }, s),
      h("dl", { className: "console-defs" }, d.items.filter((i) => i.section === s).map((i) => h("div", { key: i.id, className: "console-def" },
        h("dt", { id: i.id, tabIndex: -1 }, i.name), h("dd", null, i.definition, h("br"), h("span", { className: "console-sub" }, WORDS[i.computability]))))))));
  }
  return h("main", { id: "main" }, h("h1", null, "Definitions"), h("p", { className: "console-sub" }, "Every figure on the dashboard and the analytics is counted as written here. Numbers come from Decurrent's stored records, never from logs."), body);
}
