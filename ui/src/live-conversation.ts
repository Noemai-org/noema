import type { InvestigationResponseV1, SseEventV2 } from "./contract_types/customer.js";
import { isSecureInvestigationTarget } from "./investigation-client.js";
import { fetchWithRetries, wait } from "./polling.js";
import { readEventStream, StreamInterruptedError, StreamProtocolError } from "./sse-reader.js";
import { POLL_INTERVAL_MS, POLL_MAX_DURATION_MS, RESPONSE_FRAME_LIMIT_BYTES } from "./transport-limits.js";

type Stage = InvestigationResponseV1["state"];
type Question = Extract<SseEventV2, { event: "clarification" | "confirmation" }>;

/** What the overlay shows of one conversation. Every member comes from the core: its state, the question that waits for the person, and the recorded answer. */
export interface LiveView { state?: Stage; question?: Question; answer?: InvestigationResponseV1["last_answer"] }

interface FollowInput {
  baseUrl: string;
  sessionToken: string;
  investigationId: string;
  maxPollingMs: number;
  /** The last event already told, 0 for none. */
  after: number;
  /** What is shown now. */
  view: LiveView;
  signal?: AbortSignal;
  onView: (view: LiveView) => void;
}

const waitsFor = { clarification: "needs_input", confirmation: "needs_confirmation" } as const;
const isBusy = (state: Stage | undefined) => state === undefined || state === "understanding" || state === "working";

/** A question stays only while the core is in the state that waits for its reply, and an answer until the core reads a new message. */
function inState(view: LiveView, state: Stage): LiveView {
  const next: LiveView = { state };
  if (view.question && waitsFor[view.question.event] === state) next.question = view.question;
  if (view.answer && state !== "understanding") next.answer = view.answer;
  return next;
}

export function reduceView(view: LiveView, event: SseEventV2): LiveView {
  switch (event.event) {
    case "progress": return inState(view, event.state);
    case "clarification":
    case "confirmation": return { ...view, question: event };
    case "answer": return { ...view, answer: event.answer };
    case "error": return view; // a failure of the stream, not a state: the state is read again
  }
}

class CaughtUp extends Error {}

async function readEvents(input: FollowInput, cursor: number, onEvent: (event: SseEventV2, cursor: number) => void, onIdle: () => void): Promise<void> {
  const url = new URL(`/v1/conversations/${encodeURIComponent(input.investigationId)}/events`, input.baseUrl);
  if (!isSecureInvestigationTarget(url) || !input.sessionToken) throw new StreamProtocolError();
  const response = await fetch(url, {
    method: "GET", headers: { Authorization: `Bearer ${input.sessionToken}`, ...(cursor > 0 ? { "Last-Event-ID": String(cursor) } : {}) },
    credentials: "omit", cache: "no-store", redirect: "error", signal: input.signal,
  });
  await readEventStream(response, (event, id) => {
    if (event.event === "error" && id === "") throw new StreamInterruptedError(); // the route's own failure: it ends the stream
    if (!/^[1-9][0-9]{0,15}$/u.test(id) || Number(id) <= cursor) throw new StreamProtocolError();
    cursor = Number(id);
    onEvent(event, cursor);
  }, RESPONSE_FRAME_LIMIT_BYTES, onIdle);
}

/**
 * Shows a conversation from the core's state and events until it waits for the person or has ended, for no longer than the host's limit. It reads the state first and after every drop, and goes on after the
 * last event it has. A follow that goes on after a reply (`after` above 0) ends only on something new, so the question just answered is never taken for the next one.
 */
export async function followConversation(input: FollowInput): Promise<{ lost: boolean; cursor: number }> {
  let { view, after: cursor } = input;
  if (!Number.isSafeInteger(input.maxPollingMs) || input.maxPollingMs <= 0) return { lost: true, cursor };
  const controller = new AbortController();
  const abort = () => controller.abort();
  let expired = false;
  if (input.signal?.aborted) abort();
  input.signal?.addEventListener("abort", abort, { once: true });
  const timer = setTimeout(() => { expired = true; abort(); }, Math.min(input.maxPollingMs, POLL_MAX_DURATION_MS));
  const live: FollowInput = { ...input, signal: controller.signal };
  const before = JSON.stringify([input.view.state, input.view.answer]);
  let moved = false;
  let streaming = true;
  const show = (next: LiveView) => { view = next; if (!controller.signal.aborted) input.onView(next); };
  try {
    for (;;) {
      const read = await fetchWithRetries({ ...live, maxResponseBytes: RESPONSE_FRAME_LIMIT_BYTES });
      if (!read) return { lost: true, cursor };
      if (read.last_answer) view = { ...view, answer: read.last_answer };
      show(inState(view, read.state));
      moved ||= input.after === 0 ? !isBusy(read.state) : JSON.stringify([read.state, view.answer]) !== before;
      const ended = read.state === "answered" || read.state === "unavailable";
      if (moved && ended && read.last_answer) return { lost: false, cursor };
      if (streaming) {
        try {
          await readEvents(live, cursor, (event, id) => { cursor = id; if (event.event === "error") throw new StreamInterruptedError(); moved = true; show(reduceView(view, event)); }, () => { if (moved && !isBusy(view.state)) throw new CaughtUp(); });
          if (moved && ended) return { lost: false, cursor };
        } catch (error) {
          if (controller.signal.aborted) throw error;
          if (error instanceof CaughtUp) return { lost: false, cursor };
          if (error instanceof StreamProtocolError) streaming = false; // the route is not there or not readable: the state alone is read from here on
          else if (!(error instanceof TypeError || error instanceof StreamInterruptedError)) throw error;
        }
      }
      if (!streaming && moved && !isBusy(view.state)) return { lost: false, cursor };
      await wait(POLL_INTERVAL_MS, controller.signal);
    }
  } catch (error) {
    if (input.signal?.aborted) throw new DOMException("Aborted", "AbortError");
    if (expired) return { lost: true, cursor };
    throw error;
  } finally {
    clearTimeout(timer);
    input.signal?.removeEventListener("abort", abort);
  }
}
