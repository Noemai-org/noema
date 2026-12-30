// UI-08, the control on a held action (REQ-UI-003; WCAG 2.2 AA; AGENTS.md section 7; the Steward's O9 of docs#485; A2381): what the page draws for one held action, and the popup that asks for the decision. The page draws
// what the backend returned, in the words of labels.ts, and the controls the backend listed, each enabled or disabled as it said, with its reason. It derives no permission and no state. The popup shows the
// exact action, target, hold reason and evidence as sent, asks for the person's own reason, and sends one decision once; what the backend answers is shown as it is said.
import { createElement as h, useCallback, useEffect, useRef, useState, type KeyboardEvent, type ReactNode } from "react";
import { CONTROL_HELP, CONTROL_WORDS, EXECUTION_STATE_HELP, EXECUTION_STATE_WORDS, OBSERVED_WORDS } from "./labels.js";
import { decisionBody, loadHeld, nextFocus, reasonProblem, sendHeld, type ControlKind, type HeldAction } from "./held.js";

export type DialogResult = { kind: "recorded"; text: string } | { kind: "refused"; text: string } | { kind: "unknown" };

const UNKNOWN_TEXT = "We could not confirm the result. Look at the current state of the action before you try again: the decision may have been taken.";

/** The state, the hold and the controls of one held action, as the backend listed them. */
export function HeldSummary({ held, onChoose }: { held: HeldAction; onChoose: (kind: ControlKind) => void }): ReactNode {
  return h("section", { className: "console-held", "aria-labelledby": "held-heading" },
    h("h3", { id: "held-heading" }, "This action"),
    h("p", null, h("span", { className: "console-state console-state-other" }, EXECUTION_STATE_WORDS[held.state])),
    h("p", { className: "console-sub" }, EXECUTION_STATE_HELP[held.state]),
    held.holdReason ? h("p", null, h("strong", null, "Why it is held: "), held.holdReason) : null,
    held.advice ? h("p", { className: "console-note" }, held.advice) : null,
    held.controls.length === 0 ? null : h("ul", { className: "console-held-controls" }, held.controls.map((c) => h("li", { key: c.kind },
      h("button", { type: "button", className: c.kind === "REFUSE" ? "console-button console-button-danger" : "console-button", disabled: !c.enabled, "aria-describedby": c.enabled ? undefined : `held-why-${c.kind}`, onClick: () => onChoose(c.kind) }, CONTROL_WORDS[c.kind]),
      c.reason === null ? null : h("p", { id: `held-why-${c.kind}`, className: "console-sub" }, c.reason)))));
}

type DialogProps = {
  held: HeldAction;
  kind: ControlKind;
  busy: boolean;
  result: DialogResult | null;
  problem: string | null;
  onSubmit: (reason: string, observed: "HAPPENED" | "DID_NOT_HAPPEN" | null) => void;
  onClose: () => void;
};

/** The confirmation popup: an accessible modal dialog. The focus starts in it and stays in it, Escape closes it, and it shows exactly what is being decided. */
export function HeldDialog({ held, kind, busy, result, problem, onSubmit, onClose }: DialogProps): ReactNode {
  const root = useRef<HTMLDivElement | null>(null);
  const [reason, setReason] = useState("");
  const [observed, setObserved] = useState<"HAPPENED" | "DID_NOT_HAPPEN" | null>(null);
  const done = result !== null && (result.kind === "recorded" || result.kind === "unknown");
  useEffect(() => {
    const first = root.current?.querySelector<HTMLElement>("textarea, input, button");
    first?.focus();
  }, []);
  const onKey = (e: KeyboardEvent<HTMLDivElement>) => {
    if (e.key === "Escape") {
      if (!busy) { e.stopPropagation(); onClose(); }
      return;
    }
    const all = Array.from(root.current?.querySelectorAll<HTMLElement>("textarea, input, button:not([disabled])") ?? []);
    const to = nextFocus(e.key, e.shiftKey, all.indexOf(document.activeElement as HTMLElement), all.length);
    if (to !== null) { e.preventDefault(); all[to]?.focus(); }
  };
  const needsReason = kind !== "RECHECK";
  const needsSeen = kind === "RECORD_OUTCOME";
  const missing = needsSeen && observed === null ? "Say what you saw." : null;
  const submit = (e: { preventDefault: () => void }) => {
    e.preventDefault();
    if (busy || done) return;
    onSubmit(reason, observed);
  };
  return h("div", { className: "console-dialog-backdrop" },
    h("div", { ref: root, className: "console-dialog", role: "dialog", "aria-modal": "true", "aria-labelledby": "held-title", "aria-describedby": "held-help", onKeyDown: onKey },
      h("h2", { id: "held-title" }, CONTROL_WORDS[kind]),
      h("p", { id: "held-help" }, CONTROL_HELP[kind]),
      h("dl", { className: "console-facts" },
        h("dt", null, "Action"), h("dd", null, held.action),
        h("dt", null, "Target"), h("dd", null, held.target ?? "No target"),
        h("dt", null, "State"), h("dd", null, EXECUTION_STATE_WORDS[held.state]),
        h("dt", null, "Why it is held"), h("dd", null, held.holdReason ?? "Not held"),
        held.evidence.length === 0 ? [h("dt", { key: "e" }, "Evidence"), h("dd", { key: "ev" }, "None")] : held.evidence.flatMap((x, i) => [h("dt", { key: `t${i}` }, x.label), h("dd", { key: `d${i}` }, x.value)])),
      h("form", { onSubmit: submit, noValidate: true }, // the page says why in its own alert: the browser's own bubble for an empty required field would stop the submit before the page could
        needsSeen ? h("fieldset", null, h("legend", null, "What you saw"),
          (["HAPPENED", "DID_NOT_HAPPEN"] as const).map((o) => h("label", { key: o }, h("input", { type: "radio", name: "held-seen", value: o, checked: observed === o, onChange: () => setObserved(o), disabled: busy || done }), ` ${OBSERVED_WORDS[o]}`))) : null,
        needsReason ? h("div", null,
          h("label", { htmlFor: "held-reason" }, "Your reason"),
          h("textarea", { id: "held-reason", name: "reason", required: true, rows: 4, value: reason, disabled: busy || done, "aria-invalid": problem ? "true" : undefined, onChange: (e: { target: { value: string } }) => setReason(e.target.value) })) : null,
        problem || missing ? h("p", { role: "alert", className: "console-note" }, problem ?? missing) : null,
        result ? h("p", { role: result.kind === "recorded" ? "status" : "alert", className: "console-note" }, result.kind === "unknown" ? UNKNOWN_TEXT : result.text) : null,
        h("div", { className: "console-dialog-actions" },
          done ? null : h("button", { type: "submit", className: kind === "REFUSE" ? "console-button console-button-danger" : "console-button", disabled: busy }, busy ? "Working…" : CONTROL_WORDS[kind]),
          h("button", { type: "button", disabled: busy, onClick: onClose }, done ? "Close" : "Cancel")))));
}

