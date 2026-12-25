// UI-08 slice 3 (REQ-UI-003; WCAG 2.2 AA; A2043 to A2050; design note 11): the handoffs screen and the page the identity provider returns to. The page shows what the backend verified and nothing else: no
// channel, no queue, no assignment, no priority and no close button exist. The one action is Open handoff; it starts at the backend, goes through the person's own provider and comes back here with the
// backend's answer in the backend's words. A list that cannot be loaded says so, an empty one says what that means, and a lost connection keeps the last verified list and says so.
import { createElement as h, useCallback, useEffect, useRef, useState, type ReactNode } from "react";
import { completeOpen, loadHandoffs, startOpen, type ActionResult, type Filter, type HandoffItem, type HandoffList } from "./handoffs.js";
import { clockTime } from "./session.js";

export const CALLBACK_PATH = "/console/v1/actions/callback";

type Props = { f: typeof fetch; csrf: string; refreshSeconds: number; canOpenAny: boolean; notice: ActionResult | undefined; onSignedOut: () => void };

function Notice({ r }: { r: ActionResult }) {
  if (r.result === "REFUSED") {
    return h("div", { role: "alert", className: "console-result console-result-refused" }, h("h2", null, "Not opened"), h("p", null, r.refusalText ?? "This could not be completed. Nothing was changed."));
  }
  const when = r.opened ? clockTime(r.opened.at) : "";
  const who = r.opened?.by ?? "";
  if (r.result === "OPENED") {
    return h("div", { role: "alert", className: "console-result console-result-ok" }, h("h2", null, "Opened"), h("p", null, `${who === "You" ? "You opened" : `${who} opened`} this handoff at ${when}.`));
  }
  return h("div", { role: "alert", className: "console-result console-result-ok" }, h("h2", null, "Already opened"), h("p", null, `${who === "You" ? "You opened" : `${who} opened`} it at ${when}. Nothing was changed.`));
}

function Row({ it, busy, onOpen }: { it: HandoffItem; busy: boolean; onOpen: (ref: string) => void }) {
  const state = it.opened ? h("span", null, h("span", { className: "console-state console-state-opened" }, it.stateText), h("br"), h("span", { className: "console-sub" }, `By ${it.opened.by}, ${clockTime(it.opened.at)}`))
    : h("span", { className: `console-state console-state-${it.state === "WAITING_TO_BE_OPENED" ? "waiting" : "other"}` }, it.stateText);
  return h("tr", null,
    h("th", { scope: "row" }, it.target.text),
    h("td", { "data-label": "Reason" }, it.reason ?? h("span", { className: "console-sub" }, "No reason in words")),
    h("td", { "data-label": "Age" }, it.ageText),
    h("td", { "data-label": "State" }, state),
    h("td", null, it.canOpen ? h("button", { type: "button", className: "console-button", disabled: busy, onClick: () => onOpen(it.ref) }, "Open handoff") : null));
}

function Table({ items, busy, onOpen }: { items: HandoffItem[]; busy: boolean; onOpen: (ref: string) => void }) {
  return h("div", { className: "console-table-wrap" }, h("table", { className: "console-table" },
    h("caption", null, "Handoffs, newest first"),
    h("thead", null, h("tr", null, ["Target", "Reason", "Age", "State", "Action"].map((c) => h("th", { key: c, scope: "col" }, c)))),
    h("tbody", null, items.map((it) => h(Row, { key: it.ref, it, busy, onOpen })))));
}

