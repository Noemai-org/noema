// UI-08 slice 4 (REQ-UI-003; WCAG 2.2 AA; A1901 item 4, A1905; design note 8 and 18): the approvals screen. The page shows what the backend verified and nothing else: the exact action, its masked target,
// the amount in words, the reasons and safety facts with the pack's labels, when it expires and its real state. The one write is the approver's answer; it starts at the backend, goes through the
// person's own fresh sign-in for that exact packet and comes back here with the backend's answer in the backend's words. No code, hash or token is drawn.
import { createElement as h, useCallback, useEffect, useRef, useState, type ReactNode } from "react";
import { startAction } from "./client.js";
import { approvalText, loadApprovals, loadPacket, moneyText, type Approval, type ApprovalFilter, type ApprovalList, type Packet } from "./approvals.js";
import { clockTime } from "./session.js";

type Props = { f: typeof fetch; csrf: string; refreshSeconds: number; canAnswer: boolean; refreshKey: number };

function PacketPanel({ p, approval, canAnswer, busy, onAnswer, onClose }: { p: Packet; approval: Approval; canAnswer: boolean; busy: boolean; onAnswer: (r: "ACCEPT" | "DECLINE") => void; onClose: () => void }) {
  const [ask, setAsk] = useState<"ACCEPT" | "DECLINE" | null>(null);
  const confirmRef = useRef<HTMLButtonElement | null>(null);
  useEffect(() => { if (ask) confirmRef.current?.focus(); }, [ask]);
  const may = canAnswer && approval.canAnswer;
  return h("section", { className: "console-capability", "aria-labelledby": "packet-title" },
    h("h2", { id: "packet-title" }, "What you are asked to approve"),
    h("dl", { className: "console-facts" },
      h("dt", null, "Action"), h("dd", null, p.summary),
      h("dt", null, "Capability"), h("dd", null, p.capability),
      h("dt", null, "Target"), h("dd", null, p.target),
      h("dt", null, "Amount"), h("dd", null, moneyText(p.total)),
      h("dt", null, "How the amount is made"), h("dd", null, h("ul", null, p.derivation.map((d, i) => h("li", { key: i }, `${d.op === "add" ? "Plus" : "Minus"}: ${d.label}, ${moneyText(d.part)}`)))),
      h("dt", null, "Why it is asked"), h("dd", null, p.reason),
      h("dt", null, "Effect slot"), h("dd", null, p.slot),
      h("dt", null, "Connector"), h("dd", null, p.tier),
      h("dt", null, "Risk signals"), h("dd", null, p.signals.length ? h("ul", null, p.signals.map((s) => h("li", { key: s }, s))) : "None named"),
      p.delegation ? h("dt", null, "Asked by") : null, p.delegation ? h("dd", null, p.delegation) : null,
      h("dt", null, "Expires"), h("dd", null, clockTime(p.expiresAt)),
      h("dt", null, "If you approve"), h("dd", null, p.onApprove),
      h("dt", null, "If you decline"), h("dd", null, p.onDecline)),
    may && !ask ? h("div", { className: "console-change" },
      h("button", { type: "button", className: "console-button", disabled: busy, onClick: () => setAsk("ACCEPT") }, "Approve"),
      h("button", { type: "button", disabled: busy, onClick: () => setAsk("DECLINE") }, "Decline")) : null,
    ask ? h("div", { className: "console-confirm", role: "group", "aria-label": ask === "ACCEPT" ? "Approve" : "Decline" },
      h("p", null, ask === "ACCEPT" ? "Approve this action? You will be asked to sign in again. Decurrent checks again before anything is sent." : "Decline this action? You will be asked to sign in again. Nothing will be sent."),
      h("button", { type: "button", ref: confirmRef, className: ask === "ACCEPT" ? "console-button" : "console-button console-button-danger", disabled: busy, onClick: () => onAnswer(ask) }, ask === "ACCEPT" ? "Yes, approve" : "Yes, decline"),
      h("button", { type: "button", onClick: () => setAsk(null) }, "Cancel")) : null,
    h("button", { type: "button", onClick: onClose }, "Close"));
}

