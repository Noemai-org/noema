// UI-08 CONSOLE-5 (REQ-UI-003; WCAG 2.2 AA; A1901 item 1, A1903): the dashboard. What needs attention, today against the same part of the previous period, the safety strip, capabilities by mode and the connectors, each figure the
// backend's own with its definition one link away. A page that cannot be loaded says so and shows nothing; a lost connection keeps the last verified page and says so; an empty day says `No data`, never zero.
import { createElement as h, useCallback, useEffect, useRef, useState, type ReactNode } from "react";
import { loadDashboard, type Dashboard } from "./dashboard.js";
import { BarChart } from "./charts.js";
import { CompareTile, DefinitionLink, Tile } from "./figures-view.js";
import { clockTime } from "./session.js";

type Props = { f: typeof fetch; refreshSeconds: number; refreshKey: number };

function Section({ id, title, children }: { id: string; title: string; children?: ReactNode }) {
  return h("section", { "aria-labelledby": id, className: "console-section" }, h("h2", { id }, title), children);
}

export function DashboardScreen({ f, refreshSeconds, refreshKey }: Props) {
  const [d, setD] = useState<Dashboard | undefined>();
  const [state, setState] = useState<"loading" | "ready" | "failed" | "signedOut" | "gone">("loading");
  const [lost, setLost] = useState(false);
  const seq = useRef(0);
  const load = useCallback(async (initial: boolean) => {
    const mine = ++seq.current;
    if (initial) setState("loading");
    const r = await loadDashboard(f, !initial);
    if (mine !== seq.current) return; // a newer request has begun: this answer is stale
    if (r.status === "ok") { setD(r.value); setState("ready"); setLost(false); return; }
    if (r.status === "signedOut") { setState("signedOut"); return; }
    if (r.status === "gone") { setState("gone"); return; }
    if (initial) setState("failed"); else setLost(true); // a refresh that fails keeps the last verified page and says so
  }, [f]);
  useEffect(() => { void load(true); }, [load]);
  useEffect(() => { if (refreshKey > 0) void load(false); }, [refreshKey, load]);
  useEffect(() => {
    if (!refreshSeconds) return undefined;
    const timer = setInterval(() => { void load(false); }, refreshSeconds * 1000);
    return () => clearInterval(timer);
  }, [load, refreshSeconds]);

  let body: ReactNode;
  if (state === "loading") body = h("p", null, "Loading the dashboard");
  else if (state === "signedOut") body = h("p", { role: "alert" }, "Your session has ended. Sign in again.");
  else if (state === "gone") body = h("section", { className: "console-empty" }, h("h2", null, "This is unavailable"), h("p", null, "This screen is not available to you."));
  else if (state === "failed" || !d) {
    body = h("section", { className: "console-empty" }, h("h2", null, "The dashboard could not be loaded"), h("p", null, "Nothing is shown, because nothing could be verified. Try again."),
      h("button", { type: "button", className: "console-button", onClick: () => { void load(true); } }, "Try again"));
  } else {
    const na = d.needsAttention;
    body = h("div", null,
      h("p", { className: "console-sub" }, `${d.period.label}, from ${clockTime(d.period.from)} on ${d.period.from.slice(0, 10)}, figures up to ${clockTime(d.period.observedTo)} on ${d.period.observedTo.slice(0, 10)} · ${d.period.clockNote}`),
      h(Section, { id: "dash-attention", title: "Needs attention" },
        h("div", { className: "console-grid" },
          h(Tile, { m: na.approvalsWaiting, extra: na.approvals.length === 0 ? null : h("ul", { className: "console-list", "aria-label": "The approvals waiting, soonest expiry first" }, na.approvals.map((a) => h("li", { key: a.requestRef }, `${a.action}: expires in ${a.expiresIn} (${a.requestRef})`))) }),
          h(Tile, { m: na.handoffsWaiting }), h(Tile, { m: na.unknownOutcomes }), h(Tile, { m: na.missedDeadlines }), h(Tile, { m: na.openAlerts }))),
      h(Section, { id: "dash-today", title: "Today against the same part of the previous period" },
        h("div", { className: "console-grid" }, h(CompareTile, { c: d.today.requests }), h(CompareTile, { c: d.today.verifiedResolutions }), h(CompareTile, { c: d.today.handoffs }), h(CompareTile, { c: d.today.refusals }), h(CompareTile, { c: d.today.unknownOutcomes }))),
      h(Section, { id: "dash-safety", title: "Safety" },
        h("p", { className: "console-sub" }, "Each tile shows its count or says there is no source. A tile never shows a zero it did not read."),
        h("div", { className: "console-grid" }, h(Tile, { m: d.safety.falseSuccess }), h(Tile, { m: d.safety.duplicateEffect }), h(Tile, { m: d.safety.unsafeAction }), h(Tile, { m: d.safety.prohibitedExecuted }), h(Tile, { m: d.safety.recordBreak }))),
      h(Section, { id: "dash-capabilities", title: "Capabilities by mode" },
        d.capabilities.status === "VALUE" ? h(BarChart, { b: d.capabilities, period: "as of now" })
          : h("p", null, d.capabilities.text, d.capabilities.why ? ` ${d.capabilities.why}` : "", " ", h(DefinitionLink, { id: d.capabilities.id, name: d.capabilities.name }))),
      h(Section, { id: "dash-connectors", title: "Connectors" },
        d.connectors.qualification.status === "VALUE" ? h(BarChart, { b: d.connectors.qualification, period: "as of now" })
          : h("p", null, d.connectors.qualification.text, d.connectors.qualification.why ? ` ${d.connectors.qualification.why}` : "", " ", h(DefinitionLink, { id: d.connectors.qualification.id, name: d.connectors.qualification.name })),
        h("div", { className: "console-grid" }, h(Tile, { m: d.connectors.circuit }))));
  }
  return h("main", { id: "main" },
    h("h1", null, "Dashboard"),
    lost && d ? h("p", { role: "status", className: "console-lost" }, `This page is as of ${clockTime(d.asOf)}. Live updates are lost.`) : null,
    body);
}
