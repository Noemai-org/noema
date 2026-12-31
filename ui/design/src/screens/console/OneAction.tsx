import { Navigate, useParams, useSearchParams } from "react-router";
import { ACTION_BY_ID, ACTION_VIEWS, type ActionViewKey } from "../../data/actions";
import type { ActionView, DetailGroup, DetailRow } from "../../data/types";
import { explain } from "../../dev/explain";
import { Button, Columns, Comparison, Details, Outcome, PageHead, Section, State, Steps, Text, TextLink } from "../../parts";
import { url } from "../../routes";
import { ConsoleShell } from "../../shells/ConsoleShell";
import { say } from "../../words";
import { OrderTimeline } from "./OrderTimeline";

/** The page for one action. The state comes from the record. `?show=` only exists so each designed state has an address. */
export function OneAction() {
  const { actionId = "" } = useParams();
  const [search] = useSearchParams();
  const show = search.get("show");
  const key = show && show in ACTION_VIEWS ? (show as ActionViewKey) : ACTION_BY_ID[actionId];
  if (!key) return <Navigate to={url("console-noaccess")} replace />;
  return <ConsoleShell place="actions" page="All actions"><OneActionPage view={ACTION_VIEWS[key]} /></ConsoleShell>;
}

/** Only the valves order is drawn to scale: it is the one with a wait worth seeing. */
const TO_SCALE = "ACT-418";

export function OneActionPage({ view }: { view: ActionView }) {
  return (
    <>
      <PageHead
        crumbs={[{ name: "Actions", to: url("console-actions") }, { name: view.id }]}
        title={view.title}
        text={view.summary}
        acts={view.buttons.map((button) => (
          <Button key={button.label} kind={button.kind} to={button.to && url(button.to)} onClick={button.says ? () => explain(button.says ?? "") : undefined}>{button.label}</Button>
        ))}
      />
      <div className="row g16 ac_ wrap full">
        {view.outcome ? <Outcome outcome={view.outcome} /> : null}
        <State state={view.state} big />
        <Text look="read" tone="faded">{view.beside}</Text>
      </div>
      <Comparison caption={say("parts.compared")} columns={view.columns} rows={view.rows} gaps={view.gaps} />
      {view.id === TO_SCALE ? <Section title={say("parts.to-scale")} gap={18}><OrderTimeline settled={view.state === "happened"} /></Section> : null}
      <Columns room={300} gap={48}>
        <div className="flow-main"><Section title={say("parts.stage-by-stage")} gap={12}><Steps rows={view.steps} rest={view.rest} /></Section></div>
        <aside className="col g26">{view.groups.map((group) => <Group key={group.title} group={group} />)}</aside>
      </Columns>
    </>
  );
}

function Group({ group }: { group: DetailGroup }) {
  return (
    <section className="col g6 full">
      <Text as="h2" look="ui-strong">{group.title}</Text>
      <Details label={104} pad={7} rows={group.rows.map((row) => ({ key: row.key, value: <Value row={row} /> }))} />
      {group.link ? <TextLink to={group.link.to && url(group.link.to)}>{group.link.text}</TextLink> : null}
      {group.note ? <Text look="small" tone="faded">{group.note}</Text> : null}
    </section>
  );
}

function Value({ row }: { row: DetailRow }) {
  const look = row.mono ? "mono" : row.strong ? "ui-strong" : "ui";
  if (row.to) return <TextLink look={look} to={url(row.to)}>{row.text}</TextLink>;
  if (row.under) return <><Text look={look}>{row.text}</Text><Text look="small" tone="faded">{row.under}</Text></>;
  return <Text as="span" look={look}>{row.text}</Text>;
}
