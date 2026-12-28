import { parseConversationResponseV1, parseMessageRequestV1, type InvestigationResponseV1 } from "./contract_types/customer.js";
import { boundedText, isSecureInvestigationTarget } from "./investigation-client.js";
import { pollInvestigation } from "./polling.js";
import { POLL_MAX_DURATION_MS, RESPONSE_FRAME_LIMIT_BYTES } from "./transport-limits.js";

type Input = {
  baseUrl: string;
  sessionToken: string;
  request: unknown;
  maxPollingMs: number;
  signal?: AbortSignal;
  onState: (state: InvestigationResponseV1) => void;
};

// A479: a valid shape alone does not establish the cross-member relations.
// Never poll or stream a different investigation from the one the core returned.
export function conversationOf(body: unknown): string | undefined {
  const answer = parseConversationResponseV1(body);
  const agrees = answer.conversation_ref === answer.investigation_id &&
    answer.stream_url === `/v1/conversations/${answer.investigation_id}/events` &&
    answer.correlation_id === `corr_${answer.investigation_id.slice(4)}`;
  return agrees ? answer.investigation_id : undefined;
}

/** Sends the first message and gives the investigation the core made for it, or nothing. */
export async function startConversation(input: Omit<Input, "onState">): Promise<string | undefined> {
  try {
    const url = new URL("/v1/conversations", input.baseUrl);
    const body = parseMessageRequestV1(input.request);
    if (!isSecureInvestigationTarget(url) || !input.sessionToken || typeof body.text !== "string" ||
        !Number.isSafeInteger(input.maxPollingMs) || input.maxPollingMs <= 0 || input.maxPollingMs > 2_147_483_647) return undefined;
    // The host's existing polling budget also bounds the initial POST, including body consumption.
    // A timed-out POST is never retried: the server may already have accepted it.
    const postController = new AbortController();
    const abortFromHost = () => postController.abort();
    if (input.signal?.aborted) postController.abort();
    else input.signal?.addEventListener("abort", abortFromHost, { once: true });
    let postTimedOut = false;
    const deadline = setTimeout(() => { postTimedOut = true; postController.abort(); }, Math.min(input.maxPollingMs, POLL_MAX_DURATION_MS));
    let answer: string | undefined;
    try {
      const response = await fetch(url, {
        method: "POST", headers: { "content-type": "application/json", authorization: `Bearer ${input.sessionToken}` },
        body: JSON.stringify(body), credentials: "omit", cache: "no-store", redirect: "error", signal: postController.signal,
      });
      const contentType = response.headers.get("content-type")?.split(";")[0]?.trim().toLowerCase();
      if ((response.status !== 200 && response.status !== 202) || contentType !== "application/json") {
        await response.body?.cancel();
        return undefined;
      }
      answer = conversationOf(JSON.parse(await boundedText(response, RESPONSE_FRAME_LIMIT_BYTES)));
      if (postTimedOut) return undefined;
    } finally {
      clearTimeout(deadline);
      input.signal?.removeEventListener("abort", abortFromHost);
    }
    return answer;
  } catch {
    if (input.signal?.aborted) throw new DOMException("Aborted", "AbortError");
    return undefined;
  }
}

export async function startConversationAndPoll(input: Input): Promise<"Connection lost." | undefined> {
  const investigationId = await startConversation(input);
  if (!investigationId) return "Connection lost.";
  try {
    return await pollInvestigation({ ...input, investigationId, maxResponseBytes: RESPONSE_FRAME_LIMIT_BYTES });
  } catch {
    if (input.signal?.aborted) throw new DOMException("Aborted", "AbortError");
    return "Connection lost.";
  }
}
