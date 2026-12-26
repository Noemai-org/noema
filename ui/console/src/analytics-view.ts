// UI-08 CONSOLE-5 (REQ-UI-003; WCAG 2.2 AA; A1901 item 2, A1903, A1904): the analytics. Six filters (period, capability, mode, channel, reason, pack version), the previous equal period for the headline figures, and a
// section for volume, resolution, autonomy, speed, why Noema stopped, approvals, reliability, value, SHADOW and version changes. Every chart has its table, every figure its definition, the export holds
// aggregates only, and nothing here can change a decision: the page reads and draws. A rate always shows its numerator and denominator; money is one row for each currency.
import { createElement as h, useCallback, useEffect, useId, useRef, useState, type ChangeEvent, type ReactNode } from "react";
import { loadAnalytics, exportPath, EMPTY_FILTERS, MODES, type Analytics, type Filters, type PeriodName } from "./analytics.js";
import { BarChart, ColumnChart, Scroll } from "./charts.js";
import { CompareTile, DefinitionLink, RateTile, SpeedRow, Tile } from "./figures-view.js";
import type { Breakdown, Trend } from "./measure.js";
import { clockTime } from "./session.js";

type Props = { f: typeof fetch; refreshSeconds: number; refreshKey: number };

const MODE_WORDS: Record<string, string> = { OFF: "Off", READ: "Read only", SHADOW: "Shadow", ASSISTED: "Assisted", GOVERNED: "Governed" };

function Section({ id, title, children }: { id: string; title: string; children?: ReactNode }) {
  return h("section", { "aria-labelledby": id, className: "console-section" }, h("h2", { id }, title), children);
}

function Select({ label, value, options, onChange }: { label: string; value: string; options: [string, string][]; onChange: (v: string) => void }) {
  const id = useId();
  return h("div", { className: "console-field" }, h("label", { htmlFor: id }, label),
    h("select", { id, value, onChange: (e: ChangeEvent<HTMLSelectElement>) => onChange(e.target.value) }, options.map(([v, t]) => h("option", { key: v, value: v }, t))));
}

function Filter({ a, filters, set }: { a: Analytics; filters: Filters; set: (f: Filters) => void }) {
  const av = a.available;
  const none: [string, string] = ["", "All"];
  const nz = (v: string): string | null => (v === "" ? null : v);
  return h("form", { className: "console-filters", "aria-label": "Filters", onSubmit: (e) => e.preventDefault() },
    h(Select, { label: "Period", value: filters.period, options: av.periods.map((p): [string, string] => [p.value, p.label]), onChange: (v) => set({ ...filters, period: v as PeriodName }) }),
    h(Select, { label: "Capability", value: filters.capability ?? "", options: [none, ...av.capabilities.map((c): [string, string] => [c.id, c.label])], onChange: (v) => set({ ...filters, capability: nz(v) }) }),
    h(Select, { label: "Mode", value: filters.mode ?? "", options: [none, ...MODES.map((m): [string, string] => [m, MODE_WORDS[m] ?? m])], onChange: (v) => set({ ...filters, mode: nz(v) }) }),
    h(Select, { label: "Channel", value: filters.channel ?? "", options: [none, ...av.channels.map((c): [string, string] => [c.value, c.label])], onChange: (v) => set({ ...filters, channel: nz(v) }) }),
    h(Select, { label: "Reason", value: filters.reason ?? "", options: [none, ...av.reasons.map((r): [string, string] => [r.key, r.label])], onChange: (v) => set({ ...filters, reason: nz(v) }) }),
    h(Select, { label: "Pack version", value: filters.packVersion ?? "", options: [none, ...av.packVersions.map((p): [string, string] => [p, p])], onChange: (v) => set({ ...filters, packVersion: nz(v) }) }),
    h("button", { type: "button", onClick: () => set(EMPTY_FILTERS(filters.period)) }, "Clear filters"));
}

function Chart({ b, period }: { b: Breakdown; period: string }) {
  if (b.status === "VALUE") return h(BarChart, { b, period });
  return h("div", { className: "console-figure-missing" }, h("h3", null, b.name), h("p", null, h("span", { className: `console-state console-state-${b.status === "NO_SOURCE" ? "nosource" : "nodata"}` }, b.text), b.why ? ` ${b.why}` : ""), h(DefinitionLink, { id: b.id, name: b.name }));
}

