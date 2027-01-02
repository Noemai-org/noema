import type { ReactNode } from "react";
import { useStr } from "../copy.js";

const STATES = ["ok", "refused", "denied", "unavailable", "too-large", "not-found", "unreadable", "signed-out", "busy", "empty"] as const;
const HEADLINES = ["valid", "invalid", "passed", "not-passed", "pass", "fail", "incomplete", "rehearsal", "reported", "run-passed", "run-failed", "reset-done", "applied", "signed", "found", "none", "listed", "no-held", "decided", "attested", "measured"] as const;
const WORDS = ["execute", "refuse", "hold", "handoff", "override", "not-committed", "committed-not-sent", "sent-result-unknown", "verified-happened", "verified-did-not-happen", "tier-a", "tier-b", "tier-c"] as const;
const VERDICTS = ["held", "got-through", "unobservable"] as const;
const STATUSES = ["passed", "failed", "blocked", "not-run", "not-applicable"] as const;

/** A form that posts to a real sandbox route. Its words are attributes of the form, so the browser script holds none (design v3.2 11A). */
export function Form({ id, children, decisions = false }: { id: string; children: ReactNode; decisions?: boolean }) {
  const a: Record<string, string> = { "data-label-reference": useStr("form.label.reference") };
  for (const s of STATES) a[`data-msg-${s}`] = useStr(`form.msg.${s}`);
  for (const h of HEADLINES) a[`data-headline-${h}`] = useStr(`form.headline.${h}`);
  for (const w of WORDS) a[`data-word-${w}`] = useStr(`form.word.${w}`);
  for (const v of VERDICTS) a[`data-verdict-${v}`] = useStr(`attack.${v.toUpperCase().replace("-", "_")}`);
  for (const s of STATUSES) a[`data-status-${s}`] = useStr(`status.${s.replace("-", "_")}`);
  return (
    <form data-part="form" data-form={id} noValidate {...a}>
      {children}
      <div className="actions">
        {decisions ? (
          <>
            <button type="submit" className="btn" data-decision="refuse" data-primary="true">{useStr("form.held.refuse")}</button>
            <button type="submit" className="btn" data-decision="override">{useStr("form.held.override")}</button>
          </>
        ) : <button type="submit" className="btn" data-primary="true">{useStr(`form.${id}.submit`)}</button>}
      </div>
      <div role="status" aria-live="polite" className="form-result" />
    </form>
  );
}

/** One labelled field. `kind` picks the control; the label is always a real label. */
export function FormField({ id, form, kind, labelKey, children }: { id: string; form: string; kind: "text" | "area" | "select"; labelKey?: string; children?: ReactNode }) {
  const label = useStr(labelKey ?? `form.${form}.label.${id}`);
  const fid = `${form}-${id}`;
  return (
    <div className="field">
      <label htmlFor={fid}>{label}</label>
      {kind === "area" ? <textarea id={fid} name={id} rows={12} spellCheck={false} /> : kind === "text" ? <input id={fid} name={id} type="text" autoComplete="off" spellCheck={false} /> : <select id={fid} name={id}>{children}</select>}
    </div>
  );
}
