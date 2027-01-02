// UI-08 slice 2 (REQ-UI-003, REQ-TRU-017, REQ-EXE-008; A2021, A2023, A1905; design note 6 and 10): the page's part of one action. It asks the backend to start the action, sends the browser to the
// enterprise's identity provider where the backend said, and on the way back asks the backend to confirm it, once. The page holds no token and no one-time ID, decides nothing about who may do
// what (the backend lists the actions of the session), and says plainly what happened or that it could not tell.
import { createElement as h, useCallback, useEffect, useRef, useState, type ReactNode } from "react";
import { confirmAction, startAction, type ActionBody } from "./client.js";
import type { ActionResult } from "./capabilities.js";
import { modeWord } from "./capabilities.js";

/** What the address says about a return from the provider: nothing is read from it but one of two words and the kind of the action. */
export function returnOf(search: string): { state: "ready" | "failed" | "none" } {
  const q = new URLSearchParams(search);
  const a = q.get("action");
  return { state: a === "ready" || a === "failed" ? a : "none" };
}

export type Outcome =
  | { kind: "none" }
  | { kind: "working"; text: string }
  | { kind: "done"; text: string; refused: boolean }
  | { kind: "unknown" }
  | { kind: "nothing" }
  | { kind: "failed" };

export const FAILED_TEXT = "That sign-in was not accepted. Nothing was changed.";
export const NOTHING_TEXT = "There is no action waiting to be confirmed. Nothing was changed.";
export const UNKNOWN_TEXT = "We could not confirm the result. Look at the current state before you try again: the change may have been made.";

/** The words for a confirmed result: the backend's own sentence for a refusal and for a stop or a release, and a plain sentence for a mode change that was made. */
export function resultText(r: ActionResult): { text: string; refused: boolean } {
  if (r.kind === "held") return { text: r.text, refused: r.result === "REFUSED" };
  if (r.kind === "approval") return { text: r.refused ? r.refused.text : r.text, refused: r.refused !== null };
  if (r.kind === "handoff") return { text: r.refused ? r.refused.text : r.text, refused: r.refused !== null };
  if (r.kind === "brake") return { text: r.refused ? r.refused.text : r.text, refused: r.refused !== null };
  if (r.refused) return { text: r.refused.text, refused: true };
  const a = r.applied;
  return { text: a ? `The mode was changed. Version ${a.version} is now the setting, and ${modeWord(a.effective)} is in force.` : "Nothing changed.", refused: false };
}

/** Runs the confirmation once when the browser comes back from the provider ready, and shows the failure when it came back refused. The address is cleaned at once so a reload does nothing twice. */
export function useReturn(f: typeof fetch, csrf: string, ready: boolean, onDone: () => void): Outcome {
  const [outcome, setOutcome] = useState<Outcome>({ kind: "none" });
  const ran = useRef(false);
  useEffect(() => {
    if (!ready || ran.current) return;
    const r = returnOf(window.location.search);
    if (r.state === "none") return;
    ran.current = true;
    window.history.replaceState(null, "", window.location.pathname);
    if (r.state === "failed") { setOutcome({ kind: "failed" }); return; }
    setOutcome({ kind: "working", text: "Confirming with Decurrent" });
    void confirmAction(f, csrf).then((res) => {
      if (res.status === "ok") {
        const t = resultText(res.value);
        setOutcome({ kind: "done", text: t.text, refused: t.refused });
      } else setOutcome(res.status === "gone" ? { kind: "nothing" } : { kind: "unknown" });
      onDone();
    });
  }, [f, csrf, ready, onDone]);
  return outcome;
}

export function OutcomeNote({ outcome, dismiss }: { outcome: Outcome; dismiss: () => void }) {
  if (outcome.kind === "none") return null;
  const body =
    outcome.kind === "working" ? outcome.text :
    outcome.kind === "done" ? outcome.text :
    outcome.kind === "unknown" ? UNKNOWN_TEXT : outcome.kind === "nothing" ? NOTHING_TEXT : FAILED_TEXT;
  const bad = outcome.kind === "failed" || outcome.kind === "unknown" || outcome.kind === "nothing" || (outcome.kind === "done" && outcome.refused);
  return h("section", { className: bad ? "console-outcome console-outcome-bad" : "console-outcome", role: bad ? "alert" : "status" },
    h("p", null, bad ? `Not done. ${body}` : body),
    outcome.kind === "working" ? null : h("button", { type: "button", onClick: dismiss }, "Dismiss"));
}

type Step = { kind: "idle" } | { kind: "ask" } | { kind: "going" } | { kind: "refused"; text: string } | { kind: "unavailable" };

/** The emergency stop and its release: one button, one plain question, then the sign-in the action needs (none for a stop, a fresh one for a release). */
export function StopControl({ f, csrf, on, actions }: { f: typeof fetch; csrf: string; on: boolean; actions: string[] }) {
  const [step, setStep] = useState<Step>({ kind: "idle" });
  const confirmRef = useRef<HTMLButtonElement | null>(null);
  const kind = on ? "brake.clear" : "brake.engage";
  const may = actions.includes(kind);
  useEffect(() => { if (step.kind === "ask") confirmRef.current?.focus(); }, [step]);
  const go = useCallback(() => {
    setStep({ kind: "going" });
    const body: ActionBody = { kind };
    void startAction(f, csrf, body).then((r) => {
      if (r.status !== "ok") { setStep({ kind: "unavailable" }); return; }
      if (r.value.redirect) { window.location.assign(r.value.redirect); return; }
      setStep({ kind: "refused", text: r.value.refused?.text ?? "Nothing was changed." });
    });
  }, [f, csrf, kind]);
  if (!may) return on ? h("p", { className: "console-note" }, "Only a person with permission can release the stop.") : null;
  const label = on ? "Release Decurrent" : "Stop Decurrent";
  const note: ReactNode =
    step.kind === "ask" ? h("div", { className: "console-confirm", role: "group", "aria-label": label },
      h("p", null, on ? "Release Decurrent for this tenant? You will be asked to sign in again. Releasing sends nothing that was held: that needs a new decision." : "Stop Decurrent for this tenant? Nothing new is sent until a person releases it. A stop does not need a fresh sign-in."),
      h("button", { type: "button", ref: confirmRef, className: on ? "console-button" : "console-button console-button-danger", onClick: go }, on ? "Yes, release Decurrent" : "Yes, stop Decurrent"),
      h("button", { type: "button", onClick: () => setStep({ kind: "idle" }) }, "Cancel")) :
    step.kind === "going" ? h("p", { role: "status" }, "Going to your sign-in") :
    step.kind === "refused" ? h("p", { role: "alert" }, `Not done. ${step.text}`) :
    step.kind === "unavailable" ? h("p", { role: "alert" }, "Not done. This is unavailable right now. Nothing was changed.") : null;
  return h("div", { className: "console-stop" },
    step.kind === "ask" || step.kind === "going" ? null : h("button", { type: "button", className: on ? "console-button" : "console-button console-button-danger", onClick: () => setStep({ kind: "ask" }) }, label),
    note);
}
