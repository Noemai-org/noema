import test from "node:test";
import assert from "node:assert/strict";
import { mkdtemp, mkdir, readFile, rm, writeFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join, resolve } from "node:path";
import { spawnSync } from "node:child_process";

test("REQ-TST-001: a failed journey input is reported with its named step", { timeout: 60_000 }, async () => {
  const dir = await mkdtemp(join(tmpdir(), "noema-journey-step-"));
  try {
    const manifest = JSON.parse(await readFile("../benchmark/journeys/j1-j8.v1.json", "utf8"));
    const id = manifest.journeys[0].cases[0].case_id;
    await mkdir(join(dir, "results"));
    await writeFile(join(dir, "correlations.json"), "{}");
    await writeFile(join(dir, "results", `${id}.json`), JSON.stringify({ status: "FAILED" }));
    const report = join(dir, "report.json");
    const run = spawnSync(process.execPath, [resolve("node_modules/@playwright/test/cli.js"), "test", "--config=playwright.journeys.config.mjs", "--reporter=json", "--grep", `J1 · ${id}:`], {
      env: { ...process.env, NOEMA_UI_URL: "http://127.0.0.1:1", NOEMA_UI_E2E_RUN_DIR: dir, PLAYWRIGHT_JSON_OUTPUT_NAME: report },
      encoding: "utf8", timeout: 50_000,
    });
    assert.equal(run.status, 1, `the deliberately failed case must fail: ${run.stderr}`);
    const result = JSON.parse(await readFile(report, "utf8"));
    const suites = result.suites.flatMap(s => s.suites);
    const results = suites.flatMap(s => s.specs).flatMap(s => s.tests).flatMap(t => t.results);
    assert.equal(results.length, 1);
    const failedStep = results[0].steps?.find(step => step.error);
    assert.equal(failedStep?.title, "Read benchmark case result");
  } finally {
    await rm(dir, { recursive: true, force: true });
  }
});
