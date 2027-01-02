// UI-08 slice 4 (REQ-UI-003; WCAG 2.2 AA; A1901 item 6, A1903; design note 8 and 18): the actions screen. A search by masked reference, status, capability and date, and one action as nine stages in a fixed order.
// The page draws what the backend sent: a stage's state is a word as well as a mark, an unknown outcome is never drawn as done, and an open action is never drawn as a failure. No assignment, queue, priority
// or close control exists.
import { createElement as h, useCallback, useEffect, useRef, useState, type ReactNode } from "react";
import { EMPTY_QUERY, loadActionItem, loadActionItems, STATUSES, statusText, type ActionItemDetail, type ActionItem, type ActionItemList, type ActionItemQuery, type Stage } from "./action-items.js";
import { clockTime } from "./session.js";
import { HeldPanel } from "./held-view.js";
import { loadHoldList, type HoldList } from "./hold-list.js";
import { HoldListPanel } from "./hold-list-view.js";

type Props = { f: typeof fetch; csrf: string; refreshSeconds: number; refreshKey: number };

const STAGE_WORDS: Record<Stage["kind"], string> = { REQUEST: "Request", UNDERSTANDING: "Understanding", EVIDENCE: "Evidence", DECISION: "Decision", APPROVAL: "Approval", GRANT: "Permission to act", ACTION: "Action", OUTCOME: "Outcome", PROOF: "Proof" };
const STATE_WORDS: Record<Stage["state"], string> = { DONE: "Done", NOT_REACHED: "Not reached", NOT_APPLICABLE: "Not needed", UNKNOWN: "Not known", FAILED: "Did not succeed" };
const STATE_MARK: Record<Stage["state"], string> = { DONE: "✓", NOT_REACHED: "–", NOT_APPLICABLE: "–", UNKNOWN: "?", FAILED: "✕" };

function Timeline({ c, f, csrf, onClose, onDone }: { c: ActionItemDetail; f: typeof fetch; csrf: string; onClose: () => void; onDone: () => void }) {
  return h("section", { className: "console-capability", "aria-labelledby": "action-title" },
    h("h2", { id: "action-title" }, "One action"),
    h("p", null, h("span", { className: `console-state console-state-${c.status === "OUTCOME_UNKNOWN" ? "unknown" : "other"}` }, c.statusText)),
    h(HeldPanel, { f, csrf, actionRef: c.ref }),
    h("ol", { className: "console-stages" }, c.stages.map((s) => h("li", { key: s.kind, className: `console-stage console-stage-${s.state.toLowerCase()}` },
      h("p", null, h("span", { "aria-hidden": "true" }, `${STATE_MARK[s.state]} `), h("strong", null, STAGE_WORDS[s.kind]), `: ${STATE_WORDS[s.state]}`, s.at ? `, ${clockTime(s.at)}` : ""),
      h("p", { className: "console-sub" }, s.text),
      s.facts.length ? h("dl", { className: "console-facts" }, s.facts.flatMap((x) => [h("dt", { key: `${x.label}-t` }, x.label), h("dd", { key: `${x.label}-d` }, x.value)])) : null))),
    c.status === "OUTCOME_UNKNOWN" ? h("p", { className: "console-note" }, c.checkAgain ? "The outcome is not known." : "The outcome is not known. Checking again from the console is not available yet; the result is never edited.") : null,
    c.fullRecord ? h("p", { className: "console-note" }, "The full record of this action is available to audit.") : null,
    h("button", { type: "button", onClick: onClose }, "Close"));
}

