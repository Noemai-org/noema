// UI-08 CONSOLE-5: the one read the dashboard, the analytics and the definitions use. A GET with the session cookie only, never a token in the address or the body; a poll says so, so an open page is not use;
// every answer is read through its parser, which accepts nothing but its contract, and a body over the page's bound is no answer.
export type Loaded<T> = { status: "ok"; value: T } | { status: "signedOut" } | { status: "gone" } | { status: "failed" };

const MAX_BODY = 262144;

export async function getParsed<T>(f: typeof fetch, path: string, parse: (v: unknown) => T | undefined, background: boolean): Promise<Loaded<T>> {
  try {
    const res = await f(path, { credentials: "same-origin", cache: "no-store", headers: background ? { "X-Noema-Background": "poll" } : {} });
    if (res.status === 401) return { status: "signedOut" };
    if (res.status === 404) return { status: "gone" }; // a role without the screen, and a screen that is not there, are one answer
    if (res.status !== 200) return { status: "failed" };
    const text = await res.text();
    if (text.length > MAX_BODY) return { status: "failed" };
    const value = parse(JSON.parse(text) as unknown);
    return value === undefined ? { status: "failed" } : { status: "ok", value };
  } catch {
    return { status: "failed" };
  }
}
