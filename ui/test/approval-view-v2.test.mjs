// CON-03 / A2224(b), the UI reads approval-packet-view.v2 (REQ-UI-001, REQ-SEC-003; INV-12, INV-25; AGENT-15).
// Version 2 is version 1 with the shared digit guard at every free-text member and `schema_version` major 2. The route still serves version 1 until its own pull request
// moves; the page therefore reads both, by the major of `schema_version`, and refuses anything else. Both parsers are the generated ones: no pattern is written here.
import test from "node:test";
import assert from "node:assert/strict";
import { readFile } from "node:fs/promises";
import { createElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { ApprovalPacketView } from "../build/js/approval-packet-view.js";
import { parseApprovalPacketViewText } from "../build/js/approval-packet-json.js";
const read = (kind, name) => readFile(new URL(`../../contracts/fixtures/${kind}/${name}`, import.meta.url), "utf8");
const v2 = await read("valid", "approval-packet-view.v2/full_with_delegation.json");
const v1 = await read("valid", "approval-packet-view/full_with_delegation.json");
const render = (text) => renderToStaticMarkup(createElement(ApprovalPacketView, { packet: text }));

test("A2224(b): a version 2 view is read and shown", () => {
  const packet = parseApprovalPacketViewText(v2);
  assert.equal(packet.schema_version.split(".")[0], "2");
  const html = render(v2);
  for (const text of [JSON.parse(v2).action.summary, JSON.parse(v2).action.target]) assert.ok(html.includes(text), `missing ${text}`);
});

test("A2224(b): a version 1 view is still read until the route serves version 2", () => {
  assert.equal(parseApprovalPacketViewText(v1).schema_version.split(".")[0], "1");
});

test("A2224(b): a version 2 view whose text holds five digits across a separator, or digits of another script, is refused", () => {
  const view = JSON.parse(v2);
  for (const text of ["1234 5", "1234-5", "1234.5", "\u0661\u0662\u0663\u0664\u0665", "1,234,567,890"]) {
    for (const member of ["summary", "target"]) {
      const bad = structuredClone(view);
      bad.action[member] = `ref ${text}`;
      assert.throws(() => parseApprovalPacketViewText(JSON.stringify(bad, null, 2)), `${member}: ${text}`);
    }
  }
});

test("A2224(b): a version 1 view with a separated run still passes the version 1 pattern (the reason the route moves)", () => {
  const bad = JSON.parse(v1);
  bad.action.summary = "ref 1234 5";
  assert.ok(parseApprovalPacketViewText(JSON.stringify(bad, null, 2)));
});

test("A2224(b): a major other than 1 and 2 is refused", () => {
  for (const major of ["0.1", "3.0", "20.0"]) assert.throws(() => parseApprovalPacketViewText(v2.replace('"schema_version": "2.0"', `"schema_version": "${major}"`)), major);
});
