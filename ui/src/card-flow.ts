import { createElement as h } from "react";
import { parseSseEventV2 } from "./contract_types/customer.js";
import { ContractError } from "./contract_types/_runtime.js";
import { SlotCard } from "./slot-card.js";
import { ClarificationCard, ConfirmationCard } from "./cards.js";

type Result = void | "accepted" | "expired" | "unavailable";
type TextResult = Result | "invalid";
type Props = {
  event: unknown;
  onChoice?: (clarificationId: string, optionId: string, requestId: string) => Result | Promise<Result>;
  onText?: (clarificationId: string, text: string, requestId: string) => TextResult | Promise<TextResult>;
  onResponse?: (confirmationId: string, response: "ACCEPT" | "DECLINE") => Result | Promise<Result>;
};

// Presentation only: the host obtains events from the core and supplies handlers.
// Authorization, eligibility and the final outcome are always server decisions.
export function CardFlow({ event: input, onChoice, onText, onResponse }: Props) {
  let event;
  try { event = parseSseEventV2(input); }
  catch (error) {
    if (!(error instanceof ContractError)) throw error;
    return h("p", { role: "status" }, "This is unavailable.");
  }
  if (event.event === "clarification") return "view" in event ? h(SlotCard, { card: event.view, onAnswer: onText }) : h(ClarificationCard, { card: event.card, onChoice });
  if (event.event === "confirmation") return h(ConfirmationCard, { card: event.card, onResponse });
  return null;
}
