import { createElement as h, useRef, useState, type ChangeEvent } from "react";
import { parseClarificationViewV1, type ClarificationViewV1 } from "./contract_types/customer.js";
import { parseMessageRequestV1 } from "./contract_types/customer.js";
import { ContractError } from "./contract_types/_runtime.js";
import { scanVisibleText } from "./privacy.js";

type Result = void | "accepted" | "expired" | "invalid" | "unavailable";
type Props = { card: unknown; onAnswer?: (id: string, text: string, requestId: string) => Result | Promise<Result> };

export function SlotCard({ card: input, onAnswer }: Props) {
  try {
    const card = parseClarificationViewV1(input);
    if (card.accepted_input !== "TEXT" || scanVisibleText(card.question).length) return h("p", { role: "status" }, "This card is unavailable.");
    return h(SlotView, { card, onAnswer, key: card.clarification_id });
  } catch (error) {
    if (!(error instanceof ContractError)) throw error;
    return h("p", { role: "status" }, "This card is unavailable.");
  }
}

function SlotView({ card, onAnswer }: { card: ClarificationViewV1; onAnswer?: Props["onAnswer"] }) {
  const [text, setText] = useState("");
  const [locked, setLocked] = useState(false);
  const [retry, setRetry] = useState(false);
  const [expired, setExpired] = useState(false);
  const [invalid, setInvalid] = useState(false);
  const selected = useRef<{ text: string; requestId: string } | null>(null);
  const inFlight = useRef(false);
  const submit = async () => {
    if (!onAnswer || !selected.current || inFlight.current) return;
    inFlight.current = true;
    setRetry(false);
    try {
      const result = await onAnswer(card.clarification_id, selected.current.text, selected.current.requestId);
      if (result === "unavailable") setRetry(true);
      if (result === "expired") setExpired(true);
      if (result === "invalid") { selected.current = null; setLocked(false); setInvalid(true); } // the core could not use the words: nothing was recorded, and new words are a new request
    } catch { setRetry(true); }
    finally { inFlight.current = false; }
  };
  const choose = () => {
    if (!onAnswer || selected.current) return;
    const requestId = crypto.randomUUID();
    try { parseMessageRequestV1({ request_id: requestId, clarification_id: card.clarification_id, text }); }
    catch (error) {
      if (!(error instanceof ContractError)) throw error;
      setInvalid(true);
      return;
    }
    selected.current = { text, requestId };
    setLocked(true);
    setInvalid(false);
    void submit();
  };
  return h("section", { "aria-label": "Clarification" },
    h("p", null, card.question),
    h("label", null, "Your answer", h("input", { value: text, disabled: locked || !onAnswer, onChange: (event: ChangeEvent<HTMLInputElement>) => setText(event.target.value) })),
    h("button", { type: "button", disabled: locked || !onAnswer, onClick: choose }, "Send"),
    invalid ? h("p", { role: "status" }, "Please check your answer.") : null,
    retry && !expired ? h("button", { type: "button", onClick: () => { if (retry) void submit(); } }, "Try again") : null,
    expired ? h("p", { role: "status" }, "This has changed. Let me check again.") : null,
  );
}
