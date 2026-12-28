import { parseCommonV1ConfirmationRequestId } from "./contract_types/common_v1.js";
import { boundedText, isSecureInvestigationTarget } from "./investigation-client.js";
import { RESPONSE_FRAME_LIMIT_BYTES } from "./transport-limits.js";
import { parseApprovalPacketViewText } from "./approval-packet-json.js";

type Input = { baseUrl: string; sessionToken: string; confirmationId: string; signal?: AbortSignal };
const unavailable = () => new Error("Approval details are unavailable.");

// The host supplies the authenticated session. Return bounded raw JSON so the
// view validates integer tokens before JSON.parse can erase their spelling.
export async function fetchApprovalPacketView(input: Input): Promise<string> {
  try {
    const id = parseCommonV1ConfirmationRequestId(input.confirmationId);
    const url = new URL(`/v1/confirmations/${encodeURIComponent(id)}/packet`, input.baseUrl);
    if (!isSecureInvestigationTarget(url) || !input.sessionToken) throw unavailable();
    const response = await fetch(url, { method: "GET", headers: { Authorization: `Bearer ${input.sessionToken}` }, credentials: "omit", cache: "no-store", redirect: "error", signal: input.signal });
    if (response.status !== 200 || response.headers.get("content-type")?.split(";")[0]?.trim().toLowerCase() !== "application/json") {
      await response.body?.cancel();
      throw unavailable();
    }
    const raw = await boundedText(response, RESPONSE_FRAME_LIMIT_BYTES);
    if (parseApprovalPacketViewText(raw).confirmation_request_id !== id) throw unavailable();
    return raw;
  } catch { throw unavailable(); }
}
