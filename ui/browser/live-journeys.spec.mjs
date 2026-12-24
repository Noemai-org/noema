import { test as base, devices, expect } from "@playwright/test";
import { bearer, conversation, error, fixture, startJourneyServer } from "../test-support/journey-server.mjs";
import { scanVisibleText } from "../build/js/privacy.js";
import { assertAccessible } from "./flow-a11y.mjs";

// US-01, US-02, US-18 in the shipped page (REQ-UI-001, REQ-UI-002): render, clarify, confirm, a confirmation that came too late, answer, reload. The server is scripted, not the core, and all data is SYNTHETIC.
const test = base.extend({ page: async ({ page }, use) => {
  try { await use(page); } finally {
    const values = await page.evaluate(() => [...document.body.querySelectorAll("*")].flatMap((element) => [...[...element.attributes].map((a) => a.value), element.value ?? ""]).concat(document.body.textContent ?? "").filter((v) => typeof v === "string"));
    expect(values.flatMap(scanVisibleText)).toEqual([]);
    await assertAccessible(page);
  }
} });
const card = await fixture("sse-event/clarification");
const slot = await fixture("sse-event.v2/clarification_view");
const confirmation = await fixture("sse-event/confirmation");
const answer = await fixture("sse-event/answer");
const accepted = await fixture("conversation-response/accepted");
const refusal = { ...answer, answer: { ...answer.answer, found: ["Your approval came too late, so nothing was done."] } };
const received = [202, { schema_version: "1.0", state: "received" }];
const messages = `/v1/conversations/${conversation}/messages`;
const confirmPath = `/v1/confirmations/${confirmation.card.confirmation_request_id}`;

const open = (page, origin, investigationId) => page.evaluate(async (context) => (await import("/app.js")).configureOverlay(context), { baseUrl: origin, sessionToken: bearer, maxPollingMs: 15000, ...(investigationId ? { investigationId } : {}) });
const region = (page, name) => page.getByRole("region", { name });
const say = async (page, text) => {
  await page.getByLabel("Your message").fill(text);
  await page.locator(".actions").getByRole("button", { name: "Send" }).click();
};

async function journey(page, on, run, setup = () => {}) {
  const server = await startJourneyServer({ on });
  try {
    setup(server.core);
    await page.goto(server.origin);
    await run(server);
  } finally { await server.close(); }
}

// Chromium's Pixel 5 profile is emulation: neither a device nor a webview.
const { defaultBrowserType: _browser, ...phone } = devices["Pixel 5"];
for (const [name, use] of [["a computer", {}], ["an emulated Android phone", phone]]) {
  test.describe(name, () => {
    test.use(use);
    test(`US-01 on ${name}: a message is clarified, confirmed and answered, and the answer is there after a reload`, async ({ page }) => {
      await journey(page, (core, path) => {
        if (path === "/v1/conversations") { core.progress("understanding"); core.tell(card); core.progress("needs_input"); return [202, accepted]; }
        if (path === messages) { core.progress("working"); core.tell(confirmation); core.progress("needs_confirmation"); return received; }
        core.progress("working"); core.tell(answer); core.progress("answered"); core.end();
        return [202, {}];
      }, async ({ core, origin }) => {
        await open(page, origin);
        await say(page, "My transfer has not arrived");
        await expect(region(page, "Clarification")).toContainText(card.card.question);
        expect(await page.evaluate(() => document.documentElement.scrollWidth <= document.documentElement.clientWidth)).toBe(true);
        await region(page, "Clarification").getByRole("button", { name: card.card.options[1].label }).click();
        await expect(region(page, "Confirmation")).toContainText(confirmation.card.action);
        await expect(region(page, "Confirmation")).toContainText(confirmation.card.target);
        expect(await page.evaluate(() => document.documentElement.scrollWidth <= document.documentElement.clientWidth)).toBe(true);
        await expect(region(page, "Clarification")).toHaveCount(0);
        await region(page, "Confirmation").getByRole("button", { name: "Accept" }).click();
        await expect(region(page, "Answer")).toContainText(answer.answer.found[0]);
        await expect(region(page, "Answer")).toContainText("Do not send the money again yet.");
        expect(await page.evaluate(() => document.documentElement.scrollWidth <= document.documentElement.clientWidth)).toBe(true);
        await expect(region(page, "Confirmation")).toHaveCount(0);
        expect(core.posts.map(({ path }) => path)).toEqual(["/v1/conversations", messages, confirmPath]);
        expect(core.posts[1].body).toMatchObject({ clarification_id: card.card.clarification_id, option_id: "opt_2" });
        expect(core.posts[2].body).toEqual({ request_id: confirmation.card.confirmation_request_id, response: "ACCEPT" });

        await page.reload();
        await open(page, origin, conversation);
        await expect(region(page, "Answer")).toContainText(answer.answer.found[0]);
        expect(core.posts).toHaveLength(3);
      });
    });
  });
}

