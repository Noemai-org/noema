// UI-08 console slice 6, screen 7 (REQ-UI-003; WCAG 2.2 AA; A1901 to A1906; design note 8 and 18): the System health screen. Eight sections, each with its title, what it shows or the plain words `No source`
// or `No data`, and the definition of how it is worked out. The page shows what the backend read from Noema's stored records and nothing else: it invents no figure, a section with no source holds no number,
// and an acknowledged write is never called verified. It writes nothing. A screen that cannot be loaded says so and shows nothing; a lost connection keeps the last verified screen and says so.
import { createElement as h, useCallback, useEffect, useRef, useState, type ReactNode } from "react";
import { countText, loadHealth, qualificationWord, whenText, type Health, type NoSource, type Qualification } from "./health.js";
import { clockTime, screenLabel } from "./session.js";

type Props = { f: typeof fetch; refreshSeconds: number; refreshKey: number };

const NO_SOURCE = "No source";
const NO_DATA = "No data";

function Chip({ kind, children }: { kind: "ok" | "bad" | "none"; children?: ReactNode }) {
  return h("span", { className: `console-chip console-chip-${kind}` }, children);
}

function Definition({ text, metric }: { text: string; metric: string }) {
  return h("details", { className: "console-definition", "data-metric": metric }, h("summary", null, "How this is worked out"), h("p", null, text));
}

function Section({ id, title, chip, metric, definition, children }: { id: string; title: string; chip?: ReactNode; metric: string; definition: string; children?: ReactNode }) {
  return h("section", { className: "console-section", "aria-labelledby": `health-${id}`, "data-section": id },
    h("h2", { id: `health-${id}` }, title, chip ? h("span", null, " ", chip) : null),
    children,
    h(Definition, { text: definition, metric }));
}

function Missing({ note }: { note: NoSource }) {
  return h("p", null, h(Chip, { kind: "none" }, NO_SOURCE), " ", note.text);
}

function Qual({ q }: { q: Qualification }) {
  return h(Chip, { kind: q === "QUALIFIED" ? "ok" : "bad" }, qualificationWord(q));
}

function ConnectorsBlock({ d }: { d: Health["connectors"] }) {
  const ack = d.lastAcknowledged;
  return h(Section, { id: "connectors", title: d.title, metric: d.metricId, definition: d.definition, chip: d.status === "NO_DATA" ? h(Chip, { kind: "none" }, NO_DATA) : null },
    d.status === "NO_DATA" ? h("p", null, d.text)
      : h("div", { className: "console-table-wrap", role: "region", tabIndex: 0, "aria-label": "Scrollable table of connector commands" }, h("table", { className: "console-table" },
        h("caption", null, "Connector commands with a stored qualification record"),
        h("thead", null, h("tr", null, ["Connector", "Command", "Tier", "Qualification", "Recorded", "Valid until"].map((c) => h("th", { key: c, scope: "col" }, c)))),
        h("tbody", null, d.items.map((r) => h("tr", { key: `${r.connector}/${r.command}` },
          h("th", { scope: "row" }, r.connector), h("td", { "data-label": "Command" }, r.command), h("td", { "data-label": "Tier" }, `Tier ${r.tier}`),
          h("td", { "data-label": "Qualification" }, h(Qual, { q: r.qualification })), h("td", { "data-label": "Recorded" }, whenText(r.qualifiedAt)), h("td", { "data-label": "Valid until" }, whenText(r.validUntil))))))),
    d.status === "SHOWN" ? h("p", { className: "console-note" }, d.text) : null,
    h("p", null, h("strong", null, "Circuit state: "), h(Chip, { kind: "none" }, NO_SOURCE), h("br"), d.circuit.text),
    h("p", null, h("strong", null, "Latest acknowledged write: "), ack.status === "SHOWN" ? whenText(ack.at) : h(Chip, { kind: "none" }, NO_DATA), h("br"), ack.text));
}

function AiBlock({ d }: { d: Health["aiProviders"] }) {
  const f = d.failovers;
  return h(Section, { id: "ai", title: d.title, metric: d.metricId, definition: d.definition },
    h("p", null, h("strong", null, "Availability: "), h(Chip, { kind: "none" }, NO_SOURCE), h("br"), d.availability.text),
    h("p", null, h("strong", null, "Failovers recorded: "), f.status === "SHOWN" ? `${countText(f.total)}, the latest at ${whenText(f.latestAt)}` : h(Chip, { kind: "none" }, NO_DATA), h("br"), f.text));
}

function KeysBlock({ d }: { d: Health["keys"] }) {
  return h(Section, { id: "keys", title: d.title, metric: d.metricId, definition: d.definition, chip: d.status === "NO_DATA" ? h(Chip, { kind: "none" }, NO_DATA) : null },
    d.status === "NO_DATA" ? h("p", null, d.text)
      : h("div", { className: "console-table-wrap", role: "region", tabIndex: 0, "aria-label": "Scrollable table of signing keys" }, h("table", { className: "console-table" },
        h("caption", null, "Signing keys by identity"),
        h("thead", null, h("tr", null, ["Identity", "Active key", "Retired", "Revoked"].map((c) => h("th", { key: c, scope: "col" }, c)))),
        h("tbody", null, d.items.map((k) => h("tr", { key: k.identity },
          h("th", { scope: "row" }, k.identity),
          h("td", { "data-label": "Active key" }, k.active ? h("span", null, h(Chip, { kind: "ok" }, "Active"), ` since ${whenText(k.active.since)}, ${k.active.ageText} old`) : h(Chip, { kind: "bad" }, "No active key")),
          h("td", { "data-label": "Retired" }, k.retired === 0 ? "None" : countText(k.retired)),
          h("td", { "data-label": "Revoked" }, k.revoked === 0 ? "None" : h(Chip, { kind: "bad" }, `Revoked: ${countText(k.revoked)}`))))))),
    d.status === "SHOWN" ? h("p", { className: "console-note" }, d.text) : null,
    h("p", null, h("strong", null, "Grant and decision keys: "), h(Chip, { kind: "none" }, NO_SOURCE), h("br"), d.otherKeys.text));
}

