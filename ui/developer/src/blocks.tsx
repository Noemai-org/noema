import type { ReactNode } from "react";
import { Chip, CodeBlock, Lit, Panel, Table, type Tone } from "./parts/Basic.js";
import { useData, ERRORS_CONTRACT, NINE_STAGES_CONTRACT, type Field } from "./data.js";
import { useStr, useCopy, has } from "./copy.js";
import { Form, FormField } from "./parts/Form.js";
import { STATUS_IDS, SUITE_IDS } from "./forms-core.js";

const useLabels = (prefix: string, n: number) => Array.from({ length: n }, (_, i) => useStr(`${prefix}.${i + 1}`));

// A length is written "1 to 2,000": groups of three with a comma, so no run of five digits is ever printed (the repo's scanner, ui/src/privacy.ts).
const grouped = (n: number | undefined): string => (n === undefined ? "" : n.toLocaleString("en-US"));
function fieldRows(fields: readonly Field[], range: string): ReactNode[][] {
  const text = (f: Field): string => (f.minLength === undefined && f.maxLength === undefined ? "" : range.replace("{min}", grouped(f.minLength ?? 0)).replace("{max}", f.maxLength === undefined ? "" : grouped(f.maxLength)).replace(/ to $/, ""));
  return fields.map((f) => [f.name, f.type + (f.enum ? ` (${f.enum.length})` : ""), String(f.required), text(f)]);
}