export function Approvals({ f, csrf, refreshSeconds, canAnswer, refreshKey }: Props) {
  const [filter, setFilter] = useState<ApprovalFilter>("WAITING");
  const [list, setList] = useState<ApprovalList | undefined>();
  const [more, setMore] = useState<Approval[]>([]);
  const [cursor, setCursor] = useState<string | null>(null);
  const [state, setState] = useState<"loading" | "ready" | "failed" | "signedOut">("loading");
  const [lost, setLost] = useState(false);
  const [open, setOpen] = useState<Approval | undefined>();
  const [packet, setPacket] = useState<{ status: "loading" } | { status: "ok"; p: Packet } | { status: "failed" }>({ status: "loading" });
  const [busy, setBusy] = useState(false);
  const [problem, setProblem] = useState<string | undefined>();
  const seq = useRef(0);
  const extra = useRef(0);
  extra.current = more.length;

  const load = useCallback(async (initial: boolean) => {
    const mine = ++seq.current;
    if (initial) setState("loading");
    const r = await loadApprovals(f, filter, null);
    if (mine !== seq.current) return;
    if (r.status === "signedOut") { setState("signedOut"); return; }
    if (r.status === "ok") { setList(r.value); setMore([]); setCursor(r.value.nextCursor); setState("ready"); setLost(false); return; }
    if (initial) setState("failed"); else setLost(true); // a refresh that fails keeps the last verified list and says so
  }, [f, filter]);
  useEffect(() => { void load(true); }, [load]);
  useEffect(() => { if (refreshKey > 0) void load(false); }, [refreshKey, load]);
  useEffect(() => {
    if (!refreshSeconds) return undefined;
    const timer = setInterval(() => { if (extra.current === 0) void load(false); }, refreshSeconds * 1000);
    return () => clearInterval(timer);
  }, [load, refreshSeconds]);

  const review = useCallback((a: Approval) => {
    setOpen(a);
    setProblem(undefined);
    setPacket({ status: "loading" });
    void loadPacket(f, a.id).then((r) => setPacket(r.status === "ok" ? { status: "ok", p: r.value } : { status: "failed" }));
  }, [f]);

  const answer = useCallback((a: Approval, response: "ACCEPT" | "DECLINE") => {
    setBusy(true);
    setProblem(undefined);
    void startAction(f, csrf, { kind: "approval.answer", request_id: a.id, response }).then((r) => {
      if (r.status === "ok" && r.value.redirect) { window.location.assign(r.value.redirect); return; }
      setBusy(false);
      setProblem(r.status === "ok" && r.value.refused ? r.value.refused.text : "The answer could not be started. Nothing was changed. Try again.");
    });
  }, [f, csrf]);

  const showMore = useCallback(() => {
    if (!cursor) return;
    void loadApprovals(f, filter, cursor).then((r) => {
      if (r.status === "ok") { setMore((m) => [...m, ...r.value.items]); setCursor(r.value.nextCursor); } else setLost(true);
    });
  }, [f, filter, cursor]);

  const filters = h("div", { role: "group", "aria-label": "Show", className: "console-filter" },
    h("button", { type: "button", "aria-pressed": filter === "WAITING", onClick: () => setFilter("WAITING") }, "Waiting for a decision"),
    h("button", { type: "button", "aria-pressed": filter === "ALL", onClick: () => setFilter("ALL") }, "All approvals"));

  let body: ReactNode;
  if (state === "loading") body = h("p", null, "Loading the approvals");
  else if (state === "signedOut") body = h("p", { role: "alert" }, "Your session has ended. Sign in again.");
  else if (state === "failed" || !list) {
    body = h("section", { className: "console-empty" }, h("h2", null, "Approvals could not be loaded"), h("p", null, "Nothing is shown, because nothing could be verified. Try again."),
      h("button", { type: "button", className: "console-button", onClick: () => { void load(true); } }, "Try again"));
  } else {
    const items = [...list.items, ...more];
    body = items.length === 0
      ? h("section", { className: "console-empty" }, h("h2", null, filter === "WAITING" ? "Nothing is waiting for a decision." : "There are no approvals yet."), h("p", null, "When Decurrent needs a person to approve an action, it appears here."))
      : h("div", null,
        h("div", { className: "console-table-wrap" }, h("table", { className: "console-table" },
          h("caption", null, "Approvals, soonest expiry first for those waiting"),
          h("thead", null, h("tr", null, ["Action", "Target", "Amount", "Expires", "State", ""].map((c, i) => h("th", { key: i, scope: "col" }, c)))),
          h("tbody", null, items.map((a) => h("tr", { key: a.id },
            h("th", { scope: "row" }, a.summary),
            h("td", { "data-label": "Target" }, a.target),
            h("td", { "data-label": "Amount" }, a.money ? moneyText(a.money) : "No amount"),
            h("td", { "data-label": "Expires" }, clockTime(a.expiresAt)),
            h("td", { "data-label": "State" }, h("span", { className: `console-state console-state-${a.state === "AWAITING_DECISION" ? "waiting" : "other"}` }, a.stateText || approvalText(a.state))),
            h("td", null, a.packetAvailable ? h("button", { type: "button", className: "console-button", onClick: () => review(a) }, a.canAnswer && canAnswer ? "Review and answer" : "Review") : null)))))),
        cursor ? h("button", { type: "button", onClick: showMore }, "Show more") : null);
  }
  return h("main", { id: "main" },
    h("h1", null, "Approvals"),
    problem ? h("p", { role: "alert" }, `Not answered. ${problem}`) : null,
    lost && list ? h("p", { role: "status", className: "console-lost" }, `This list is as of ${clockTime(list.asOf)}. Live updates are lost.`) : null,
    !canAnswer ? h("p", { className: "console-sub" }, "Your role can read this list. Only an approver can answer.") : null,
    filters, body,
    open ? (packet.status === "loading" ? h("p", null, "Loading the request")
      : packet.status === "failed" ? h("section", { className: "console-empty" }, h("p", { role: "alert" }, "The request could not be shown, because it could not be verified. Nothing was changed."), h("button", { type: "button", onClick: () => setOpen(undefined) }, "Close"))
        : h(PacketPanel, { p: packet.p, approval: open, canAnswer, busy, onAnswer: (r) => answer(open, r), onClose: () => setOpen(undefined) })) : null);
}