function NoSourceBlock({ id, d }: { id: string; d: Health["voice"] }) {
  return h(Section, { id, title: d.title, metric: d.metricId, definition: d.definition, chip: h(Chip, { kind: "none" }, NO_SOURCE) }, h("p", null, d.text));
}

function RecordBlock({ d }: { d: Health["verification"] }) {
  const none = d.status === "NO_DATA";
  return h(Section, { id: "verification", title: d.title, metric: d.metricId, definition: d.definition, chip: none ? h(Chip, { kind: "none" }, NO_DATA) : h(Chip, { kind: d.chain === "OK" ? "ok" : "bad" }, d.chain === "OK" ? "No break found" : d.chain === "BREAK" ? "Break found" : "Check did not finish") },
    h("p", null, d.text),
    none ? null : h("p", { className: "console-note" }, `Last checked ${whenText(d.verifiedAt)}, ${d.ageText} ago, over ${countText(d.eventsChecked)} events. This is what the check saw then, not a statement that the Record is up to date.`));
}

function AnchorBlock({ d }: { d: Health["anchoring"] }) {
  const none = d.status === "NO_DATA";
  return h(Section, { id: "anchoring", title: d.title, metric: d.metricId, definition: d.definition, chip: none ? h(Chip, { kind: "none" }, NO_DATA) : h(Chip, { kind: d.anchor === "OK" ? "ok" : d.anchor === "FINDINGS" || d.anchor === "ERROR" ? "bad" : "none" }, d.anchor === "OK" ? "Matches" : d.anchor === "FINDINGS" ? "Does not match" : d.anchor === "ERROR" ? "Check did not finish" : "Not checked") },
    h("p", null, d.text),
    none ? null : h("p", { className: "console-note" }, `Anchors read: ${countText(d.anchorsRead)}. Findings: ${d.findings === 0 ? "None" : countText(d.findings)}. Voided by a correction: ${d.voided === 0 ? "None" : countText(d.voided)}. ${d.newestMatchedAt ? `Newest anchor that matched: ${whenText(d.newestMatchedAt)}.` : "No anchor matched."}`));
}

export function HealthScreen({ f, refreshSeconds, refreshKey }: Props) {
  const [data, setData] = useState<Health | undefined>();
  const [state, setState] = useState<"loading" | "ready" | "failed" | "signedOut">("loading");
  const [lost, setLost] = useState(false);
  const seq = useRef(0);

  const load = useCallback(async (initial: boolean) => {
    const mine = ++seq.current;
    if (initial) setState("loading");
    const r = await loadHealth(f, !initial);
    if (mine !== seq.current) return; // a newer request has begun: this answer is stale
    if (r.status === "signedOut") { setState("signedOut"); return; }
    if (r.status === "ok") { setData(r.value); setState("ready"); setLost(false); return; }
    if (initial) setState("failed"); else setLost(true); // a refresh that fails keeps the last verified screen and says so
  }, [f]);

  useEffect(() => { void load(true); }, [load]);
  useEffect(() => { if (refreshKey > 0) void load(false); }, [refreshKey, load]);
  useEffect(() => {
    if (!refreshSeconds) return undefined;
    const timer = setInterval(() => { void load(false); }, refreshSeconds * 1000);
    return () => clearInterval(timer);
  }, [load, refreshSeconds]);

  let body: ReactNode;
  if (state === "loading") body = h("p", null, "Loading the health of the system");
  else if (state === "signedOut") body = h("p", { role: "alert" }, "Your session has ended. Sign in again.");
  else if (state === "failed" || !data) {
    body = h("section", { className: "console-empty" }, h("h2", null, "System health could not be loaded"), h("p", null, "Nothing is shown, because nothing could be verified. Try again."),
      h("button", { type: "button", className: "console-button", onClick: () => { void load(true); } }, "Try again"));
  } else {
    body = h("div", null,
      h(ConnectorsBlock, { d: data.connectors }), h(AiBlock, { d: data.aiProviders }), h(NoSourceBlock, { id: "voice", d: data.voice }), h(NoSourceBlock, { id: "delivery", d: data.delivery }),
      h(RecordBlock, { d: data.verification }), h(AnchorBlock, { d: data.anchoring }), h(KeysBlock, { d: data.keys }), h(NoSourceBlock, { id: "alerts", d: data.alerts }));
  }
  return h("main", { id: "main" },
    h("h1", null, screenLabel("health")), // the name of the screen in the navigation, so the heading and the link say one thing (WCAG 2.4.6)
    data ? h("p", { className: "console-summary" }, `System health, read from Noema's stored records as of ${clockTime(data.asOf)}. Numbers never come from logs.`) : null,
    lost && data ? h("p", { role: "status", className: "console-lost" }, `This screen is as of ${clockTime(data.asOf)}. Live updates are lost.`) : null,
    body);
}