test("US-02: a question for one missing part takes the person's words, and words that cannot be used can be changed", async ({ page }) => {
  await journey(page, (core, path, body) => {
    if (body.text === "no idea") return [400, error("INPUT_INVALID")];
    core.progress("working"); core.tell(answer); core.progress("answered"); core.end();
    return received;
  }, async ({ core, origin }) => {
    await open(page, origin, conversation);
    const question = region(page, "Clarification");
    await expect(question).toContainText(slot.view.question);
    await question.getByLabel("Your answer").fill("no idea");
    await question.getByRole("button", { name: "Send" }).click();
    await expect(question).toContainText("Please check your answer.");
    await question.getByLabel("Your answer").fill("yesterday afternoon");
    await question.getByRole("button", { name: "Send" }).click();
    await expect(region(page, "Answer")).toContainText(answer.answer.found[0]);
    expect(core.posts.map(({ path, body }) => [path, body.clarification_id, body.text])).toEqual([[messages, slot.view.clarification_id, "no idea"], [messages, slot.view.clarification_id, "yesterday afternoon"]]);
    expect(core.posts[0].body.request_id).not.toBe(core.posts[1].body.request_id);
    await expect(page.locator("body")).not.toContainText("SYNTHETIC_SERVER_TEXT");
  }, (core) => { core.tell(slot); core.progress("needs_input"); });
});

test("US-18: a confirmation that came too late is refused in plain words and the new state is shown", async ({ page }) => {
  await journey(page, (core) => {
    setTimeout(() => { core.progress("working"); core.tell(refusal); core.progress("answered"); core.end(); }, 1000);
    return [409, error("CONFIRMATION_EXPIRED")];
  }, async ({ core, origin }) => {
    await open(page, origin, conversation);
    await region(page, "Confirmation").getByRole("button", { name: "Accept" }).click();
    await expect(page.getByText("This has changed. Let me check again.")).toBeVisible();
    await expect(region(page, "Answer")).toContainText("Your approval came too late, so nothing was done.");
    await expect(page.getByRole("button", { name: "Accept" })).toHaveCount(0);
    await expect(page.getByRole("button", { name: "Try again" })).toHaveCount(0);
    expect(core.posts).toHaveLength(1);
  }, (core) => { core.tell(confirmation); core.progress("needs_confirmation"); });
});

test("US-18: a confirmation the core takes and then refuses ends in the core's own reason", async ({ page }) => {
  await journey(page, (core) => { core.progress("working"); core.tell(refusal); core.progress("answered"); core.end(); return [202, {}]; }, async ({ origin }) => {
    await open(page, origin, conversation);
    await region(page, "Confirmation").getByRole("button", { name: "Accept" }).click();
    await expect(region(page, "Answer")).toContainText("Your approval came too late, so nothing was done.");
  }, (core) => { core.tell(confirmation); core.progress("needs_confirmation"); });
});