export function Handoffs({ f, csrf, refreshSeconds, canOpenAny, notice, onSignedOut }: Props) {
  const [filter, setFilter] = useState<Filter>("UNOPENED");
  const [list, setList] = useState<HandoffList | undefined>();
  const [more, setMore] = useState<HandoffItem[]>([]);
  const [state, setState] = useState<"loading" | "ready" | "failed">("loading");
  const [lost, setLost] = useState(false);
  const [busy, setBusy] = useState(false);
  const [startFailed, setStartFailed] = useState(false);
  const [paging, setPaging] = useState(false);
  const [cursor, setCursor] = useState<string | null>(null);
  const [hidden, setHidden] = useState<ActionResult | undefined>(); // the answer of an earlier action is not shown once the person starts another
  const seq = useRef(0);
  const extra = useRef(0);
  extra.current = more.length;

  const load = useCallback(async (initial: boolean) => {
    const mine = ++seq.current;
    if (initial) setState("loading");
    const r = await loadHandoffs(f, filter, null);
    if (mine !== seq.current) return; // a newer request has begun: this answer is stale
    if (r.status === "signedOut") { onSignedOut(); return; }
    if (r.status === "ok") { setList(r.value); setMore([]); setCursor(r.value.nextCursor); setState("ready"); setLost(false); return; }
    if (initial) setState("failed"); else setLost(true); // a refresh that fails keeps the last verified list and says so
  }, [f, filter, onSignedOut]);

  useEffect(() => { void load(true); }, [load]);
  useEffect(() => {
    if (!refreshSeconds) return undefined;
    const timer = setInterval(() => { if (extra.current === 0) void load(false); }, refreshSeconds * 1000); // a person who asked for more pages keeps them: no refresh folds them away
    return () => clearInterval(timer);
  }, [load, refreshSeconds]);

  const onOpen = useCallback((ref: string) => {
    setHidden(notice);
    setBusy(true);
    setStartFailed(false);
    void startOpen(f, csrf, ref).then((r) => {
      if (r.status === "ok") { window.location.assign(r.value); return; }
      if (r.status === "signedOut") { onSignedOut(); return; }
      setBusy(false);
      setStartFailed(true);
    });
  }, [f, csrf, onSignedOut, notice]);

  const showMore = useCallback(() => {
    if (!cursor) return;
    setPaging(true);
    void loadHandoffs(f, filter, cursor).then((r) => {
      setPaging(false);
      if (r.status === "ok") { setMore((m) => [...m, ...r.value.items]); setCursor(r.value.nextCursor); } else setLost(true);
    });
  }, [f, filter, cursor]);

  const filters = h("div", { role: "group", "aria-label": "Show", className: "console-filter" },
    h("button", { type: "button", "aria-pressed": filter === "UNOPENED", onClick: () => setFilter("UNOPENED") }, "Waiting to be opened"),
    h("button", { type: "button", "aria-pressed": filter === "ALL", onClick: () => setFilter("ALL") }, "All handoffs"));

  let body: ReactNode;
  if (state === "loading") body = h("p", null, "Loading the handoffs");
  else if (state === "failed" || !list) {
    body = h("section", { className: "console-empty" }, h("h2", null, "Handoffs could not be loaded"), h("p", null, "Nothing is shown, because nothing could be verified. Try again."),
      h("button", { type: "button", className: "console-button", onClick: () => { void load(true); } }, "Try again"));
  } else {
    const items = [...list.items, ...more];
    const hasMore = cursor !== null;
    body = items.length === 0
      ? h("section", { className: "console-empty" }, h("h2", null, filter === "UNOPENED" ? "No handoff is waiting to be opened." : "There are no handoffs yet."),
        h("p", null, filter === "UNOPENED" ? "Every handoff Noema made has been opened, or none has been made. Choose All handoffs to see them." : "When Noema stops a matter for a person, it appears here."))
      : h("div", null, h(Table, { items, busy, onOpen }),
        hasMore ? h("button", { type: "button", onClick: showMore, disabled: paging }, "Show more") : null);
  }
  return h("main", { id: "main" },
    h("h1", null, "Handoffs"),
    notice && notice !== hidden ? h(Notice, { r: notice }) : null,
    startFailed ? h("p", { role: "alert" }, "Opening could not be started. Nothing was changed. Try again.") : null,
    list ? h("p", { className: "console-summary" }, `${list.waiting} waiting to be opened`) : null,
    lost && list ? h("p", { role: "status", className: "console-lost" }, `This list is as of ${clockTime(list.asOf)}. Live updates are lost.`) : null,
    !canOpenAny ? h("p", { className: "console-sub" }, "Your role can read this list. Only an operator can open a handoff.") : null,
    filters, body);
}

/** The page the provider returns to after an action's silent request: it gives the state and the code to the console, once, and shows nothing of them. */
export function ActionReturn({ f, csrf, onDone, onSignedOut }: { f: typeof fetch; csrf: string; onDone: (r: ActionResult | undefined) => void; onSignedOut: () => void }) {
  const done = useRef(false);
  useEffect(() => {
    if (done.current) return;
    done.current = true;
    const q = new URLSearchParams(window.location.search);
    const state = q.get("state") ?? "";
    const code = q.get("error") ? "" : (q.get("code") ?? "");
    window.history.replaceState(null, "", "/handoffs"); // the address holds a state and a code: take them out of it and out of the history at once
    if (!state) { onDone(undefined); return; }
    void completeOpen(f, csrf, state, code).then((r) => {
      if (r.status === "signedOut") { onSignedOut(); return; }
      onDone(r.status === "ok" ? r.value : undefined);
    });
  }, [f, csrf, onDone, onSignedOut]);
  return h("main", { id: "main" }, h("h1", null, "Handoffs"), h("p", null, "Finishing opening the handoff"));
}
