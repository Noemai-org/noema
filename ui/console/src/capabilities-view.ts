// UI-08 slice 2 (REQ-UI-003, REQ-TRU-017; A2025, A1903, A1905; design note 7.2, 8 and 18): the capabilities screen. For each capability: the mode set, the mode in force, what holds it down, the
// evidence, the connector and the history. To change a mode (only for a person the backend says may): pick the mode, read the preview (the backend's own dry run), confirm. The page writes nothing
// itself and invents no figure: when a read does not come back it says so and shows nothing.
import { createElement as h, useCallback, useEffect, useId, useState } from "react";
import { loadCapabilities, loadPreview, startAction } from "./client.js";
import { capWord, changeWord, evidenceWord, MODES, modeMeaning, modeWord, qualWord, sourceWord, type Capabilities, type Capability, type Mode, type Preview } from "./capabilities.js";
import { clockTime } from "./session.js";

type Load = { kind: "loading" } | { kind: "ready"; caps: Capabilities } | { kind: "unavailable" } | { kind: "signedOut" };

const when = (iso: string | null): string => (iso ? `${iso.slice(0, 10)} ${iso.slice(11, 19)} UTC` : "No end");

type Picked = { mode: Mode; preview: Preview | null; state: "idle" | "loading" | "failed" | "going" };

function Change({ f, csrf, cap, canChange }: { f: typeof fetch; csrf: string; cap: Capability; canChange: boolean }) {
  const id = useId();
  const [p, setP] = useState<Picked>({ mode: cap.setting.mode, preview: null, state: "idle" });
  const [refusal, setRefusal] = useState<string | null>(null);
  const look = useCallback((mode: Mode) => {
    setRefusal(null);
    setP({ mode, preview: null, state: "loading" });
    void loadPreview(f, cap.id, mode).then((r) => setP({ mode, preview: r.status === "ok" ? r.value : null, state: r.status === "ok" ? "idle" : "failed" }));
  }, [f, cap.id]);
  const confirm = useCallback(() => {
    setP((v) => ({ ...v, state: "going" }));
    void startAction(f, csrf, { kind: "mode.change", capability_id: cap.id, mode: p.mode }).then((r) => {
      if (r.status !== "ok") { setP((v) => ({ ...v, state: "failed" })); return; }
      if (r.value.redirect) { window.location.assign(r.value.redirect); return; }
      setRefusal(r.value.refused?.text ?? "Nothing was changed.");
      setP((v) => ({ ...v, state: "idle" }));
    });
  }, [f, csrf, cap.id, p.mode]);
  if (!canChange) return h("p", { className: "console-note" }, "You can see this setting. Your sign-in does not allow changing it.");
  const pv = p.preview;
  return h("div", { className: "console-change" },
    h("label", { htmlFor: `${id}-mode` }, "Change the mode to"),
    h("select", { id: `${id}-mode`, value: p.mode, onChange: (e) => look((e.target as HTMLSelectElement).value as Mode) }, MODES.map((m) => h("option", { key: m, value: m }, `${modeWord(m)}: ${modeMeaning(m)}`))),
    h("button", { type: "button", onClick: () => look(p.mode), disabled: p.state === "loading" || p.state === "going" }, pv ? "Check again" : "Preview the change"),
    p.state === "loading" ? h("p", { role: "status" }, "Checking with Decurrent") : null,
    p.state === "failed" ? h("p", { role: "alert" }, "This is unavailable right now. Nothing was changed.") : null,
    pv ? h("section", { className: "console-preview", "aria-label": "What this change would do" },
      h("h4", null, "What this change would do"),
      h("p", null, pv.refusal ? "Nothing would change." : changeWord(pv.change)),
      h("p", null, `Now: ${modeWord(pv.before.mode)}. In force: ${modeWord(pv.before.effective)}.`),
      h("p", null, `After: ${modeWord(pv.after.mode)}. In force: ${modeWord(pv.after.effective)}.`),
      pv.after.cappedBy.length > 0 ? h("p", null, `Held down by ${pv.after.cappedBy.map(capWord).join(" and ")}.`) : null,
      h("p", null, pv.freshLogin ? "You will be asked to sign in again." : "You will not be asked to sign in again."),
      h("p", null, `${pv.pending.approvals} approvals waiting and ${pv.pending.grants} grants not yet used. ${pv.pending.text}`),
      pv.refusal ? h("p", { role: "alert", className: "console-refusal" }, `Refused: ${pv.refusal.text}`) : null,
      h("button", { type: "button", className: "console-button", onClick: confirm, disabled: pv.refusal !== null || p.state === "going" }, p.state === "going" ? "Going to your sign-in" : "Change the mode")) : null,
    refusal ? h("p", { role: "alert" }, `Not done. ${refusal}`) : null);
}

