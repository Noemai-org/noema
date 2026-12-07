import { createElement as h, useEffect, useState } from "react";
import { fetchApprovalPacketView } from "./approval-packet-fetch.js";
import { ApprovalPacketView } from "./approval-packet-view.js";

type Props = { baseUrl: string; sessionToken: string; confirmationId: string };
type Result = Props & { raw: string | null };

// Unmounted until the operator host and authenticated route are composed.
// A changed host/session/id never renders the previous packet, even for a frame.
export function ApprovalPacketPanel({ baseUrl, sessionToken, confirmationId }: Props) {
  const [result, setResult] = useState<Result>();
  useEffect(() => {
    const controller = new AbortController();
    void fetchApprovalPacketView({ baseUrl, sessionToken, confirmationId, signal: controller.signal })
      .then(raw => { if (!controller.signal.aborted) setResult({ baseUrl, sessionToken, confirmationId, raw }); })
      .catch(() => { if (!controller.signal.aborted) setResult({ baseUrl, sessionToken, confirmationId, raw: null }); });
    return () => controller.abort();
  }, [baseUrl, sessionToken, confirmationId]);
  if (!result || result.baseUrl !== baseUrl || result.sessionToken !== sessionToken || result.confirmationId !== confirmationId) return h("p", { role: "status" }, "Loading approval details.");
  return result.raw === null ? h("p", { role: "status" }, "Approval details are unavailable.") : h(ApprovalPacketView, { packet: result.raw });
}
