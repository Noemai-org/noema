import test from "node:test";
import assert from "node:assert/strict";
import { readdir, readFile } from "node:fs/promises";

test("REQ-UI-001: privacy test helper is not shipped in the public bundle", async () => {
  const root = new URL("../dist/", import.meta.url);
  const files = await readdir(root, { recursive: true, withFileTypes: true });
  assert.ok(files.every((file) => !file.name.includes("privacy")));
  const markup = await readFile(new URL("index.html", root), "utf8");
  assert.doesNotMatch(markup, /scanVisibleText|scanDom/u);
});

test("REQ-UI-001: built shell declares a restrictive content security policy", async () => {
  const markup = await readFile(new URL("../dist/index.html", import.meta.url), "utf8");
  const match = markup.match(/<meta\s+http-equiv="Content-Security-Policy"\s+content="([^"]+)"\s*\/>/iu);
  assert.ok(match, "built shell must declare a CSP");
  for (const directive of ["default-src 'none'", "script-src 'self'", "style-src 'self'", "connect-src 'self'", "base-uri 'none'", "form-action 'none'"]) {
    assert.ok(match[1].split(";").map((part) => part.trim()).includes(directive), `missing ${directive}`);
  }
  assert.doesNotMatch(match[1], /unsafe-inline|unsafe-eval|\*/u);
});

test("REQ-UI-001: UI server sends frame-ancestors as an HTTP CSP header", async () => {
  const config = await readFile(new URL("../nginx.conf", import.meta.url), "utf8");
  assert.match(config, /add_header\s+Content-Security-Policy\s+"frame-ancestors 'none'"\s+always\s*;/u);
});

test("A2170, AGENT-13: the page that ships can read no internal identifier and no operator contract", async () => {
  const shipped = await readFile(new URL("../dist/app.js", import.meta.url), "utf8");
  // The shared contract modules bring their patterns with them, used or not (common_v1 did before common_v2): a pattern is a form, not a value. The functions that read such an identifier must not be there.
  const reads = /function parse\w*(?:TenantId|DecisionId|PackId|EvidenceSnapshotId|DelegationId|GrantId)\b/u;
  assert.match("function parseCommonV2TenantId(", reads);
  assert.doesNotMatch(shipped, reads);
  const modules = [...shipped.matchAll(/^\s*\/\/ (src\/contract_types\/\S+)$/gmu)].map((m) => m[1]);
  assert.ok(modules.includes("src/contract_types/sse_event_v2.ts"), "the bundle no longer names its modules, so this test sees nothing");
  assert.deepEqual(modules.filter((m) => /reconstruction|record_event|approval_packet|approver|grant|decision_/u.test(m)), []);
});