export const NO_SOURCE = "no data source yet";

export function Item({ f, csrf, cap, canChange, ksOn }: { f: typeof fetch; csrf: string; cap: Capability; canChange: boolean; ksOn: boolean }) {
  const s = cap.setting;
  return h("article", { className: "console-capability", "aria-labelledby": `cap-${cap.id}` },
    h("h3", { id: `cap-${cap.id}` }, cap.label),
    h("dl", { className: "console-facts" },
      h("dt", null, "Mode set"), h("dd", null, s.version === 0 ? "None set. This capability is inactive." : `${modeWord(s.mode)} (version ${s.version})`),
      h("dt", null, "In force"), h("dd", null, modeWord(cap.effective)),
      h("dt", null, "Highest allowed"), h("dd", null, modeWord(cap.highest.mode)),
      h("dt", null, "Held down by"), h("dd", null, cap.highest.limits.length === 0 ? "Nothing" : h("ul", null, cap.highest.limits.map((l) => h("li", { key: `${l.source}-${l.text}` }, `${sourceWord(l.source)}: ${l.text}`)))),
      h("dt", null, "Evidence"), h("dd", null, `${evidenceWord(cap.evidence.status)}. ${cap.evidence.text}`),
      h("dt", null, "Connector"), h("dd", null, cap.connector.label === null ? "No connector" : `${cap.connector.label}: ${qualWord(cap.connector.qualification)}${cap.connector.validUntil ? `, until ${when(cap.connector.validUntil)}` : ""}`),
      h("dt", null, "Time window"), h("dd", null, s.notBefore || s.notAfter ? `From ${s.notBefore ? when(s.notBefore) : "the start"} to ${when(s.notAfter)}` : "No window"),
      h("dt", null, "Last changed"), h("dd", null, s.version === 0 ? "Never" : s.changedAt ? `${when(s.changedAt)} by ${s.changedBy ?? NO_SOURCE}` : NO_SOURCE)),
    ksOn ? h("p", { className: "console-note" }, "The emergency stop is on, so no mode can be raised. A mode can still be lowered.") : null,
    h(Change, { f, csrf, cap, canChange }),
    h("details", null,
      h("summary", null, `History (${cap.history.length} earlier ${cap.history.length === 1 ? "version" : "versions"})`),
      cap.history.length === 0 ? h("p", null, "No earlier version.") : h("table", { className: "console-table" },
        h("caption", null, `Earlier versions of ${cap.label}, newest first`),
        h("thead", null, h("tr", null, h("th", { scope: "col" }, "Version"), h("th", { scope: "col" }, "Mode"), h("th", { scope: "col" }, "Changed"), h("th", { scope: "col" }, "By"))),
        h("tbody", null, cap.history.map((x) => h("tr", { key: x.version }, h("td", null, String(x.version)), h("td", null, modeWord(x.mode)), h("td", null, when(x.changedAt)), h("td", null, x.changedBy)))))));
}

export function CapabilitiesScreen({ f, csrf, canChange, refreshKey }: { f: typeof fetch; csrf: string; canChange: boolean; refreshKey: number }) {
  const [load, setLoad] = useState<Load>({ kind: "loading" });
  const fetchIt = useCallback(() => {
    setLoad((v) => (v.kind === "ready" ? v : { kind: "loading" }));
    void loadCapabilities(f).then((r) => setLoad(r.status === "ok" ? { kind: "ready", caps: r.value } : r.status === "signedOut" ? { kind: "signedOut" } : { kind: "unavailable" }));
  }, [f]);
  useEffect(fetchIt, [fetchIt, refreshKey]);
  switch (load.kind) {
    case "loading": return h("main", { id: "main" }, h("h1", null, "Capabilities"), h("p", { role: "status" }, "Loading the capabilities"));
    case "signedOut": return h("main", { id: "main" }, h("h1", null, "Capabilities"), h("p", { role: "alert" }, "Your session has ended. Sign in again."));
    case "unavailable": return h("main", { id: "main" }, h("h1", null, "Capabilities"), h("p", { role: "alert" }, "This is unavailable right now. Nothing is shown rather than something that may be wrong."), h("button", { type: "button", onClick: fetchIt }, "Try again"));
    case "ready": return h("main", { id: "main" },
      h("h1", null, "Capabilities"),
      h("p", { className: "console-note" }, `As of ${clockTime(load.caps.asOf)}. Modes are set one capability at a time. A change is made by you, with your own sign-in, and is recorded under your name.`),
      load.caps.items.length === 0 ? h("section", { className: "console-empty" }, h("h2", null, "No capabilities are listed"), h("p", null, "The pack in use declares none this console can show.")) :
        load.caps.items.map((cap) => h(Item, { key: cap.id, f, csrf, cap, canChange, ksOn: load.caps.killSwitchOn })));
  }
}
