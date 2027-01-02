// DPT-03: the browser side of the sandbox forms. Every word comes from data-* attributes the page was rendered with; nothing is typed here. No credential is read or kept: the session cookie goes with the request.
import { buildRequest, interpret, SUITE_IDS, type FormId, type Reading } from "./forms-core.js";

const attr = (el: Element, name: string): string => el.getAttribute(`data-${name}`) ?? "";

function show(form: HTMLFormElement, lines: string[], tone: string): void {
  const out = form.querySelector<HTMLElement>("[role=status]");
  if (!out) return;
  out.dataset.tone = tone;
  out.replaceChildren(...lines.map((t) => { const p = document.createElement("p"); p.textContent = t; return p; }));
}

function lines(form: HTMLFormElement, r: Reading): string[] {
  const d = r.detail;
  if (r.state !== "ok") return [attr(form, `msg-${r.state.replace("_", "-")}`), ...[d.what, d.known, d.next].filter((x): x is string => !!x), ...(d.reference ? [`${attr(form, "label-reference")} ${d.reference}`] : [])].filter(Boolean);
  const out = [attr(form, `headline-${r.headline.replace("_", "-")}`)];
  for (const m of [...(d.missing ?? []), ...(d.unclassified ?? []), ...(d.bad_class ?? [])]) out.push(m);
  for (const x of d.results ?? []) out.push(x.attack_id ? `${x.attack_id}: ${attr(form, `verdict-${x.verdict.toLowerCase().replace("_", "-")}`)}` : `${x.suite}: ${attr(form, `status-${(x.status ?? "").replace("_", "-")}`)}`);
  return out;
}

function values(form: HTMLFormElement): Record<string, unknown> {
  const get = (n: string): string => (form.elements.namedItem(n) as HTMLInputElement | null)?.value ?? "";
  const statuses: Record<string, string> = {};
  for (const s of SUITE_IDS) { const el = form.elements.namedItem(`suite-${s}`) as HTMLSelectElement | null; if (el) statuses[s] = el.value; }
  return { document: get("document"), deployment_id: get("deployment_id"), read: get("read"), ask: get("ask"), act: get("act"), unknown: get("unknown"), statuses };
}

async function submit(form: HTMLFormElement): Promise<void> {
  const id = attr(form, "form") as FormId;
  const built = buildRequest(id, values(form));
  if (!built.ok) { show(form, [attr(form, "msg-empty")], "unknown"); return; }
  show(form, [attr(form, "msg-busy")], "unknown");
  try {
    const res = await fetch(built.route, { method: "POST", credentials: "same-origin", headers: { "Content-Type": "application/json" }, body: built.body });
    const r = interpret(id, res.status, await res.text());
    show(form, lines(form, r), r.good ? "happened" : r.state === "ok" ? "unknown" : "refused");
  } catch {
    show(form, [attr(form, "msg-unavailable")], "refused");
  }
}

for (const f of document.querySelectorAll<HTMLFormElement>("form[data-form]")) f.addEventListener("submit", (e) => { e.preventDefault(); void submit(f); });
