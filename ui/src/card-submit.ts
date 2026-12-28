import { ContractError } from "./contract_types/_runtime.js";
import { parseCommonV1InvestigationId } from "./contract_types/common_v1.js";
import { parseOverlayCardV1ClarificationCard, parseOverlayCardV1ConfirmationCard } from "./contract_types/overlay_card_v1.js";
import { parseErrorsV3, parseMessageRequestV1 } from "./contract_types/customer.js";
import { isCanonicalInstant } from "./card-expiry.js";
import { parseConfirmationAnswerForPath } from "./confirmation.js";
import { conversationOf } from "./conversation-start.js";
import { boundedText } from "./investigation-client.js";
import { POLL_MAX_DURATION_MS, RESPONSE_FRAME_LIMIT_BYTES } from "./transport-limits.js";

type SubmitResult = "accepted" | "expired" | "unavailable";
type Shared = { baseUrl: string; sessionToken: string; signal?: AbortSignal };
type Clarification = Shared & { conversationRef: string; card: unknown; optionId: string; requestId: string };
type TextClarification = Shared & { conversationRef: string; clarificationId: string; text: string; requestId: string };
type Confirmation = Shared & { card: unknown; response: "ACCEPT" | "DECLINE" };

export function isSecureTarget(url: URL): boolean {
  if (url.username || url.password) return false;
  if (url.protocol === "https:") return true;
  return url.protocol === "http:" && (url.hostname === "localhost" || url.hostname === "[::1]" || /^127(?:\.\d{1,3}){3}$/u.test(url.hostname));
}

const ERROR_BODY_LIMIT_BYTES = 65_536;

// Read only a bounded, contract-validated error envelope. The server message is never returned to the UI.
async function errorCode(response: Response): Promise<string | null> {
  if (response.headers.get("content-type")?.split(";")[0]?.trim().toLowerCase() !== "application/json" || !response.body) {
    await response.body?.cancel();
    return null;
  }
  const reader = response.body.getReader();
  const chunks: Uint8Array[] = [];
  let length = 0;
  try {
    while (true) {
      const { done, value } = await reader.read();
      if (done) break;
      length += value.byteLength;
      if (length > ERROR_BODY_LIMIT_BYTES) {
        await reader.cancel();
        return null;
      }
      chunks.push(value);
    }
    const bytes = new Uint8Array(length);
    let offset = 0;
    for (const chunk of chunks) {
      bytes.set(chunk, offset);
      offset += chunk.byteLength;
    }
    return parseErrorsV3(JSON.parse(new TextDecoder("utf-8", { fatal: true }).decode(bytes))).error.code;
  } catch {
    return null;
  } finally {
    reader.releaseLock();
  }
}

// The host supplies the bearer and trusted API origin. Never persist either or log a response body.
async function send(input: Shared, path: string, body: object): Promise<Response | undefined> {
  let url: URL;
  try {
    url = new URL(path, input.baseUrl);
  } catch (error) {
    if (!(error instanceof TypeError)) throw error;
    return undefined;
  }
  if (!isSecureTarget(url) || !input.sessionToken) return undefined;
  try {
    return await fetch(url, {
      method: "POST",
      headers: { "Content-Type": "application/json", Authorization: `Bearer ${input.sessionToken}` },
      body: JSON.stringify(body),
      credentials: "omit",
      cache: "no-store",
      redirect: "error",
      signal: input.signal,
    });
  } catch (error) {
    if (!(error instanceof TypeError || error instanceof DOMException)) throw error;
    return undefined;
  }
}

/** Runs one reply under the page's own ceiling, the answer's body included. One given up is "unavailable": the person may try again with the same request ID, which the core takes once. */
async function bounded<T extends Shared, R>(input: T, run: (input: T) => Promise<R>): Promise<R> {
  const own = new AbortController();
  const stop = () => own.abort();
  const timer = setTimeout(stop, POLL_MAX_DURATION_MS);
  input.signal?.addEventListener("abort", stop, { once: true });
  if (input.signal?.aborted) stop();
  try {
    return await run({ ...input, signal: own.signal });
  } finally {
    clearTimeout(timer);
    input.signal?.removeEventListener("abort", stop);
  }
}

// The refusals that say the thing answered no longer stands: a retry of the same answer can never be taken.
const CONFIRMATION_GONE = ["CONFIRMATION_EXPIRED"];
const QUESTION_GONE = ["STALE_CANDIDATE_SET", "IDEMPOTENCY_CONFLICT"];

async function refusal(response: Response | undefined, gone: string[]): Promise<"expired" | "unavailable"> {
  if (response?.status !== 409) {
    await response?.body?.cancel();
    return "unavailable";
  }
  const code = await errorCode(response);
  return code !== null && gone.includes(code) ? "expired" : "unavailable";
}

