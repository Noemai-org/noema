// UI-08 slice 1 (REQ-SEC-001, INV-12; design note 5): the page's two calls. The session is a cookie the page cannot read; the CSRF value comes in a response header and is held in memory only.
// A background poll says so (X-Noema-Background), so that an open page does not count as a person using the console.
import { parseSession, type Session } from "./session.js";

export type Loaded = { status: "ok"; session: Session; csrf: string } | { status: "signedOut" } | { status: "failed" };

const MAX_BODY = 65536;

export async function loadSession(f: typeof fetch, background: boolean): Promise<Loaded> {
  try {
    const res = await f("/console/v1/session", { credentials: "same-origin", cache: "no-store", headers: background ? { "X-Noema-Background": "poll" } : {} });
    if (res.status === 401) return { status: "signedOut" };
    if (res.status !== 200) return { status: "failed" };
    const text = await res.text();
    if (text.length > MAX_BODY) return { status: "failed" };
    const session = parseSession(JSON.parse(text) as unknown);
    const csrf = res.headers.get("X-Noema-CSRF");
    return session && csrf ? { status: "ok", session, csrf } : { status: "failed" };
  } catch {
    return { status: "failed" };
  }
}

export async function endSession(f: typeof fetch, csrf: string): Promise<boolean> {
  try {
    const res = await f("/console/v1/session/end", { method: "POST", credentials: "same-origin", cache: "no-store", headers: { "Content-Type": "application/json", "X-Noema-CSRF": csrf }, body: "{}" });
    return res.status === 204;
  } catch {
    return false;
  }
}
