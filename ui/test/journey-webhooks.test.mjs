import test from "node:test";
import assert from "node:assert/strict";
import { readFile } from "node:fs/promises";

// SYNTHETIC opaque bodies only: they test the relay, not a provider schema.
const payloadPath = new URL("../journeys/webhook-payloads.synthetic.json", import.meta.url);
const manifestPath = new URL("../../benchmark/journeys/j1-j8.v1.json", import.meta.url);
test("A990: J5 and J6 have labelled synthetic webhook bodies for their actual timeline kinds", async () => {
  const payloads = JSON.parse(await readFile(payloadPath, "utf8"));
  const manifest = JSON.parse(await readFile(manifestPath, "utf8"));
  const kinds = new Set(manifest.journeys.filter(j => ["J5", "J6"].includes(j.journey))
    .flatMap(j => j.cases).flatMap(c => c.events_timeline)
    .map(e => e.event).filter(e => e.startsWith("webhook:")).map(e => e.slice("webhook:".length)));
  assert.deepEqual([...kinds].sort(), ["reversal_posted", "settlement_updated"]);
  assert.deepEqual(Object.keys(payloads).sort(), [...kinds].sort());
  for (const kind of kinds) assert.deepEqual(payloads[kind], { synthetic_marker: kind === "settlement_updated" ? "settlement" : "reversal" });
});