async function post(input: Shared, path: string, body: object, gone: string[]): Promise<SubmitResult> {
  return bounded(input, async (within) => {
    const response = await send(within, path, body);
    if (response?.status !== 202) return refusal(response, gone);
    await response.body?.cancel();
    return "accepted";
  });
}

export async function submitClarification(input: Clarification): Promise<SubmitResult> {
  try {
    const card = parseOverlayCardV1ClarificationCard(input.card);
    const conversationRef = parseCommonV1InvestigationId(input.conversationRef);
    if (!isCanonicalInstant(card.expires_at)) return "unavailable";
    if (!card.options.some((option) => option.option_id === input.optionId) && !(card.allow_none && input.optionId === card.none_option_id)) return "unavailable";
    const body = parseMessageRequestV1({ request_id: input.requestId, clarification_id: card.clarification_id, option_id: input.optionId });
    return await post(input, `/v1/conversations/${encodeURIComponent(conversationRef)}/messages`, body, QUESTION_GONE);
  } catch (error) {
    if (!(error instanceof ContractError)) throw error;
    return "unavailable";
  }
}

type TextMessage = Shared & { conversationRef: string; clarificationId?: string; text: string; requestId: string };
export type TextResult = { result: SubmitResult | "invalid"; investigationId?: string };

const RECEIVED = JSON.stringify({ schema_version: "1.0", state: "received" });

/** The conversation a 202 speaks of: the one the text was sent to, or the one the core started for it (INP-01). An answer in neither shape, or one that does not agree with itself, names none. */
async function acceptedBy(response: Response, conversationRef: string): Promise<string | undefined> {
  if (response.headers.get("content-type")?.split(";")[0]?.trim().toLowerCase() !== "application/json") {
    await response.body?.cancel();
    return undefined;
  }
  try {
    const body: unknown = JSON.parse(await boundedText(response, RESPONSE_FRAME_LIMIT_BYTES));
    if (typeof body === "object" && body !== null && JSON.stringify(Object.fromEntries(Object.entries(body).sort())) === RECEIVED) return conversationRef;
    return conversationOf(body);
  } catch {
    return undefined;
  }
}

/** Sends the person's own words: the answer to a question when it names one, or a further message of the conversation. The text is untrusted; the core decides what it means. */
export async function sendText(input: TextMessage): Promise<TextResult> {
  return bounded(input, sendWords);
}

async function sendWords(input: TextMessage): Promise<TextResult> {
  try {
    const conversationRef = parseCommonV1InvestigationId(input.conversationRef);
    const body = parseMessageRequestV1({ request_id: input.requestId, text: input.text, ...(input.clarificationId === undefined ? {} : { clarification_id: input.clarificationId }) });
    const response = await send(input, `/v1/conversations/${encodeURIComponent(conversationRef)}/messages`, body);
    if (response?.status === 400) {
      await response.body?.cancel();
      return { result: "invalid" };
    }
    if (response?.status !== 202) return { result: await refusal(response, QUESTION_GONE) };
    const investigationId = await acceptedBy(response, conversationRef);
    return investigationId ? { result: "accepted", investigationId } : { result: "unavailable" };
  } catch (error) {
    if (!(error instanceof ContractError)) throw error;
    return { result: "unavailable" };
  }
}

// A786: the host must use the clarification ID from the core's validated event.
// Text remains untrusted; the server owns session binding, expiry and single-use checks.
export async function submitTextClarification(input: TextClarification): Promise<SubmitResult> {
  try {
    const conversationRef = parseCommonV1InvestigationId(input.conversationRef);
    const body = parseMessageRequestV1({ request_id: input.requestId, clarification_id: input.clarificationId, text: input.text });
    return await post(input, `/v1/conversations/${encodeURIComponent(conversationRef)}/messages`, body, QUESTION_GONE);
  } catch (error) {
    if (!(error instanceof ContractError)) throw error;
    return "unavailable";
  }
}

export async function submitConfirmation(input: Confirmation): Promise<SubmitResult> {
  try {
    const card = parseOverlayCardV1ConfirmationCard(input.card);
    if (!isCanonicalInstant(card.expires_at)) return "unavailable";
    if (input.response !== "ACCEPT" && input.response !== "DECLINE") return "unavailable";
    const body = parseConfirmationAnswerForPath(card.confirmation_request_id, {
      request_id: card.confirmation_request_id, response: input.response,
    });
    return await post(input, `/v1/confirmations/${encodeURIComponent(card.confirmation_request_id)}`, body, CONFIRMATION_GONE);
  } catch (error) {
    if (!(error instanceof ContractError)) throw error;
    return "unavailable";
  }
}
