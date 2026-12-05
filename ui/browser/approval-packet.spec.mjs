import { test as base, expect } from "@playwright/test";
import { createElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { readFile } from "node:fs/promises";
import { ApprovalPacket } from "../build/js/approval-packet.js";
import { assertAccessible } from "./flow-a11y.mjs";

const fixture = JSON.parse(await readFile("../contracts/fixtures/valid/approval-packet/correction_over_threshold.json", "utf8"));
const scanner = await readFile("build/js/privacy.js", "utf8");
const test = base.extend({ page: async ({ page }, use) => {
  try { await use(page); } finally {
    const findings = await page.evaluate(async source => {
      const url = URL.createObjectURL(new Blob([source], { type: "text/javascript" }));
      try { return (await import(url)).scanDom(document.body); }
      finally { URL.revokeObjectURL(url); }
    }, scanner);
    expect(findings).toEqual([]);
  }
} });
for (const tier of ["A", "B", "C"]) test(`UI-07: tier ${tier} synthetic packet is accessible and does not enable decisions`, async ({ page }) => {
  const packet = structuredClone(fixture); packet.safety.connector_tier = tier;
  const markup = renderToStaticMarkup(createElement(ApprovalPacket, { packet: JSON.stringify(packet) }));
  await page.setContent(`<!doctype html><html lang="en"><head><title>Approval details</title></head><body><main>${markup}</main></body></html>`);
  await expect(page.getByText(`Connector Tier ${tier}`)).toBeVisible();
  await expect(page.getByRole("button", { name: "Approve" })).toBeDisabled();
  await expect(page.getByRole("button", { name: "Decline" })).toBeDisabled();
  await expect(page.getByText(packet.eligibility.reason_code)).toHaveCount(0);
  await assertAccessible(page);
});
