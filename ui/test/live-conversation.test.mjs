import test from "node:test";
import assert from "node:assert/strict";
import { followConversation, reduceView } from "../build/js/live-conversation.js";
import { bearer, conversation, fixture, startJourneyServer } from "../test-support/journey-server.mjs";

// REQ-UI-001, REQ-UI-002: the overlay's view of one conversation, from the core's events and state alone. The server is scripted, not the core; all data is SYNTHETIC.
const card = await fixture("sse-event/clarification");
const slot = await fixture("sse-event.v2/clarification_view");
const confirmation = await fixture("sse-event/confirmation");
const answer = await fixture("sse-event/answer");
const failure = await fixture("sse-event/error");
const progress = (state) => ({ event: "progress", schema_version: "1.0", at: "2026-12-24T10:00:00Z", state });

async function follow(setup, options = {}) {
  const { core, origin, close } = await startJourneyServer({ on: () => [400, {}], breakStream: options.breakStream });
  const views = [];
  setup(core);
  try {
    const result = await followConversation({ baseUrl: origin, sessionToken: bearer, investigationId: conversation, maxPollingMs: options.maxPollingMs ?? 8000, after: options.after ?? 0, view: options.view ?? {}, onView: (view) => { views.push(view); options.onView?.(core, view); }, signal: options.signal });
    return { result, views, last: views.at(-1), core };
  } finally { await close(); }
}

test("a question is shown with its state and the follow then waits for the person", async () => {
  for (const event of [card, slot]) {
    const { result, last } = await follow((core) => { core.tell(event); core.progress("needs_input"); });
    assert.deepEqual(result, { lost: false, cursor: 2 });
    assert.deepEqual(last, { state: "needs_input", question: event });
  }
});

test("a confirmation is shown and is gone once the core moves on", async () => {
  const first = await follow((core) => { core.progress("working"); core.tell(confirmation); core.progress("needs_confirmation"); });
  assert.deepEqual(first.last, { state: "needs_confirmation", question: confirmation });
  const then = await follow((core) => { core.progress("working"); core.tell(confirmation); core.progress("needs_confirmation"); core.progress("working"); core.tell(answer); core.progress("answered"); core.end(); }, { after: 3, view: first.last });
  assert.deepEqual(then.last, { state: "answered", answer: answer.answer });
  assert.equal(then.views.some((view) => view.state === "working" && view.question), false);
});

test("a page loaded again shows the recorded answer from the state alone", async () => {
  const { result, last, core } = await follow((core) => { core.tell(answer); core.progress("answered"); core.end(); });
  assert.deepEqual(last, { state: "answered", answer: answer.answer });
  assert.equal(result.lost, false);
  assert.deepEqual(core.streams, []);
});

test("an answer given with a handoff to a person is shown", async () => {
  const { last } = await follow((core) => { core.tell(answer); core.progress("unavailable"); });
  assert.deepEqual(last, { state: "unavailable", answer: answer.answer });
});

test("a dropped stream reads the state first and goes on after the last event it has", async () => {
  const { result, last, core } = await follow((core) => { core.progress("working"); }, {
    breakStream: (n) => n === 1 ? "dropped" : undefined,
    onView: (core) => { if (core.streams.length === 1 && core.events.length === 1) { core.tell(card); core.progress("needs_input"); } },
  });
  assert.equal(result.lost, false);
  assert.deepEqual(last, { state: "needs_input", question: card });
  assert.equal(core.streams.length, 2);
  assert.ok(core.streams[1] >= 1, `resumed after ${core.streams[1]}`);
  assert.ok(core.reads >= 2);
});

test("a stream that is refused falls back to the state, and an answer still arrives", async () => {
  const { result, last } = await follow((core) => { core.progress("working"); setTimeout(() => { core.tell(answer); core.progress("answered"); core.end(); }, 100); }, { breakStream: () => "refused" });
  assert.deepEqual(result, { lost: false, cursor: 0 });
  assert.deepEqual(last, { state: "answered", answer: answer.answer });
});

