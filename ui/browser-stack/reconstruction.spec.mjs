import { test, expect } from "@playwright/test";
import { join, resolve } from "node:path";
import { readFile } from "node:fs/promises";

const runDir = resolve(process.cwd(), process.env.NOEMA_UI_E2E_RUN_DIR ?? "../benchmark/out/run");
const auditTokenFile = resolve(process.cwd(), process.env.NOEMA_UI_E2E_AUDIT_TOKEN_FILE ?? "../benchmark/out/idp/tokens/usr_g1_audit");
const cases = ["BEN-CLEAN-0001", "BEN-TMO-0001"];
const sectionKinds = [
  "WHO", "REQUEST", "AMBIGUITY", "RESOLUTION", "OBSERVED_STATE", "POLICY",
  "AUTHORITY", "DECISION", "ACTION", "DOWNSTREAM_RESULT", "VERIFICATION", "EXPLANATION",
];

async function loadInputs() {
  const correlations = JSON.parse(await readFile(join(runDir, "correlations.json"), "utf8"));
  const token = (await readFile(auditTokenFile, "utf8")).trim();
  if (!token) throw new Error("the synthetic audit token file is empty");
  return { correlations, token };
}

function assertReconstruction(body, correlationId, caseId) {
  expect(body.correlation_id, `${caseId}: response correlation`).toBe(correlationId);
  expect(body.sections, `${caseId}: twelve ordered sections`).toHaveLength(12);
  expect(body.sections.map((section) => section.kind), `${caseId}: section order`).toEqual(sectionKinds);
  const eventIds = new Set(body.events.map((event) => event.event_id));
  for (const section of body.sections) {
    expect(section.items, `${caseId}/${section.kind}: section items`).toEqual(expect.any(Array));
    expect(section.items.length, `${caseId}/${section.kind}: section cites a Record event`).toBeGreaterThan(0);
    for (const item of section.items) {
      expect(item.record_event_id, `${caseId}/${section.kind}: item citation`).toEqual(expect.any(String));
      expect(eventIds.has(item.record_event_id), `${caseId}/${section.kind}: citation is in the Record chain`).toBe(true);
    }
  }
}

test("A1046: both G1 reconstructions expose twelve Record-cited sections through the public API", async ({ request }) => {
  const readyz = await request.get("/readyz", { failOnStatusCode: false });
  expect(readyz.status(), "/readyz must be 200 before the G1 check runs").toBe(200);

  const { correlations, token } = await loadInputs();
  for (const caseId of cases) {
    const correlationId = correlations[caseId];
    expect(correlationId, `${caseId}: runner correlation`).toEqual(expect.stringMatching(/^corr_[0-9A-HJKMNP-TV-Z]{26}$/u));
    const response = await request.get(`/v1/reconstructions/${encodeURIComponent(correlationId)}`, {
      headers: { Authorization: `Bearer ${token}` },
      failOnStatusCode: false,
    });
    expect(response.status(), `${caseId}: public reconstruction response`).toBe(200);
    assertReconstruction(await response.json(), correlationId, caseId);
  }
});

