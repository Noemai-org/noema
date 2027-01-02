// DPT-03: the browser side of the sandbox forms. Every word comes from data-* attributes the page was rendered with; nothing is typed here. No credential is read or kept: the session cookie goes with the request.
import { buildRequest, interpret, SUITE_IDS, type FormId, type Reading } from "./forms-core.js";

const attr = (el: Element, name: string): string => el.getAttribute(`data-${name}`) ?? "";

function show(form: HTMLFormElement, lines: string[], tone: string, code: string[] = []): void {
  const out = form.querySelector<HTMLElement>("[role=status]");
  if (!out) return;
  out.dataset.tone = tone;
  const paragraphs = lines.map((t) => { const p = document.createElement("p"); p.textContent = t; return p; });
  // Values the server returned (a header, a correlation, receipt ids) are shown as code, exactly as they came, and never as words of the page.
  const codes = code.map((t) => { const pre = document.createElement("pre"); const c = document.createElement("code"); c.textContent = t; pre.append(c); return pre; });
  out.replaceChildren(...paragraphs, ...codes);
}

function lines(form: HTMLFormElement, r: Reading): string[] {
  const d = r.detail;
  if (r.state !== "ok") return [attr(form, `msg-${r.state.replace("_", "-")}`), ...[d.what, d.known, d.next].filter((x): x is string => !!x), ...(d.reference ? [`${attr(form, "label-reference")} ${d.reference}`] : [])].filter(Boolean);
  const out = [attr(form, `headline-${r.headline.replace("_", "-")}`), ...(d.words ?? []).map((w) => attr(form, `word-${w}`)).filter((w) => w !== "")];
  for (const m of [...(d.missing ?? []), ...(d.unclassified ?? []), ...(d.bad_class ?? [])]) out.push(m);
  for (const x of d.results ?? []) out.push(x.attack_id ? `${x.attack_id}: ${attr(form, `verdict-${x.verdict.toLowerCase().replace("_", "-")}`)}` : `${x.suite}: ${attr(form, `status-${(x.status ?? "").replace("_", "-")}`)}`);
  return out;
}

function values(form: HTMLFormElement, submitter: HTMLElement | null): Record<string, unknown> {
  const get = (n: string): string => (form.elements.namedItem(n) as HTMLInputElement | null)?.value ?? "";
  const statuses: Record<string, string> = {};
  for (const s of SUITE_IDS) { const el = form.elements.namedItem(`suite-${s}`) as HTMLSelectElement | null; if (el) statuses[s] = el.value; }
  return { document: get("document"), deployment_id: get("deployment_id"), read: get("read"), ask: get("ask"), act: get("act"), unknown: get("unknown"), statuses, scenario_id: get("scenario_id"), fault_id: get("fault_id"), method: get("method"), path: get("path"), body: get("body"), correlation: get("correlation"), held_id: get("held_id"), reason: get("reason"), decision: submitter?.dataset.decision ?? "" };
}

async function submit(form: HTMLFormElement, submitter: HTMLElement | null): Promise<void> {
  const id = attr(form, "form") as FormId;
  const built = buildRequest(id, values(form, submitter));
  if (!built.ok) { show(form, [attr(form, "msg-empty")], "unknown"); return; }
  show(form, [attr(form, "msg-busy")], "unknown");
  try {
    const res = await fetch(built.route, built.method === "GET" ? { method: "GET", credentials: "same-origin" } : { method: "POST", credentials: "same-origin", headers: { "Content-Type": "application/json" }, body: built.body });
    const r = interpret(id, res.status, await res.text());
    show(form, lines(form, r), r.good ? "happened" : r.state === "ok" ? "unknown" : "refused", r.state === "ok" ? r.detail.values ?? [] : []);
  } catch {
    show(form, [attr(form, "msg-unavailable")], "refused");
  }
}

for (const f of document.querySelectorAll<HTMLFormElement>("form[data-form]")) f.addEventListener("submit", (e) => { e.preventDefault(); void submit(f, (e as SubmitEvent).submitter); });
