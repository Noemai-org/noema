import { useState, type ReactNode } from "react";
import {
  Button, Choice, Comparison, Details, Dialog, Empty, Field, Icon, Initials, Logo, LogoMark, Mark, Mode, Notice, Reach, Section, Skeleton, State, STATES, Steps, Table, Tabs, Tag, Text, TextLink, Tick, TwoLines,
  type ActionState, type ButtonKind, type ModeName, type NoticeKind, type TagKind,
} from "../parts";
import { ICON_PATHS, type IconName } from "../parts/icon-paths";
import { url } from "../routes";
import { COLORS, LOOKS, color, type Look } from "../styles/tokens";

const STATE_KEYS = Object.keys(STATES) as ActionState[];
const BUTTONS: ButtonKind[] = ["primary", "secondary", "danger", "danger-line", "quiet", "white", "rust"];
const TAGS: TagKind[] = ["neutral", "green", "amber", "red", "outline", "rust", "dark"];
const MODES: ModeName[] = ["OFF", "READ", "SHADOW", "ASSISTED", "GOVERNED"];
const NOTICES: NoticeKind[] = ["neutral", "amber", "red", "green", "rust"];
const wrap = { display: "flex", flexWrap: "wrap", alignItems: "center", gap: 14 } as const;

/** Every shared part in every state, on one page at /parts. For the people building, not for the public. */
export function PartsBook() {
  const [open, setOpen] = useState(false);
  return (
    <main style={{ width: 1240, margin: "0 auto", padding: "48px 48px 96px", display: "grid", gap: 44 }}>
      <Text as="h1" look="display-s">Parts</Text>
      <Block title="Colours"><div style={wrap}>{COLORS.map((name) => <span key={name} style={{ display: "grid", gap: 5, width: 122 }}><span style={{ height: 44, borderRadius: 4, background: color(name), boxShadow: "inset 0 0 0 1px rgb(0 0 0 / 0.1)" }} /><Text as="span" look="small">{name}</Text></span>)}</div></Block>
      <Block title="Type styles">{(Object.keys(LOOKS) as Look[]).filter((look) => LOOKS[look].size < 50).map((look) => <div key={look} style={{ display: "flex", alignItems: "baseline", gap: 24 }}><span style={{ width: 150 }}><Text as="span" look="mono-small" tone="stone">{look}</Text></span><Text as="span" look={look}>Raise a purchase order, 13:51:46</Text></div>)}</Block>
      <Block title="States">
        <div style={wrap}>{STATE_KEYS.map((s) => <State key={s} state={s} />)}</div>
        <div style={wrap}>{STATE_KEYS.map((s) => <State key={s} state={s} big />)}</div>
        <div style={{ ...wrap, gap: 28 }}>{STATE_KEYS.map((s) => <Reach key={s} state={s} />)}</div>
      </Block>
      <Block title="Buttons and links">
        <div style={wrap}>{BUTTONS.map((kind) => <Button key={kind} kind={kind}>{kind}</Button>)}<Button disabled>off</Button><Button icon="search">with an icon</Button></div>
        <div style={wrap}><Button kind="primary" big>Big, primary</Button><Button big>Big, secondary</Button><Button kind="danger" big>Big, danger</Button><Button big disabled>Big, off</Button><TextLink to={url("console-actions")}>A link</TextLink></div>
      </Block>
      <Block title="Labels, modes and tiles">
        <div style={wrap}>{TAGS.map((kind) => <Tag key={kind} kind={kind}>{kind}</Tag>)}{MODES.map((mode) => <Mode key={mode} mode={mode} />)}</div>
        <div style={wrap}><Initials name="Amara Oyelaran" /><Initials name="Tomas Lindqvist" size={48} /><Mark icon="agent" /><Mark icon="system-of-record" size={42} /><Logo height={24} /><LogoMark height={30} /></div>
      </Block>
      <Block title="Notices">{NOTICES.map((kind) => <Notice key={kind} kind={kind} title={`A ${kind} notice`} text="One sentence that says what it means and what to do." acts={<Button>Open it</Button>} width={1144} />)}</Block>
      <Block title="Fields and choices">
        <div style={{ ...wrap, alignItems: "flex-start", gap: 24 }}>
          <Field label="Order number" name="a" value="•• 8842" width={260} />
          <Field label="Why" name="b" placeholder="What you checked" hint="Kept with the record" optional width={260} />
          <Field label="Owner" name="c" value="Kofi Mensah" error="Kofi’s access ends on Friday. Choose someone who’s staying." width={260} />
          <Field label="Maker" name="d" options={["Tallow Works", "Fenn Labs"]} width={260} />
          <Field label="Its public key" name="e" placeholder="Paste it here" height={92} width={540} />
        </div>
        <div style={{ ...wrap, alignItems: "flex-start" }}>
          <Choice title="The order is in the ERP" text="Give its number. We’ll read that order and settle this ourselves." name="f" value="1" checked width={360} />
          <Choice title="I can’t tell" text="It stays open, and we keep reading." name="f" value="2" width={360} />
          <Choice title="Orders" name="g" value="1" type="checkbox" checked width={200} />
          <Tick title="Tell me when it settles" name="h" checked />
        </div>
      </Block>
      <Block title="Tabs, table and details">
        <Tabs label="Agent" on="Overview" items={[{ name: "Overview", to: url("console-agent") }, { name: "What it can really do", to: url("console-agent--power") }]} width={1144} />
        <Table caption="Actions" columns={[{ name: "What was asked for", width: 300 }, { name: "How far it got", width: 220 }, { name: "State", width: 260, align: "right" }]} rows={STATE_KEYS.slice(0, 3).map((s) => ({ key: s, to: url("console-action--unknown"), label: "Raise a purchase order", cells: [<TwoLines key="a" top="Raise a purchase order" under="1,200 valves for Plant 2" />, <Reach key="b" state={s} />, <State key="c" state={s} />] }))} />
        <Details width={420} rows={[{ key: "Policy", value: "Plant spares, version 9" }, { key: "Permission", value: "Used once, 13:51:46" }]} />
        <div aria-busy="true" style={{ display: "grid", gap: 10 }}><Skeleton width={190} /><Skeleton width={120} /></div>
      </Block>
      <Block title="Comparison and steps">
        <Comparison caption="Example" columns={[{ name: "Asked for", under: "The agent’s words. They carry no authority." }, { name: "Decided", under: "Nothing was authorised." }, { name: "Found in the directory", under: "Our own read, on a separate account." }]} rows={["People", "Change", "Source"].map((name) => ({ name, cells: [{ words: "“everyone on the leavers list”" }, { words: "" }, { words: "" }] }))} gaps={[{ column: 1, tone: "red", title: "Over the limit", text: "One person for each request. This asked for 214." }, { column: 2, tone: "neutral", title: "Nothing to read", text: "Nothing was sent, so nothing changed." }]} />
        <Steps rows={[{ time: "13:47:02", name: "Request", what: "Taken in as data. It grants nothing.", by: "Procurement agent", kind: "checked" }, { time: "13:51:46", name: "Action", what: "Written down first, then sent once. No answer after 30 seconds.", by: "Decurrent", kind: "sent" }]} rest="Proof: written once we know how it ended." />
      </Block>
      <Block title="Nothing here"><Empty title="Nothing is left open" text="The last one was a purchase order. It took 10 minutes and two reads, and it had landed." art="how-it-works/07-verify-light.svg" act={<Button to={url("console-action--verified")}>See how it ended</Button>} /></Block>
      <Block title="Dialog"><div><Button onClick={() => setOpen(true)}>Open one</Button></div>{open ? <Dialog title="Sign in again to do this" onClose={() => setOpen(false)}><Text as="h2" look="heading">Sign in again to do this</Text><Button kind="primary" big onClick={() => setOpen(false)}>Close</Button></Dialog> : null}</Block>
      <Block title="Icons"><div style={{ ...wrap, gap: 20 }}>{(Object.keys(ICON_PATHS) as IconName[]).map((name) => <span key={name} style={{ display: "grid", justifyItems: "center", gap: 6, width: 100 }}><Icon name={name} size={24} /><Text as="span" look="small" tone="faded" align="center">{name}</Text></span>)}</div></Block>
    </main>
  );
}

function Block({ title, children }: { title: string; children: ReactNode }) {
  return <Section title={title} gap={18} width={1144}>{children}</Section>;
}
