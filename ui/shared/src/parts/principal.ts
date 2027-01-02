import { createElement as h, type ReactNode } from "react";
import { Button } from "./basic.js";
import { shell, type Stateful } from "./types.js";

// The parts the principal's page needs (design v3.3 sections 8.4, 8.6 and 8.7). Each takes data and words; none holds a sentence. The fixed-by-safety items (11A) are in the structure of these parts and a test holds each:
// Yes and No equal and never preselected, no countdown, nothing switched on by default, the verified packet above the fold, no agent-written text on a decision.

export interface PacketWords {
  heading: string; agentLead: string; approved: string; notApproved: string; doingLead: string; recordLead: string; verifiedLead: string; valuesLead: string; undoable: string; notUndoable: string;
  no: string; yes: string; details: string;
}
export interface PacketData {
  agent: { name: string; madeBy: string; enterpriseApproved: boolean };
  doing: string;                                   // what will be done, composed by the backend from the contract, never written by the agent
  record: { name: string; verifiedFact: string };  // to which record, and the one fact Decurrent verified about it
  keyValues: { label: string; value: string }[];
  undoable: boolean;
  answerAction: string;                            // where the answer goes: a form post, so no script is needed to decide
}
/** The confirmation packet: five things above the fold, then No and Yes, large, equal, neither preselected, no countdown. "Details" opens below. */
export function ConfirmationPacket(p: Stateful & { words: PacketWords; data: PacketData; details?: ReactNode }): ReactNode {
  const d = p.data, w = p.words;
  return shell("ds-packet", p, () => h("form", { method: "post", action: d.answerAction },
    h("h1", { className: "ds-page-title" }, w.heading),
    h("p", null, h("span", null, `${w.agentLead} `), h("strong", null, d.agent.name), h("span", null, ` · ${d.agent.madeBy} · ${d.agent.enterpriseApproved ? w.approved : w.notApproved}`)),
    h("p", null, h("span", null, `${w.doingLead} `), h("strong", null, d.doing)),
    h("p", null, h("span", null, `${w.recordLead} `), h("strong", null, d.record.name), h("span", null, ` · ${w.verifiedLead} ${d.record.verifiedFact}`)),
    h("dl", { className: "ds-values" }, h("dt", { className: "ds-sr" }, w.valuesLead), ...d.keyValues.flatMap((kv) => [h("dt", { key: `k${kv.label}` }, kv.label), h("dd", { key: `v${kv.label}`, className: "ds-mono" }, kv.value)])),
    h("p", null, d.undoable ? w.undoable : w.notUndoable),
    h("div", { className: "ds-answers" }, h(Button, { label: w.no, name: "answer", value: "no", equal: true }), h(Button, { label: w.yes, name: "answer", value: "yes", equal: true })),
    p.details ? h("details", { className: "ds-details" }, h("summary", null, w.details), p.details) : null));
}

export interface PickOption { id: string; facts: { label: string; value: string }[] }
/** Options that differ by facts the server computed; "None of these" is always there and nothing is preselected. */
export function TargetPick(p: Stateful & { name: string; legend: string; options: PickOption[]; none: string }): ReactNode {
  return shell("ds-pick", p, () => h("fieldset", { className: "ds-fieldset" }, h("legend", null, p.legend),
    ...p.options.map((o) => h("label", { key: o.id, className: "ds-choice" }, h("input", { type: "radio", name: p.name, value: o.id }), h("span", null, o.facts.map((f) => `${f.label}: ${f.value}`).join(" · ")))),
    h("label", { className: "ds-choice" }, h("input", { type: "radio", name: p.name, value: "none" }), h("span", null, p.none))));
}

export interface ConsentChoice { key: "look" | "change" | "sensitive"; label: string; help: string; selected?: boolean }
/** Look, Change (asks me every time), Sensitive: nothing is switched on by default and Look is not pre-selected. A choice is on only if the caller says the person already chose it. */
export function ConsentGroup(p: Stateful & { legend: string; choices: ConsentChoice[] }): ReactNode {
  return shell("ds-consent", p, () => h("fieldset", { className: "ds-fieldset" }, h("legend", null, p.legend),
    ...p.choices.map((c) => h("label", { key: c.key, className: "ds-choice" }, h("input", { type: "checkbox", name: "consent", value: c.key, defaultChecked: c.selected === true }), h("span", null, h("strong", null, c.label), h("span", { className: "ds-faded" }, c.help))))));
}