test("an error event is never shown: the state is read again and the stream goes on after the last event told", async () => {
  const own = await follow((core) => { core.progress("working"); }, { // the route's own failure has no cursor and ends the stream
    breakStream: (n) => n === 1 ? "failed" : undefined,
    onView: (core) => { if (core.streams.length === 1 && core.events.length === 1) { core.tell(card); core.progress("needs_input"); } },
  });
  assert.deepEqual([own.last, own.result, own.core.streams], [{ state: "needs_input", question: card }, { lost: false, cursor: 3 }, [0, 1]]);
  const told = await follow((core) => { core.progress("working"); core.tell(failure); core.tell(card); core.progress("needs_input"); }); // a told one has a cursor and is not asked for twice
  assert.deepEqual([told.last, told.result, told.core.streams], [{ state: "needs_input", question: card }, { lost: false, cursor: 4 }, [0, 2]]);
});

test("a follow that resumes waits for something new and never settles on the question already answered", async () => {
  const before = { state: "needs_input", question: card };
  const { result, last } = await follow((core) => { core.tell(card); core.progress("needs_input"); setTimeout(() => { core.progress("working"); core.tell(confirmation); core.progress("needs_confirmation"); }, 200); }, { after: 2, view: before });
  assert.deepEqual(result, { lost: false, cursor: 5 });
  assert.deepEqual(last, { state: "needs_confirmation", question: confirmation });
});

test("a stream that tells again what was already told is left, and no old question comes back", async () => {
  const { result, views, last } = await follow((core) => { core.tell(card); core.progress("needs_input"); core.state = "working"; setTimeout(() => { core.tell(answer); core.progress("answered"); core.end(); }, 200); }, { after: 2, view: { state: "working" }, breakStream: () => "from the start" });
  assert.equal(views.some((view) => view.question), false);
  assert.deepEqual(last, { state: "answered", answer: answer.answer });
  assert.deepEqual(result, { lost: false, cursor: 2 });
});

for (const [name, supplied, want] of [["longer than", 900_000, 60_000], ["shorter than", 45_000, 45_000]]) {
  test(`A654: a host limit ${name} the ceiling follows for ${want} ms at most`, async () => {
    const real = globalThis.setTimeout, asked = [];
    globalThis.setTimeout = (fn, ms, ...rest) => { asked.push(ms); return real(fn, ms, ...rest); };
    try { await follow((core) => { core.tell(answer); core.progress("answered"); core.end(); }, { maxPollingMs: supplied }); } finally { globalThis.setTimeout = real; }
    assert.ok(asked.includes(want), `asked delays: ${asked}`);
    assert.ok(!asked.some((ms) => ms > want), `a longer delay was asked: ${asked}`);
  });
}

test("the follow ends with the host's limit and says the connection is lost", async () => {
  const { result } = await follow((core) => core.progress("working"), { maxPollingMs: 300 });
  assert.equal(result.lost, true);
});

test("a host that aborts gets an abort and no view after it", async () => {
  const controller = new AbortController();
  let views = 0;
  await assert.rejects(follow((core) => { core.progress("working"); core.tell(card); core.progress("needs_input"); }, { signal: controller.signal, onView: () => { if (++views === 2) controller.abort(); } }), { name: "AbortError" });
  assert.equal(views, 2); // the state, then the first of the events that came together
});

test("the reducer keeps a question only in the state it belongs to", () => {
  assert.deepEqual(reduceView({ state: "needs_input", question: card }, progress("needs_input")), { state: "needs_input", question: card });
  assert.deepEqual(reduceView({ state: "needs_input", question: card }, progress("needs_confirmation")), { state: "needs_confirmation" });
  assert.deepEqual(reduceView({ state: "needs_confirmation", question: confirmation }, progress("needs_input")), { state: "needs_input" });
  assert.deepEqual(reduceView({ state: "answered", answer: answer.answer }, progress("understanding")), { state: "understanding" });
  assert.deepEqual(reduceView({ state: "needs_input", question: card }, slot), { state: "needs_input", question: slot });
});