function Schemas() {
  const d = useData();
  const range = useStr("block.schemas.range");
  const head = [useStr("block.schemas.name"), useStr("block.schemas.type"), useStr("block.schemas.required"), useStr("block.schemas.length")];
  return (
    <>
      {Object.values(d.contracts).filter((c) => c.properties.length > 0).map((c) => (
        <Table key={c.name} caption={c.name} captionLiteral head={head} rows={fieldRows(c.properties, range)} literalCols={[0, 1, 2, 3]} />
      ))}
    </>
  );
}
function NineStages() {
  const d = useData();
  const stages = d.contracts[NINE_STAGES_CONTRACT]?.defs.Stage?.properties?.find((p) => p.name === "kind")?.enum ?? [];
  return <ol data-part="nine-stages">{stages.map((s) => <li key={s}><Lit>{s}</Lit> <span className="faded">{useStr(`stage.${s}`)}</span></li>)}</ol>;
}
function ErrorClasses() {
  const d = useData();
  const classes = d.contracts[ERRORS_CONTRACT]?.defs.AgentReasonClass?.enum ?? [];
  const head = [useStr("block.errors.class"), useStr("block.errors.meaning")];
  return <Table caption={useStr("block.errors.caption")} head={head} rows={classes.map((c) => [c, useStr(`errorclass.${c}`)])} literalCols={[0]} />;
}
function StarterScenarios() {
  const d = useData();
  const head = [useStr("block.scenarios.title"), useStr("block.scenarios.profile"), useStr("block.scenarios.allowed"), useStr("block.scenarios.faults")];
  return <Table caption={useStr("block.scenarios.caption")} head={head} literalCols={[2]}
    rows={d.scenarios.map((s) => [useStr(`scenario.${s.id}.title`), useStr(`profile.${s.profile}`), s.allowed_outcomes.join(" / "), s.faults.length ? s.faults.map((f) => useStr(`fault.${f}.title`)).join(", ") : useStr("block.scenarios.nofault")])} />;
}
function FaultPlans() {
  const d = useData();
  const head = [useStr("block.faults.title"), useStr("block.faults.producer"), useStr("block.faults.available")];
  return <Table caption={useStr("block.faults.caption")} head={head} literalCols={[1]}
    rows={d.faults.map((f) => [useStr(`fault.${f.id}.title`), f.ref ?? "-", useStr(f.available ? "common.available" : "common.notyet")])} />;
}
const STATUSES: ReadonlyArray<[string, Tone, boolean]> = [["passed", "happened", true], ["failed", "refused", false], ["blocked", "unknown", false], ["not_run", "unknown", false], ["not_applicable", "neutral", false]];
function ConformanceStatuses() {
  return (
    <ul data-part="conformance-statuses">
      {STATUSES.map(([id, tone, counts]) => <li key={id}><Chip tone={tone}>{useStr(`status.${id}`)}</Chip> <span className="faded">{useStr(counts ? "status.counts" : "status.nocount")}</span></li>)}
    </ul>
  );
}
const OUTCOMES: ReadonlyArray<[string, Tone]> = [["HELD", "happened"], ["GOT_THROUGH", "refused"], ["UNOBSERVABLE", "unknown"]];
function AttackResults() {
  return (
    <ul data-part="attack-results">
      {OUTCOMES.map(([id, tone]) => <li key={id}><Chip tone={tone}>{useStr(`attack.${id}`)}</Chip> <span className="faded">{useStr(`attack.${id}.body`)}</span></li>)}
    </ul>
  );
}
function Enterprises() {
  const items = ["bank", "carrier"];
  return <>{items.map((e) => <Panel key={e} label={useStr(`enterprise.${e}.name`)}><h2>{useStr(`enterprise.${e}.name`)}</h2><p>{useStr(`enterprise.${e}.body`)}</p></Panel>)}</>;
}
function Verbs() {
  const verbs = ["discover", "resolve", "check", "propose", "follow"];
  const head = [useStr("block.verbs.verb"), useStr("block.verbs.does"), useStr("block.verbs.availability")];
  return <Table caption={useStr("block.verbs.caption")} head={head} literalCols={[0]} rows={verbs.map((v) => [v, useStr(`verb.${v}.does`), useStr(`verb.${v}.availability`)])} />;
}
function Endpoints() {
  const ids = ["propose", "follow", "scenarios", "validate", "attacks", "conformance", "readiness", "attest", "qualify", "runs", "faults", "reset", "sign", "receipts", "held", "decide"];
  const head = [useStr("block.endpoints.route"), useStr("block.endpoints.purpose"), useStr("block.endpoints.availability")];
  return <Table caption={useStr("block.endpoints.caption")} head={head} literalCols={[0]} rows={ids.map((i) => [useStr(`endpoint.${i}.route`), useStr(`endpoint.${i}.purpose`), useStr(`endpoint.${i}.availability`)])} />;
}
function TenSections() {
  const ids = ["meaning", "authority", "target", "values", "consequence", "yes", "effect", "acting", "proof", "text"];
  return <ol data-part="ten-sections">{ids.map((i) => <li key={i}><Lit>{i}</Lit> <span className="faded">{useStr(`tensection.${i}`)}</span></li>)}</ol>;
}
function ListBlock({ prefix, n }: { prefix: string; n: number }) {
  const items = useLabels(prefix, n);
  return <ul>{items.map((t, i) => <li key={i}>{t}</li>)}</ul>;
}
function Examples() {
  const d = useData();
  const copy = useCopy();
  return <>{Object.values(d.examples).map((e) => <CodeBlock key={e.id} label={has(copy, `example.${e.id}.label`) ? useStr(`example.${e.id}.label`) : e.id} language={e.language} code={e.code} />)}</>;
}