export function ActionItems({ f, csrf, refreshSeconds, refreshKey }: Props) {
  const [q, setQ] = useState<ActionItemQuery>(EMPTY_QUERY);
  const [applied, setApplied] = useState<ActionItemQuery>(EMPTY_QUERY);
  const [list, setList] = useState<ActionItemList | undefined>();
  const [more, setMore] = useState<ActionItem[]>([]);
  const [cursor, setCursor] = useState<string | null>(null);
  const [state, setState] = useState<"loading" | "ready" | "failed" | "signedOut">("loading");
  const [lost, setLost] = useState(false);
  const [one, setOne] = useState<{ status: "loading" } | { status: "ok"; c: ActionItemDetail } | { status: "failed" } | undefined>();
  const [holds, setHolds] = useState<HoldList | undefined>(); // the operator's list of open holds: no panel when the route answers 404 (a role without it, a console with no list)
  const seq = useRef(0);
  const extra = useRef(0);
  extra.current = more.length;

  const load = useCallback(async (initial: boolean) => {
    const mine = ++seq.current;
    if (initial) setState("loading");
    const r = await loadActionItems(f, applied, null);
    if (mine !== seq.current) return;
    if (r.status === "signedOut") { setState("signedOut"); return; }
    if (r.status === "ok") { setList(r.value); setMore([]); setCursor(r.value.nextCursor); setState("ready"); setLost(false); return; }
    if (initial) setState("failed"); else setLost(true);
  }, [f, applied]);
  useEffect(() => { void load(true); }, [load]);
  useEffect(() => { if (refreshKey > 0) void load(false); }, [refreshKey, load]);
  useEffect(() => {
    if (!refreshSeconds) return undefined;
    const timer = setInterval(() => { if (extra.current === 0) void load(false); }, refreshSeconds * 1000);
    return () => clearInterval(timer);
  }, [load, refreshSeconds]);

  const open = useCallback((ref: string) => {
    setOne({ status: "loading" });
    void loadActionItem(f, ref).then((r) => setOne(r.status === "ok" ? { status: "ok", c: r.value } : { status: "failed" }));
  }, [f]);
  const loadHolds = useCallback((cursor: string | null, append: boolean) => {
    void loadHoldList(f, cursor).then((r) => {
      if (r.status !== "ok") { if (!append) setHolds(undefined); return; }
      setHolds((prev) => (append && prev ? { holds: [...prev.holds, ...r.value.holds], nextCursor: r.value.nextCursor } : r.value));
    });
  }, [f]);
  useEffect(() => { loadHolds(null, false); }, [loadHolds, refreshKey]);
  const showMore = useCallback(() => {
    if (!cursor) return;
    void loadActionItems(f, applied, cursor).then((r) => {
      if (r.status === "ok") { setMore((m) => [...m, ...r.value.items]); setCursor(r.value.nextCursor); } else setLost(true);
    });
  }, [f, applied, cursor]);
  const search = (e: { preventDefault: () => void }) => { e.preventDefault(); setApplied({ ...q }); };
  const set = (k: keyof ActionItemQuery) => (e: { target: { value: string } }) => setQ((p) => ({ ...p, [k]: e.target.value }));

  const form = h("form", { className: "console-search", onSubmit: search, "aria-label": "Search actions" },
    h("label", null, "Last four of the reference", h("input", { type: "text", value: q.reference, maxLength: 4, onChange: set("reference"), autoComplete: "off" })),
    h("label", null, "Status", h("select", { value: q.state ? statusText(q.state) : "", onChange: (e) => setQ((p) => ({ ...p, state: STATUSES.find((c) => statusText(c) === (e.target as HTMLSelectElement).value) ?? "" })) }, // the page never puts a code in its own text or attributes: the select holds words and the query holds the code
      h("option", { value: "" }, "Any status"), STATUSES.map((s) => h("option", { key: s, value: statusText(s) }, statusText(s))))),
    h("label", null, "Capability", h("input", { type: "text", value: q.capability, onChange: set("capability"), autoComplete: "off" })),
    h("label", null, "From", h("input", { type: "date", value: q.from.slice(0, 10), onChange: (e) => setQ((p) => ({ ...p, from: e.target.value ? `${e.target.value}T00:00:00Z` : "" })) })),
    h("label", null, "To", h("input", { type: "date", value: q.to.slice(0, 10), onChange: (e) => setQ((p) => ({ ...p, to: e.target.value ? `${e.target.value}T23:59:59Z` : "" })) })),
    h("button", { type: "submit", className: "console-button" }, "Search"),
    h("button", { type: "button", onClick: () => { setQ(EMPTY_QUERY); setApplied(EMPTY_QUERY); } }, "Clear"));

  let body: ReactNode;
  if (state === "loading") body = h("p", null, "Loading the actions");
  else if (state === "signedOut") body = h("p", { role: "alert" }, "Your session has ended. Sign in again.");
  else if (state === "failed" || !list) {
    body = h("section", { className: "console-empty" }, h("h2", null, "Actions could not be loaded"), h("p", null, "Nothing is shown, because nothing could be verified. Try again."),
      h("button", { type: "button", className: "console-button", onClick: () => { void load(true); } }, "Try again"));
  } else {
    const items = [...list.items, ...more];
    body = items.length === 0
      ? h("section", { className: "console-empty" }, h("h2", null, "No action matches."), h("p", null, "Change the search, or clear it to see every action."))
      : h("div", null, h("div", { className: "console-table-wrap" }, h("table", { className: "console-table" },
        h("caption", null, "Actions, newest change first"),
        h("thead", null, h("tr", null, ["Target", "Capability", "Status", "Started", ""].map((c, i) => h("th", { key: i, scope: "col" }, c)))),
        h("tbody", null, items.map((c) => h("tr", { key: c.ref },
          h("th", { scope: "row" }, c.target ?? "No target"),
          h("td", { "data-label": "Capability" }, c.capability?.label ?? "Not known"),
          h("td", { "data-label": "Status" }, h("span", { className: `console-state console-state-${c.status === "OUTCOME_UNKNOWN" ? "unknown" : "other"}` }, c.statusText), c.mode === "SHADOW" ? h("span", { className: "console-sub" }, " (practice run)") : null),
          h("td", { "data-label": "Started" }, clockTime(c.startedAt)),
          h("td", null, h("button", { type: "button", className: "console-button", onClick: () => open(c.ref) }, "Open action"))))))),
      cursor ? h("button", { type: "button", onClick: showMore }, "Show more") : null);
  }
  return h("main", { id: "main" },
    h("h1", null, "Actions"),
    lost && list ? h("p", { role: "status", className: "console-lost" }, `This list is as of ${clockTime(list.asOf)}. Live updates are lost.`) : null,
    holds ? h(HoldListPanel, { list: holds, onOpen: (ref: string) => open(ref), onMore: () => loadHolds(holds.nextCursor, true) }) : null,
    form, body,
    one ? (one.status === "loading" ? h("p", null, "Loading the action")
      : one.status === "failed" ? h("section", { className: "console-empty" }, h("p", { role: "alert" }, "The action could not be shown."), h("button", { type: "button", onClick: () => setOne(undefined) }, "Close"))
        : h(Timeline, { c: one.c, f, csrf, onClose: () => setOne(undefined), onDone: () => { open(one.c.ref); void load(false); } })) : null);
}
