import { createElement, useEffect, useRef, useState } from "react";
import { hydrateRoot } from "react-dom/client";
import { Overlay } from "./overlay.js";
import { DemoHeader } from "./demo-header.js";
import { progressCopy } from "./progress-copy.js";
import { CustomerAnswer } from "./customer-answer.js";
import { CardFlow } from "./card-flow.js";
import { sendText, submitClarification, submitConfirmation, type TextResult } from "./card-submit.js";
import { followConversation, type LiveView } from "./live-conversation.js";
import { startConversation } from "./conversation-start.js";
import { parseMessageRequestV1 } from "./contract_types/customer.js";

const app = document.getElementById("app");
const root = app ? hydrateRoot(app, createElement(Overlay)) : undefined;

type HostContext = { baseUrl: string; sessionToken: string; investigationId?: string; maxPollingMs: number; maxResponseBytes?: number };

type Reply = "accepted" | "expired" | "invalid" | "unavailable";
type Told = { investigationId: string; cursor: number };

function LiveOverlay({ context }: { context: HostContext }) {
  const [view, setView] = useState<LiveView>({});
  const [lost, setLost] = useState(false);
  const [text, setText] = useState("");
  const [busy, setBusy] = useState(Boolean(context.investigationId));
  const [invalidMessage, setInvalidMessage] = useState(false);
  const shown = useRef<LiveView>({});
  const told = useRef<Told | null>(null);
  const request = useRef<AbortController | null>(null);
  const following = useRef<AbortController | null>(null);
  const message = useRef<{ text: string; requestId: string } | null>(null);
  const show = (next: LiveView) => { shown.current = next; setView(next); };

  // Shows the conversation until it waits for the person or has ended. A new follow replaces the one before.
  const follow = (host: AbortController, at: Told) => {
    following.current?.abort();
    const controller = new AbortController();
    following.current = controller;
    host.signal.addEventListener("abort", () => controller.abort(), { once: true });
    told.current = at;
    setBusy(true);
    setLost(false);
    void followConversation({ ...context, investigationId: at.investigationId, after: at.cursor, view: shown.current, signal: controller.signal, onView: show })
      .then((end) => {
        if (controller.signal.aborted) return;
        told.current = { ...at, cursor: end.cursor };
        setBusy(false);
        setLost(end.lost);
      })
      .catch(() => { if (!controller.signal.aborted) { setBusy(false); setLost(true); } });
  };

  useEffect(() => {
    const host = new AbortController();
    request.current = host;
    message.current = null;
    told.current = null;
    show({});
    setText("");
    setInvalidMessage(false);
    setLost(false);
    setBusy(false);
    if (context.investigationId) follow(host, { investigationId: context.investigationId, cursor: 0 });
    return () => host.abort();
  }, [context]);

  // After a reply is taken, or refused because the core has gone on, what the core says next is shown.
  const replied = (host: AbortController, at: Told, result: Reply, investigationId = at.investigationId): Reply => {
    if (host.signal.aborted || (result !== "accepted" && result !== "expired")) return result;
    if (investigationId !== at.investigationId) show({});
    follow(host, investigationId === at.investigationId ? at : { investigationId, cursor: 0 });
    return result;
  };
  const reply = async (send: (shared: { baseUrl: string; sessionToken: string; signal: AbortSignal; conversationRef: string }) => Promise<Reply | TextResult>): Promise<Reply> => {
    const host = request.current;
    const at = told.current;
    if (!host || host.signal.aborted || !at) return "unavailable";
    const answer = await send({ baseUrl: context.baseUrl, sessionToken: context.sessionToken, signal: host.signal, conversationRef: at.investigationId });
    return typeof answer === "string" ? replied(host, at, answer) : replied(host, at, answer.result, answer.investigationId);
  };

  const send = async () => {
    const host = request.current;
    if (busy || !host || host.signal.aborted) return;
    if (message.current?.text !== text) message.current = { text, requestId: crypto.randomUUID() };
    const { requestId } = message.current;
    try {
      parseMessageRequestV1({ request_id: requestId, text });
    } catch {
      setInvalidMessage(true);
      return;
    }
    setBusy(true);
    setInvalidMessage(false);
    setLost(false);
    try {
      if (told.current) {
        const result = await reply((shared) => sendText({ ...shared, text, requestId }));
        if (host.signal.aborted) return;
        if (result === "accepted") { message.current = null; setText(""); return; }
        if (result !== "expired") setBusy(false);
        if (result === "unavailable") setLost(true);
        if (result === "invalid") setInvalidMessage(true);
        return;
      }
      const investigationId = await startConversation({ ...context, request: { request_id: requestId, text }, signal: host.signal });
      if (host.signal.aborted) return;
      if (!investigationId) { setLost(true); return; } // the core may have taken it: a first message is never sent twice by the page
      message.current = null;
      setText("");
      follow(host, { investigationId, cursor: 0 });
    } catch {
      if (!host.signal.aborted) { setBusy(false); setLost(true); }
    }
  };

  const question = view.question && (view.question.event === "clarification" ? view.state === "needs_input" : view.state === "needs_confirmation") ? view.question : undefined;
  return createElement("main", { className: "overlay", "aria-label": "Decurrent" },
    createElement(DemoHeader),
    createElement("section", { "aria-label": "Messages", "aria-live": "polite" },
      lost ? createElement("p", { role: "status" }, "Connection lost.") : null,
      view.state ? createElement("p", { role: "status" }, progressCopy(view.state)) : null,
      question ? createElement(CardFlow, {
        event: question,
        onChoice: async (_id, optionId, requestId) => question.event === "clarification" && "card" in question
          ? await reply((shared) => submitClarification({ ...shared, card: question.card, optionId, requestId })) as Exclude<Reply, "invalid"> : "unavailable",
        onText: (clarificationId, words, requestId) => reply((shared) => sendText({ ...shared, clarificationId, text: words, requestId })),
        onResponse: async (_id, response) => question.event === "confirmation"
          ? await reply((shared) => submitConfirmation({ ...shared, card: question.card, response })) as Exclude<Reply, "invalid"> : "unavailable",
      }) : null,
      view.answer ? createElement(CustomerAnswer, { answer: view.answer }) : null),
    createElement("label", { htmlFor: "message" }, "Your message"),
    createElement("textarea", { id: "message", name: "message", rows: 3, value: text, onChange: (event: React.ChangeEvent<HTMLTextAreaElement>) => { setText(event.currentTarget.value); setInvalidMessage(false); } }),
    invalidMessage ? createElement("p", { role: "status" }, "Enter a message between 1 and 2,000 characters.") : null,
    createElement("div", { className: "actions" },
      createElement("button", { type: "button", disabled: busy || question !== undefined || !text.trim(), onClick: () => { void send(); } }, "Send"),
      createElement("button", { type: "button", disabled: true }, "Push to talk")));
}

// The host provides the session and, for a page loaded again, the investigation to go on with. The page itself stores neither.
export function configureOverlay(context: HostContext): void {
  if (!root) throw new Error("The overlay is unavailable.");
  root.render(createElement(LiveOverlay, { context: { ...context } }));
}
