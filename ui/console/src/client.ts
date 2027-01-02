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

// UI-08 slice 2: the page's reads and writes of the capabilities screen and of one action. Every write is a POST of JSON with the CSRF value; no token, one-time ID or tenant is ever in a body or
// an address of the page, and every answer is read through the parsers of capabilities.ts, which accept nothing but their contract.
import { parseCapabilities, parsePreview, parseResult, parseStart, type ActionResult, type Capabilities, type Preview, type Start } from "./capabilities.js";

export type Read<T> = { status: "ok"; value: T } | { status: "signedOut" } | { status: "gone" } | { status: "unavailable" };

async function readText(res: Response): Promise<string | undefined> {
  const text = await res.text();
  return text.length > MAX_BODY ? undefined : text;
}

async function getParsed<T>(f: typeof fetch, path: string, parse: (v: unknown) => T | undefined): Promise<Read<T>> {
  try {
    const res = await f(path, { credentials: "same-origin", cache: "no-store" });
    if (res.status === 401) return { status: "signedOut" };
    if (res.status !== 200) return { status: "unavailable" };
    const text = await readText(res);
    const value = text === undefined ? undefined : parse(JSON.parse(text) as unknown);
    return value === undefined ? { status: "unavailable" } : { status: "ok", value };
  } catch {
    return { status: "unavailable" };
  }
}

export const loadCapabilities = (f: typeof fetch): Promise<Read<Capabilities>> => getParsed(f, "/console/v1/capabilities", parseCapabilities);
export const loadPreview = (f: typeof fetch, capability: string, mode: string): Promise<Read<Preview>> =>
  getParsed(f, `/console/v1/capabilities/${encodeURIComponent(capability)}/preview?mode=${encodeURIComponent(mode)}`, parsePreview);

async function postParsed<T>(f: typeof fetch, path: string, csrf: string, body: unknown, parse: (v: unknown) => T | undefined): Promise<Read<T>> {
  try {
    const res = await f(path, { method: "POST", credentials: "same-origin", cache: "no-store", headers: { "Content-Type": "application/json", "X-Noema-CSRF": csrf }, body: JSON.stringify(body) });
    if (res.status === 401) return { status: "signedOut" };
    if (res.status === 404) return { status: "gone" }; // no such action waiting, or not yours: the one answer
    if (res.status !== 200) return { status: "unavailable" };
    const text = await readText(res);
    const value = text === undefined ? undefined : parse(JSON.parse(text) as unknown);
    return value === undefined ? { status: "unavailable" } : { status: "ok", value };
  } catch {
    return { status: "unavailable" };
  }
}

export type ActionBody = { kind: "mode.change"; capability_id: string; mode: string } | { kind: "brake.engage" } | { kind: "brake.clear" } | { kind: "handoff.open"; handoff_ref: string } | { kind: "approval.answer"; request_id: string; response: "ACCEPT" | "DECLINE" };
export const startAction = (f: typeof fetch, csrf: string, body: ActionBody): Promise<Read<Start>> => postParsed(f, "/console/v1/actions", csrf, body, parseStart);
export const confirmAction = (f: typeof fetch, csrf: string): Promise<Read<ActionResult>> => postParsed(f, "/console/v1/actions/confirm", csrf, {}, parseResult);
