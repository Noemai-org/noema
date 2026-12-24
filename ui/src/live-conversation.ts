import type { InvestigationResponseV1, SseEventV2 } from "./contract_types/customer.js";

/** What the overlay shows of one conversation. Every member comes from the core. */
export interface LiveView { state?: InvestigationResponseV1["state"]; question?: SseEventV2; answer?: InvestigationResponseV1["last_answer"] }
interface FollowInput { baseUrl: string; sessionToken: string; investigationId: string; maxPollingMs: number; after: number; view: LiveView; signal?: AbortSignal; onView: (view: LiveView) => void }

export function reduceView(view: LiveView, _event: SseEventV2): LiveView { return view; }

export async function followConversation(input: FollowInput): Promise<{ lost: boolean; cursor: number }> { return { lost: true, cursor: input.after }; }
