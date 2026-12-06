import { createElement as h } from "react";
import { ContractError } from "./contract_types/operator.js";
import { parseApprovalPacketViewText } from "./approval-packet-json.js";
import { scanVisibleText } from "./privacy.js";
import type { MoneyV1Money } from "./contract_types/money_v1.js";

function money(value: MoneyV1Money): string {
  const minor = BigInt(value.amount_minor);
  const whole = (minor / 100n).toString().replace(/\B(?=(\d{3})+(?!\d))/gu, ",");
  const rest = Number(minor % 100n);
  return `${value.currency} ${whole}${rest ? ` and ${rest} kobo` : ""}`;
}

// Unmounted until the host supplies the verified packet binding, step-up and
// single-use response path. The view's codes and hashes are never displayed.
export function ApprovalPacketView({ packet: raw }: { packet: unknown }) {
  try {
    if (typeof raw !== "string") throw new ContractError("$", "raw view required");
    const p = parseApprovalPacketViewText(raw);
    const labels = [p.action.capability.label, p.action.summary, p.action.target, ...p.value.derivation.map(v => v.label), p.eligibility.reason.label,
      p.safety.slot_status.label, p.safety.connector_tier.label, ...p.safety.risk_signals.map(v => v.label), ...(p.safety.delegation ? [p.safety.delegation.actor_kind.label] : []), p.next_step.on_approve, p.next_step.on_decline];
    if (labels.some(value => scanVisibleText(value).length)) throw new ContractError("$", "unsafe display text");
    return h("section", { "aria-label": "Approval details" },
      h("h2", null, "Approval details"), h("p", null, p.action.capability.label), h("p", null, p.action.summary), h("p", null, "Target: ", p.action.target),
      h("p", null, "Total: ", money(p.value.total)), h("h3", null, "How the amount was worked out"),
      h("ul", null, ...p.value.derivation.map((part, index) => h("li", { key: index }, part.label, ": ", money(part.part)))),
      h("h3", null, "Why this can be considered"), h("p", null, p.eligibility.reason.label),
      h("h3", null, "Safety details"), h("p", null, p.safety.slot_status.label), h("p", null, p.safety.connector_tier.label),
      h("ul", null, ...p.safety.risk_signals.map((risk, index) => h("li", { key: index }, risk.label))),
      p.safety.delegation ? h("p", null, p.safety.delegation.actor_kind.label) : null,
      h("p", null, "If approved: ", p.next_step.on_approve), h("p", null, "If declined: ", p.next_step.on_decline),
      h("p", { role: "status" }, "Approval is not available yet."),
      h("button", { type: "button", disabled: true }, "Approve"), h("button", { type: "button", disabled: true }, "Decline"));
  } catch (error) {
    if (!(error instanceof ContractError)) throw error;
    return h("p", { role: "status" }, "Approval details are unavailable.");
  }
}
