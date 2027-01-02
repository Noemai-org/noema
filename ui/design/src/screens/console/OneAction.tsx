import { Navigate, useParams, useSearchParams } from "react-router";
import { ACTION_BY_ID, ACTION_VIEWS, type ActionViewKey } from "../../data/actions";
import { MODES, OUTCOMES, STATES } from "../../data/outcomes";
import type { ActionView, FactRow, SideBox } from "../../data/types";
import { explain } from "../../dev/explain";
import { Box, Button, Comparison, Facts, Notice, PageHead, Section, Steps, Tag, TextLink, WithSide } from "../../parts";
import { url } from "../../routes";
import { ConsoleShell } from "../../shells/ConsoleShell";
import { say } from "../../words";

/** The page for one action. The state comes from the record. `?show=` only exists so each designed state has an address. */
export function OneAction() {
  const { actionId = "" } = useParams();
  const [search] = useSearchParams();
  const show = search.get("show");
  const key = show && show in ACTION_VIEWS ? (show as ActionViewKey) : ACTION_BY_ID[actionId];
  if (!key) return <Navigate to={url("console-noaccess")} replace />;
  return <ConsoleShell place="actions" page="all-actions"><OneActionPage view={ACTION_VIEWS[key]} /></ConsoleShell>;
}

export function OneActionPage({ view }: { view: ActionView }) {
  const first = view.outcome ? OUTCOMES[view.outcome] : view.mode ? MODES[view.mode] : undefined;
  const state = STATES[view.state];
  return (
    <>
      <PageHead
        back={{ name: say("console-action.all-actions"), to: url("console-actions"), reference: view.id }}
        title={view.title}
        text={view.summary}
        tags={<>{first ? <Tag tone={first.tone}>{first.words}</Tag> : null}<Tag tone={state.tone}>{state.words}</Tag></>}
        acts={view.buttons.length ? view.buttons.map((button) => (
          <Button key={button.label} kind={button.kind} to={button.to && url(button.to)} onClick={button.says ? () => explain(button.says ?? "") : undefined}>{button.label}</Button>
        )) : undefined}
      />
      {view.notice ? <Notice tone={view.notice.tone} title={view.notice.title} text={view.notice.text} /> : null}
      <Comparison columns={view.columns} rows={view.rows} foot={view.foot} />
      <WithSide side={view.boxes.map((box) => <Side key={box.title} box={box} />)}>
        <Section title={say("console-action.nine-stages")} right={<span className="f s">{say("console-action.times-in-utc")}</span>}><Steps rows={view.steps} /></Section>
      </WithSide>
    </>
  );
}

function Side({ box }: { box: SideBox }) {
  return (
    <Box title={box.title} dark={box.dark}>
      {box.facts ? <Facts rows={box.facts.map((fact) => ({ name: fact.name, value: <Value fact={fact} />, under: fact.under }))} /> : null}
      {box.text?.map((words) => <p key={words}>{words}</p>)}
      {box.link ? <TextLink to={url(box.link.to)}>{box.link.text}</TextLink> : null}
    </Box>
  );
}

function Value({ fact }: { fact: FactRow }) {
  if (fact.to) return <TextLink to={url(fact.to)}>{fact.words}</TextLink>;
  return fact.mono ? <span className="m">{fact.words}</span> : fact.words;
}
