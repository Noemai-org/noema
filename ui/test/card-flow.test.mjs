import test from "node:test";
import assert from "node:assert/strict";
import { readFile } from "node:fs/promises";
import { createElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { CardFlow } from "../build/js/card-flow.js";
import { scanVisibleText } from "../build/js/privacy.js";

// Contract fixtures are synthetic; only committed event fields are read.
const fixture = async (name) => JSON.parse(await readFile(new URL(`../../contracts/fixtures/valid/sse-event/${name}.json`, import.meta.url), "utf8"));
const render = (event, handlers = {}) => renderToStaticMarkup(createElement(CardFlow, { event, ...handlers }));

test("A783: a clarification event shows the core-supplied question and bound options", async () => {
  const event = await fixture("clarification");
  const html = render(event, { onChoice: () => {} });
  assert.ok(html.includes(event.card.question));
  for (const item of event.card.options) assert.ok(html.includes(item.label));
  assert.match(html, /None of these/u);
  assert.deepEqual(scanVisibleText(html.replace(/<[^>]*>/gu, " ")), []);
});

test("A783: confirmation is view-only until a host supplies a response handler", async () => {
  const event = await fixture("confirmation");
  const html = render(event);
  assert.ok(html.includes(event.card.action));
  assert.match(html, /disabled=""[^>]*>Accept/u);
  assert.match(html, /disabled=""[^>]*>Decline/u);
  assert.doesNotMatch(html, new RegExp(event.card.policy_version.replace(/[.*+?^${}()|[\]\\]/gu, "\\$&"), "u"));
});

test("A783: other, malformed or invented SLOT events never render a card or internal key", async () => {
  const progress = await fixture("progress");
  assert.equal(render(progress), "");
  const event = await fixture("clarification");
  event.card.options = [];
  event.card.question_key = "fin.clarify.when";
  const html = render(event);
  assert.doesNotMatch(html, /fin\.clarify|None of these|Which transfer/u);
});

test("A998: the SSE v2 customer-safe clarification view renders its question without internal fields", async () => {
  const event = JSON.parse(await readFile(new URL("../../contracts/fixtures/valid/sse-event.v2/clarification_view.json", import.meta.url), "utf8"));
  const html = render(event, { onText: () => {} });
  assert.ok(html.includes(event.view.question));
  assert.match(html, /<input/u);
  assert.doesNotMatch(html, /confidence|question_key|clr_01HZZZ2A|None of these/u);
  assert.deepEqual(scanVisibleText(html.replace(/<[^>]*>/gu, " ")), []);
  const unsafe = { ...event, view: { ...event.view, confidence: 9000 } };
  assert.doesNotMatch(render(unsafe, { onText: () => {} }), /<input|9000/u);
});