function TrendChart({ t, period }: { t: Trend; period: string }) {
  if (t.status === "VALUE") return h(ColumnChart, { t, period });
  return h("div", { className: "console-figure-missing" }, h("h3", null, t.name), h("p", null, h("span", { className: "console-state console-state-nodata" }, t.text)), h(DefinitionLink, { id: t.id, name: t.name }));
}

export function AnalyticsScreen({ f, refreshSeconds, refreshKey }: Props) {
  const [filters, setFilters] = useState<Filters>(EMPTY_FILTERS("LAST_7_DAYS"));
  const [a, setA] = useState<Analytics | undefined>();
  const [state, setState] = useState<"loading" | "ready" | "failed" | "signedOut" | "gone">("loading");
  const [lost, setLost] = useState(false);
  const seq = useRef(0);
  const load = useCallback(async (initial: boolean) => {
    const mine = ++seq.current;
    if (initial) setState("loading");
    const r = await loadAnalytics(f, filters, !initial);
    if (mine !== seq.current) return;
    if (r.status === "ok") { setA(r.value); setState("ready"); setLost(false); return; }
    if (r.status === "signedOut") { setState("signedOut"); return; }
    if (r.status === "gone") { setState("gone"); return; }
    if (initial) setState("failed"); else setLost(true);
  }, [f, filters]);
  useEffect(() => { void load(true); }, [load]);
  useEffect(() => { if (refreshKey > 0) void load(false); }, [refreshKey, load]);
  useEffect(() => {
    if (!refreshSeconds) return undefined;
    const timer = setInterval(() => { void load(false); }, refreshSeconds * 1000);
    return () => clearInterval(timer);
  }, [load, refreshSeconds]);

  let body: ReactNode;
  if (state === "loading" && !a) body = h("p", null, "Loading the analytics");
  else if (state === "signedOut") body = h("p", { role: "alert" }, "Your session has ended. Sign in again.");
  else if (state === "gone") body = h("section", { className: "console-empty" }, h("h2", null, "This is unavailable"), h("p", null, "This screen is not available to you."));
  else if (state === "failed" || !a) {
    body = h("section", { className: "console-empty" }, h("h2", null, "The analytics could not be loaded"), h("p", null, "Nothing is shown, because nothing could be verified. Try again."),
      h("button", { type: "button", className: "console-button", onClick: () => { void load(true); } }, "Try again"));
  } else {
    const per = `${a.period.label}, ${a.period.from.slice(0, 10)} to ${a.period.observedTo.slice(0, 10)}`;
    const upTo = `Figures cover up to ${a.period.observedTo.slice(11, 16)} UTC on ${a.period.observedTo.slice(0, 10)}; nothing after that has been measured.`;
    const v = a.volume, r = a.resolution, au = a.autonomy, sp = a.speed, w = a.whyStopped, ap = a.approvals, rel = a.reliability;
    body = h("div", null,
      h(Filter, { a, filters, set: setFilters }),
      h("p", { className: "console-sub" }, `${per}. ${upTo} Compared with the ${a.comparison.basis.toLowerCase()}, ${a.comparison.from.slice(0, 10)} to ${a.comparison.to.slice(0, 10)}. ${a.period.clockNote}`),
      h("p", null, h("a", { className: "console-button", href: exportPath(filters), download: "noema-analytics.csv" }, "Export this view as CSV"), h("span", { className: "console-sub" }, " Aggregates only, with each figure's definition.")),
      h(Section, { id: "ana-volume", title: "Volume" }, h("div", { className: "console-grid" }, h(CompareTile, { c: v.requests })),
        h(TrendChart, { t: v.perDay, period: per }), h(Chart, { b: v.byCapabilityAndChannel, period: per }), h(Chart, { b: v.howEnded, period: per })),
      h(Section, { id: "ana-resolution", title: "Resolution" },
        h("p", { className: "console-sub" }, "Open requests are shown as open and are never counted as failures. A sent action or an answer from the target is not a success: only a verified outcome is."),
        h("div", { className: "console-grid" }, h(RateTile, { r: r.verifiedResolutionRate }), h(RateTile, { r: r.handoffRate }), h(RateTile, { r: r.refusalRate }), h(RateTile, { r: r.unknownRate }), h(Tile, { m: r.answeredWithoutAction }), h(Tile, { m: r.escalationDecisions }))),
      h(Section, { id: "ana-autonomy", title: "Autonomy" },
        h("div", { className: "console-grid" }, h(RateTile, { r: au.autonomyRate }), h(CompareTile, { c: au.completedWithoutPerson }), h(Tile, { m: au.completedWithApproval }), h(Tile, { m: au.handedOff })),
        h(TrendChart, { t: au.perDay, period: per }), h(Chart, { b: au.byCapability, period: per })),
      h(Section, { id: "ana-speed", title: "Speed" },
        h(Scroll, { label: `Median and 95th percentile, ${per}` }, h("table", { className: "console-table" }, h("caption", null, `Median and 95th percentile, ${per}`),
          h("thead", null, h("tr", null, ["Step", "Time", "Measured", "Still open", "Note"].map((c) => h("th", { key: c, scope: "col" }, c)))),
          h("tbody", null, [sp.requestToDecision, sp.decisionToVerified, sp.approvalWait, sp.handoffWaitToOpen].map((s) => h(SpeedRow, { key: s.id, s })))))),
      h(Section, { id: "ana-why", title: "Why Noema stopped" }, h(Chart, { b: w.handoff, period: per }), h(Chart, { b: w.refusal, period: per }), h(Chart, { b: w.clarification, period: per })),
      h(Section, { id: "ana-approvals", title: "Approvals" }, h("div", { className: "console-grid" }, h(RateTile, { r: ap.approved }), h(RateTile, { r: ap.declined }), h(RateTile, { r: ap.expired }))),
      h(Section, { id: "ana-reliability", title: "Reliability" },
        h("div", { className: "console-grid" }, h(RateTile, { r: rel.staleEvidence }), h(Tile, { m: rel.providerFailover })), h(Chart, { b: rel.unknownResolution, period: per }), h(Chart, { b: rel.connectorFailures, period: per })),
      h(Section, { id: "ana-value", title: "Value" },
        h("p", { className: "console-sub" }, "Money is shown in integer minor units, one row for each currency. Currencies are never added together, and no saving or return is shown: there is no source for one."),
        a.value.status === "VALUE"
          ? h(Scroll, { label: `Verified corrected amount and current exposure, ${per}` }, h("table", { className: "console-table" }, h("caption", null, `Verified corrected amount and current exposure, ${per}`),
            h("thead", null, h("tr", null, ["Currency", "Verified corrected, minor units", "Current exposure, minor units", "Limit, minor units"].map((c) => h("th", { key: c, scope: "col" }, c)))),
            h("tbody", null, a.value.rows.map((m) => h("tr", { key: m.currency }, h("th", { scope: "row" }, m.currency), h("td", null, m.verifiedCorrectedMinor.toLocaleString("en-US")), h("td", null, m.currentExposureMinor.toLocaleString("en-US")), h("td", null, m.limit ? m.limit.amountMinor.toLocaleString("en-US") : "No limit set"))))))
          : h("p", null, h("span", { className: `console-state console-state-${a.value.status === "NO_SOURCE" ? "nosource" : "nodata"}` }, a.value.text), a.value.why ? ` ${a.value.why}` : ""),
        a.value.otherUnits ? h("p", { className: "console-sub" }, a.value.otherUnits) : null,
        h("p", { className: "console-links" }, h(DefinitionLink, { id: a.value.id, name: "Verified corrected amount" }), h(DefinitionLink, { id: a.value.exposureId, name: "Current exposure" }))),
      h(Section, { id: "ana-shadow", title: "SHADOW" },
        h("p", { className: "console-sub" }, "What Noema would have done in SHADOW is never mixed with real results."),
        h("div", { className: "console-grid" }, h(Tile, { m: a.shadow.wouldHave }), h(Tile, { m: a.shadow.agreementWithStaff }))),
      h(Section, { id: "ana-versions", title: "Version changes" },
        a.versions.status === "VALUE" ? h("ul", { className: "console-list" }, a.versions.markers.map((m) => h("li", { key: `${m.at}${m.text}` }, `${m.text}: ${m.at.slice(0, 10)}, ${clockTime(m.at)}`))) : h("p", null, h("span", { className: "console-state console-state-nodata" }, a.versions.text)),
        h(DefinitionLink, { id: a.versions.id, name: "Version changes" })));
  }
  return h("main", { id: "main" },
    h("h1", null, "Analytics"),
    lost && a ? h("p", { role: "status", className: "console-lost" }, `This page is as of ${clockTime(a.asOf)}. Live updates are lost.`) : null,
    body);
}