test("EC-A04: options that no longer stand are not tried again; the new question replaces them", async ({ page }) => {
  await journey(page, (core) => {
    setTimeout(() => { core.progress("understanding"); core.tell(slot); core.progress("needs_input"); }, 200);
    return [409, error("STALE_CANDIDATE_SET")];
  }, async ({ core, origin }) => {
    await open(page, origin, conversation);
    await region(page, "Clarification").getByRole("button", { name: "None of these" }).click();
    await expect(region(page, "Clarification")).toContainText(slot.view.question);
    await expect(page.getByRole("button", { name: "Try again" })).toHaveCount(0);
    expect(core.posts).toHaveLength(1);
    expect(core.posts[0].body.option_id).toBe(card.card.none_option_id);
  }, (core) => { core.tell(card); core.progress("needs_input"); });
});

test("REQ-UI-001: a reload with a question open shows the question again", async ({ page }) => {
  await journey(page, () => [500, {}], async ({ core, origin }) => {
    for (let i = 0; i < 2; i++) {
      await open(page, origin, conversation);
      await expect(region(page, "Clarification")).toContainText(card.card.question);
      await expect(page.locator(".actions").getByRole("button", { name: "Send" })).toBeDisabled();
      await page.reload();
    }
    expect(core.posts).toHaveLength(0);
  }, (core) => { core.tell(card); core.progress("needs_input"); });
});

test("PUS-08: after the answer a further message goes to the same conversation", async ({ page }) => {
  await journey(page, (core) => {
    core.answer = undefined;
    core.ended = false;
    core.progress("understanding"); core.tell(refusal); core.progress("answered"); core.end();
    return [202, accepted];
  }, async ({ core, origin }) => {
    await open(page, origin, conversation);
    await expect(region(page, "Answer")).toContainText(answer.answer.found[0]);
    await say(page, "Should I send it again?");
    await expect(region(page, "Answer")).toContainText(refusal.answer.found[0]);
    await expect(region(page, "Answer")).not.toContainText(answer.answer.found[0]);
    await expect(page.getByLabel("Your message")).toHaveValue("");
    expect(core.posts).toHaveLength(1);
    expect(core.posts[0].path).toBe(messages);
    expect(Object.keys(core.posts[0].body).sort()).toEqual(["request_id", "text"]);
  }, (core) => { core.tell(answer); core.progress("answered"); core.end(); });
});

test("US-01: while a question waits, only the question takes a reply", async ({ page }) => {
  await journey(page, () => received, async ({ core, origin }) => {
    await open(page, origin, conversation);
    await expect(region(page, "Clarification")).toContainText(card.card.question);
    await page.getByLabel("Your message").fill("Something else");
    await expect(page.locator(".actions").getByRole("button", { name: "Send" })).toBeDisabled();
    expect(core.posts).toHaveLength(0);
  }, (core) => { core.tell(card); core.progress("needs_input"); });
});

test("PUS-08: a further message that was not taken is sent again as the same request, and new words as a new one", async ({ page }) => {
  await journey(page, () => [503, error("DEPENDENCY_UNAVAILABLE", true)], async ({ core, origin }) => {
    await open(page, origin, conversation);
    await expect(region(page, "Answer")).toContainText(answer.answer.found[0]);
    for (const [text, sent] of [["Should I send it again?", 1], ["Should I send it again?", 2], ["Is it safe to wait?", 3]]) {
      await say(page, text);
      await expect.poll(() => core.posts.length).toBe(sent);
      await expect(page.getByRole("status").filter({ hasText: "Connection lost." })).toBeVisible();
      await expect(page.getByLabel("Your message")).toHaveValue(text);
      await expect(page.locator(".actions").getByRole("button", { name: "Send" })).toBeEnabled();
    }
    const ids = core.posts.map(({ body }) => body.request_id);
    expect(ids[1]).toBe(ids[0]);
    expect(ids[2]).not.toBe(ids[0]);
  }, (core) => { core.tell(answer); core.progress("answered"); core.end(); });
});