type Load = { kind: "loading" } | { kind: "none" } | { kind: "failed" } | { kind: "ok"; held: HeldAction };

/** The held action's part of the one-action screen: it reads the hold, draws it, and runs one decision through the popup. A 404 draws nothing. */
export function HeldPanel({ f, csrf, actionRef, onDone }: { f: typeof fetch; csrf: string; actionRef: string; onDone: () => void }): ReactNode {
  const [load, setLoad] = useState<Load>({ kind: "loading" });
  const [kind, setKind] = useState<ControlKind | null>(null);
  const [busy, setBusy] = useState(false);
  const [problem, setProblem] = useState<string | null>(null);
  const [result, setResult] = useState<DialogResult | null>(null);
  const sending = useRef(false);
  const opener = useRef<HTMLElement | null>(null);
  const read = useCallback(async () => {
    const r = await loadHeld(f, actionRef);
    setLoad(r.status === "ok" ? { kind: "ok", held: r.value } : r.status === "gone" ? { kind: "none" } : { kind: "failed" });
  }, [f, actionRef]);
  useEffect(() => { void read(); }, [read]);
  const choose = (k: ControlKind) => { opener.current = document.activeElement as HTMLElement | null; setKind(k); setResult(null); setProblem(null); };
  const close = () => {
    const changed = result !== null;
    setKind(null);
    setResult(null);
    setProblem(null);
    void read();
    if (changed) onDone();
    opener.current?.focus();
  };
  const submit = (held: HeldAction, k: ControlKind) => (reason: string, observed: "HAPPENED" | "DID_NOT_HAPPEN" | null) => {
    if (sending.current) return; // one decision, once: a second click while the first is out sends nothing
    const p = k === "RECHECK" ? null : reasonProblem(reason);
    if (p) { setProblem(p); return; }
    sending.current = true;
    setBusy(true);
    setProblem(null);
    void sendHeld(f, csrf, held.ref, decisionBody(k, held.version, reason, observed)).then((r) => {
      setBusy(false);
      if (r.status === "ok") setResult(r.value.result === "RECORDED" ? { kind: "recorded", text: r.value.text } : { kind: "refused", text: r.value.text });
      else setResult({ kind: "unknown" });
      sending.current = r.status === "ok" && r.value.result === "REFUSED" ? false : true; // after a decision with no clear answer, or one recorded, the popup sends no more; closing it reads the hold again
    });
  };
  useEffect(() => { if (kind === null) sending.current = false; }, [kind]);
  if (load.kind === "loading" || load.kind === "none") return null;
  if (load.kind === "failed") return h("p", { role: "status", className: "console-note" }, "The hold on this action could not be read.");
  return h("div", null,
    h(HeldSummary, { held: load.held, onChoose: choose }),
    kind === null ? null : h(HeldDialog, { held: load.held, kind, busy, result, problem, onSubmit: submit(load.held, kind), onClose: close }));
}
