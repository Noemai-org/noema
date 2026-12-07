import test from "node:test";
import assert from "node:assert/strict";
import { readFile } from "node:fs/promises";
import { createServer } from "node:http";
import { once } from "node:events";
import { fetchApprovalPacketView } from "../build/js/approval-packet-fetch.js";
const raw = await readFile(new URL("../../contracts/fixtures/valid/approval-packet-view/full_with_delegation.json", import.meta.url), "utf8");
// Local contract server, not the core. No mock libraries.
test("A900: reads only the bound confirmation packet and fails closed on real errors", async () => {
  let mode = "ok", calls = 0;
  const server = createServer((req, res) => {
    calls++;
    assert.equal(req.url, "/v1/confirmations/cfr_2Q8/packet");
    assert.equal(req.headers.authorization, "Bearer synthetic-session");
    if (mode === "drop") return req.socket.destroy();
    if (mode === "error") return res.writeHead(503, {"content-type":"application/json"}).end('{"error":{"code":"DEPENDENCY_UNAVAILABLE"}}');
    if (mode === "oversize") return res.writeHead(200, {"content-type":"application/json"}).end(" ".repeat(65537));
    if (mode === "wrong-type") return res.writeHead(200, {"content-type":"text/plain"}).end(raw);
    if (mode === "wrong-id") return res.writeHead(200, {"content-type":"application/json"}).end(raw.replaceAll("cfr_2Q8", "cfr_3Q9"));
    return res.writeHead(200, {"content-type":"application/json"}).end(raw);
  });
  server.listen(0, "127.0.0.1"); await once(server, "listening");
  const input = { baseUrl: `http://127.0.0.1:${server.address().port}`, sessionToken: "synthetic-session", confirmationId: "cfr_2Q8" };
  try {
    assert.equal(await fetchApprovalPacketView(input), raw);
    for (mode of ["drop", "error", "wrong-id", "oversize", "wrong-type"]) await assert.rejects(() => fetchApprovalPacketView(input), /unavailable/i);
    assert.equal(calls, 6);
  } finally { server.closeAllConnections(); await new Promise(resolve => server.close(resolve)); }
});