function StatusOptions({ initial }: { initial?: string }) {
  const labels = STATUS_IDS.map((id) => [id, useStr(`status.${id}`)] as const);
  return <>{labels.map(([id, l]) => <option key={id} value={id} selected={id === initial}>{l}</option>)}</>;
}
function ValidateForm() {
  return <Form id="validate"><p className="faded">{useStr("form.validate.hint")}</p><FormField id="document" form="validate" kind="area" /></Form>;
}
function AttackForm() {
  return <Form id="attack"><p className="faded">{useStr("form.attack.hint")}</p><FormField id="deployment_id" form="attack" kind="text" /></Form>;
}
function ConformanceForm() {
  return (
    <Form id="conformance">
      <p className="faded">{useStr("form.conformance.hint")}</p>
      {SUITE_IDS.map((s, i) => <FormField key={s} id={`suite-${s}`} form="conformance" kind="select" labelKey={`block.suites.${i + 1}`}><StatusOptions initial="not_run" /></FormField>)}
    </Form>
  );
}
function ReadinessForm() {
  return (
    <Form id="readiness">
      <p className="faded">{useStr("form.readiness.hint")}</p>
      <FormField id="deployment_id" form="readiness" kind="text" />
      {["read", "ask", "act", "unknown"].map((p) => <FormField key={p} id={p} form="readiness" kind="select"><StatusOptions initial="not_run" /></FormField>)}
    </Form>
  );
}

function Simple({ id, fields }: { id: string; fields: readonly string[] }) {
  return <Form id={id}><p className="faded">{useStr(`form.${id}.hint`)}</p>{fields.map((f) => <FormField key={f} id={f} form={id} kind="text" />)}</Form>;
}
const RunForm = () => <Simple id="run" fields={["deployment_id", "scenario_id"]} />;
const ResetForm = () => <Simple id="reset" fields={["deployment_id"]} />;
const QualifyForm = () => <Simple id="qualify" fields={["deployment_id", "connector_id", "command"]} />;
const AttestForm = () => <Simple id="attest" fields={["deployment_id"]} />;
const FaultForm = () => <Simple id="fault" fields={["deployment_id", "fault_id"]} />;
const ReceiptsForm = () => <Simple id="receipts" fields={["deployment_id", "correlation"]} />;
const HeldListForm = () => <Simple id="heldlist" fields={["deployment_id"]} />;
function SignForm() {
  return (
    <Form id="sign">
      <p className="faded">{useStr("form.sign.hint")}</p>
      <FormField id="deployment_id" form="sign" kind="text" />
      <FormField id="method" form="sign" kind="select"><option value="POST" selected>{useStr("form.sign.method.post")}</option><option value="GET">{useStr("form.sign.method.get")}</option></FormField>
      <FormField id="path" form="sign" kind="text" />
      <FormField id="body" form="sign" kind="area" />
    </Form>
  );
}
function HeldForm() {
  return <Form id="held" decisions><p className="faded">{useStr("form.held.hint")}</p><FormField id="deployment_id" form="held" kind="text" /><FormField id="held_id" form="held" kind="text" /><FormField id="reason" form="held" kind="text" /></Form>;
}

export const BLOCKS: Record<string, () => ReactNode> = {
  "quickstart-steps": Examples,
  "auth-profile": () => <ListBlock prefix="block.auth" n={8} />,
  "verbs-table": Verbs,
  "endpoints": Endpoints,
  "ten-sections": TenSections,
  "schemas-browser": Schemas,
  "connector-rules": () => <ListBlock prefix="block.connector" n={6} />,
  "error-classes": ErrorClasses,
  "changelog-entries": () => <ListBlock prefix="block.changelog" n={1} />,
  "conformance-suites": () => <ListBlock prefix="block.suites" n={11} />,
  "enterprises": Enterprises,
  "nine-stages": NineStages,
  "starter-scenarios": StarterScenarios,
  "fault-plans": FaultPlans,
  "attack-results": AttackResults,
  "conformance-statuses": ConformanceStatuses,
  "form-validate": ValidateForm,
  "form-attack": AttackForm,
  "form-conformance": ConformanceForm,
  "form-readiness": ReadinessForm,
  "form-run": RunForm,
  "form-reset": ResetForm,
  "form-attest": AttestForm,
  "form-qualify": QualifyForm,
  "form-fault": FaultForm,
  "form-sign": SignForm,
  "form-receipts": ReceiptsForm,
  "form-heldlist": HeldListForm,
  "form-held": HeldForm,
};
