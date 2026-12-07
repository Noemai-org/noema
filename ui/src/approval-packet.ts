import { createElement as h } from "react";
import { ContractError } from "./contract_types/operator.js";
import { parseApprovalPacketText } from "./approval-packet-json.js";
import { scanVisibleText } from "./privacy.js";
import type { MoneyV1Money } from "./contract_types/money_v1.js";

// The packet's numbers are integer minor units. This conversion is exact and
// adds no decimal rounding; the whole and minor units are explicitly named.
function money(value: MoneyV1Money): string {
  const minor = BigInt(value.amount_minor);
  const whole = (minor / 100n).toString().replace(/\B(?=(\d{3})+(?!\d))/gu, ",");
  const remainder = Number(minor % 100n);
  return `${value.currency} ${whole}${remainder ? ` and ${remainder} kobo` : ""}`;
}

// Unmounted presentation slice. The packet schema provides internal reason and
// risk codes but no customer-safe explanation or verified binding. Until the
// core supplies those, never claim this is an approvable complete packet.
export function ApprovalPacket({ packet: input }: { packet: unknown }) {
  try {
    if (typeof input !== "string") throw new ContractError("$", "raw packet required");
    const packet = parseApprovalPacketText(input);
    const text = [packet.action.summary, packet.action.target, ...packet.value.derivation.map(p => p.label), packet.next_step.on_approve, packet.next_step.on_decline];
    if (text.some(part => scanVisibleText(part).length > 0)) throw new ContractError("$", "unsafe approval text");
    return h("section", { "aria-label": "Approval details" },
      h("h2", null, "Approval details"),
      h("p", null, packet.action.summary),
      h("p", null, "Target: ", packet.action.target),
      h("p", null, "Total: ", money(packet.value.total)),
      h("h3", null, "How the amount was worked out"),
      h("ul", null, ...packet.value.derivation.map((part, i) => h("li", { key: i }, part.label, ": ", money(part.part)))),
      h("p", null, "Connector Tier ", packet.safety.connector_tier),
      h("p", null, "If approved: ", packet.next_step.on_approve),
      h("p", null, "If declined: ", packet.next_step.on_decline),
      h("p", { role: "status" }, "Some approval details are unavailable."),
      h("button", { type: "button", disabled: true }, "Approve"),
      h("button", { type: "button", disabled: true }, "Decline"));
  } catch (error) {
    if (!(error instanceof ContractError)) throw error;
    return h("p", { role: "status" }, "Approval details are unavailable.");
  }
}
