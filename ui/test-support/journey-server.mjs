// A scripted contract server, not the core. It keeps one synthetic conversation the way the core's routes show it: committed events with cursors, resumed after Last-Event-ID, a keepalive when there is
// nothing new, and the current state. All identifiers, texts and tokens are SYNTHETIC.
import { createServer } from "node:http";
import { once } from "node:events";
import { networkInterfaces } from "node:os";
import { readFile } from "node:fs/promises";

export const bearer = "synthetic-session";
export const conversation = "inv_01ARZ3NDEKTSV4RRFFQ69G5FAV";
const pages = new Map([["/", ["dist/index.html", "text/html"]], ["/tokens.css", ["dist/tokens.css", "text/css"]], ["/app.js", ["dist/app.js", "text/javascript"]]]);

export async function fixture(path) {
  return JSON.parse(await readFile(new URL(`../../contracts/fixtures/valid/${path}.json`, import.meta.url), "utf8"));
}

export const error = (code, retryable = false) => ({ error: { code, message: "SYNTHETIC_SERVER_TEXT", retryable, correlation_id: "corr_SyntheticA" } });

const failure = await fixture("sse-event/error");

/** on answers the POST routes: (core, path, body) => [status, body]. idleMs is how often the stream looks for a new event. */
export async function startJourneyServer({ on, idleMs = 20, breakStream }) {
  const address = Object.values(networkInterfaces()).flat().find((item) => item?.internal && item.family === "IPv4")?.address;
  if (!address) throw new Error("No local IPv4 interface");
  const core = {
    events: [], state: "understanding", answer: undefined, ended: false, posts: [], streams: [], reads: 0,
    progress(state) { this.state = state; this.events.push({ event: "progress", schema_version: "1.0", at: "2026-12-24T10:00:00Z", state }); },
    tell(event) { this.events.push(event); if (event.event === "answer") this.answer = event.answer; },
    end() { this.ended = true; },
  };
  const json = (res, status, body) => res.writeHead(status, { "content-type": "application/json" }).end(JSON.stringify(body));
  const server = createServer(async (req, res) => {
    const page = pages.get(req.url);
    if (page) { res.writeHead(200, { "content-type": page[1] }).end(await readFile(page[0])); return; }
    if (!req.url.startsWith("/v1/")) { res.writeHead(404).end(); return; }
    if (req.headers.authorization !== `Bearer ${bearer}` || req.headers.cookie) { json(res, 401, error("UNAUTHENTICATED")); return; }
    if (req.method === "POST") {
      const chunks = [];
      for await (const chunk of req) chunks.push(chunk);
      const body = JSON.parse(Buffer.concat(chunks).toString("utf8"));
      core.posts.push({ path: req.url, body });
      json(res, ...await on(core, req.url, body));
      return;
    }
    if (req.url === `/v1/investigations/${conversation}`) {
      core.reads++;
      json(res, 200, { schema_version: "1.0", state: core.state, ...(core.answer ? { last_answer: core.answer } : {}) });
      return;
    }
    if (req.url !== `/v1/conversations/${conversation}/events`) { json(res, 404, error("NOT_FOUND_OR_NOT_AUTHORIZED")); return; }
    let after = Number(req.headers["last-event-id"] ?? 0);
    core.streams.push(after);
    const fault = breakStream?.(core.streams.length);
    if (fault === "refused") { json(res, 503, error("DEPENDENCY_UNAVAILABLE", true)); return; }
    if (fault === "from the start") after = 0;
    res.writeHead(200, { "content-type": "text/event-stream" });
    res.flushHeaders();
    while (!res.destroyed) {
      const rest = core.events.slice(after);
      for (const event of rest) { after++; res.write(`id: ${after}\nevent: ${event.event}\ndata: ${JSON.stringify(event)}\n\n`); }
      if (fault === "failed") { res.end(`event: error\ndata: ${JSON.stringify(failure)}\n\n`); return; }
      if (fault === "dropped") { res.write("event: progress\ndata: "); await new Promise((resolve) => setTimeout(resolve, idleMs)); res.destroy(); return; }
      if (core.ended && after === core.events.length) { res.end(); return; }
      if (rest.length === 0) res.write(": keepalive\n\n");
      await new Promise((resolve) => setTimeout(resolve, idleMs));
    }
  });
  server.listen(0, address);
  await once(server, "listening");
  return { core, origin: `http://${address}:${server.address().port}`, close: async () => { server.closeAllConnections(); await new Promise((resolve) => server.close(resolve)); } };
}