export interface AgentCardData {
  name: string; publisher: string; looksAt: string[]; changesAlone: string[]; limits: string[]; expires: string; lastActivity: string;
  enterpriseRestrictions: string[]; personGrants: string[];
}
export interface AgentCardWords { publisher: string; looksAt: string; changesAlone: string; limits: string; expires: string; lastActivity: string; enterprise: string; yours: string; none: string }
/** An agent: who made it, what it can look at, what it can change alone, its limits, its expiry and last activity; the enterprise's restrictions and the person's own grants are shown apart. */
export function AgentCard(p: Stateful & { words: AgentCardWords; data: AgentCardData }): ReactNode {
  const list = (key: string, title: string, items: string[]) => h("div", { key, className: "ds-agent-list" }, h("h3", { className: "ds-label" }, title), items.length === 0 ? h("p", { className: "ds-faded" }, p.words.none) : h("ul", null, ...items.map((i) => h("li", { key: i }, i))));
  return shell("ds-agent", p, () => [h("h2", { key: "n", className: "ds-section-title" }, p.data.name), h("p", { key: "p", className: "ds-faded" }, `${p.words.publisher} ${p.data.publisher}`),
    list("l", p.words.looksAt, p.data.looksAt), list("c", p.words.changesAlone, p.data.changesAlone), list("m", p.words.limits, p.data.limits),
    h("p", { key: "e", className: "ds-mono" }, `${p.words.expires} ${p.data.expires} · ${p.words.lastActivity} ${p.data.lastActivity}`),
    h("div", { key: "r", className: "ds-apart" }, list("er", p.words.enterprise, p.data.enterpriseRestrictions), list("pg", p.words.yours, p.data.personGrants))]);
}

export type ActivityState = "waiting" | "progress" | "done" | "notdone";
/** One line of activity, in one of the four states, each with an icon and its words. */
export function ActivityRow(p: { state: ActivityState; label: string; stateWord: Record<ActivityState, string>; href: string }): ReactNode {
  return h("li", { className: `ds-activity ds-activity-${p.state}` }, h("span", { className: `ds-icon ds-icon-${p.state}`, "aria-hidden": "true" }), h("span", { className: "ds-chip" }, p.stateWord[p.state]), h("a", { className: "ds-link", href: p.href }, p.label));
}

export function ReceiptLine(p: { reference: string; when: string; label: string; href: string }): ReactNode {
  return h("p", { className: "ds-receipt" }, h("a", { className: "ds-link", href: p.href }, p.label), h("span", { className: "ds-mono" }, ` ${p.reference} · ${p.when}`));
}

/** "Acting for someone else": shown above everything when the principal acts for another, by a masked reference, never a name. */
export function ActingForBanner(p: { lead: string; reference: string; href: string; leave: string }): ReactNode {
  return h("div", { className: "ds-acting", role: "note" }, h("span", null, `${p.lead} `), h("strong", { className: "ds-mono" }, p.reference), h("a", { className: "ds-link", href: p.href }, p.leave));
}

export type HoldKind = "held" | "refused" | "unknown";
export interface HoldData { kind: HoldKind; waitingFor: string; repeat: boolean; looksAgain?: string; next: { label: string; href: string } }
export interface HoldWords { heading: Record<HoldKind, string>; waitingFor: string; doNotRepeat: string; mayRepeat: string; looksAgain: string }
/** The message for a held, refused or unknown action: what is waited for, whether to repeat it or not, and when Decurrent looks again. It never offers a send for an unknown result. */
export function StateMessage(p: { words: HoldWords; data: HoldData }): ReactNode {
  const d = p.data, w = p.words;
  return h("section", { className: `ds-part ds-hold ds-hold-${d.kind}`, role: "alert" }, h("h2", { className: "ds-section-title" }, w.heading[d.kind]),
    h("p", null, `${w.waitingFor} ${d.waitingFor}`), h("p", { className: "ds-strong" }, d.repeat ? w.mayRepeat : w.doNotRepeat),
    d.looksAgain ? h("p", { className: "ds-faded" }, `${w.looksAgain} ${d.looksAgain}`) : null, h("a", { className: "ds-link", href: d.next.href }, d.next.label));
}
