import { useState, type ReactNode } from "react";
import { Actions, Box, Brand, Button, Checks, Chips, Choice, Comparison, Dialog, Empty, Facts, Field, Figures, Icon, Listing, Logo, LogoMark, Notice, PageHead, PlaceTabs, Section, STEP_NAMES, Steps, Table, Tag, TextLink, Track, WithSide, type Finding, type StepKind, type Tone } from "../parts";
import { ICON_PATHS, type IconName } from "../parts/icon-paths";
import { COLORS, color } from "../styles/tokens";

const TONES: Tone[] = ["plain", "green", "amber", "red", "rust"];
const KINDS: StepKind[] = ["done", "done", "done", "stop", "wait", "skip", "open", "proven", "done"];
const FOUND: { name: string; finding?: Finding }[] = [{ name: "Read back", finding: "good" }, { name: "Not there", finding: "bad" }, { name: "Not known yet", finding: "open" }, { name: "Plain" }];
const row = { display: "flex", flexWrap: "wrap", alignItems: "center", gap: 14, marginTop: 16 } as const;

/** Every shared part in every state, on one page at /parts. For the people building, not for the public. */
export function PartsBook() {
  const [open, setOpen] = useState(false);
  return (
    <main>
      <PageHead title="Parts" text="Every shared part, in every state. Nothing here is copy for a page." back={{ name: "Where it came from", to: "/", reference: "a reference" }} tags={<Tag tone="rust">A label</Tag>} acts={<><Button kind="line">Second</Button><Button>Main</Button></>} />
      <Section title="Colours"><div style={row}>{COLORS.map((name) => <span key={name} style={{ width: 122 }}><span style={{ display: "block", height: 44, borderRadius: 4, background: color(name), border: `1px solid ${color("line")}` }} /><span className="s">{name}</span></span>)}</div></Section>
      <Section title="Labels"><div style={row}>{TONES.map((tone) => <Tag key={tone} tone={tone}>{tone}</Tag>)}</div></Section>
      <Section title="Buttons and links" text="44px high on a phone and a tablet.">
        <div style={row}><Button>Solid</Button><Button kind="line">Line</Button><Button kind="stop">Stop</Button><Button big>Big</Button><Button big kind="line">Big, line</Button><TextLink to="/">A link</TextLink><TextLink>An action in words</TextLink></div>
        <div style={row}><Actions reach><Button big kind="line">No</Button><Button big kind="line">Yes</Button></Actions></div>
      </Section>
      <Section title="The brand"><div style={row}><Brand surface="Console" to="/" /><Logo width={150} /><LogoMark width={24} /></div></Section>
      <Section title="Notices">{TONES.map((tone) => <Notice key={tone} tone={tone} title={`A ${tone} notice`} text="One sentence that says what it means and what to do." act={<Button kind="line">Open it</Button>} />)}</Section>
      <Section title="Tabs and chips">
        <PlaceTabs label="Actions" on="Held" items={[{ name: "All actions", to: "/" }, { name: "Held", to: "/", count: 13 }]} />
        <Chips on="All" items={[{ name: "All", to: "/", count: 1284 }, { name: "Refused", to: "/", count: 61 }]} />
      </Section>
      <Section title="Figures"><Figures items={[{ name: "Asked for", value: "1,284" }, { name: "Read back", value: "1,083", mark: "green" }, { name: "Not known", value: "3", mark: "amber" }, { name: "Refused", value: "61", mark: "red", under: "Nothing was sent" }]} /></Section>
      <Section title="A table" text="On a phone, one block for each row.">
        <Table columns={[{ name: "What", width: 3 }, { name: "How far", width: 2 }, { name: "Number", width: 1, align: "right" }, { name: "", width: 1 }]} foot={<>6 of 8. <TextLink>Show the other 2</TextLink></>}
          rows={[{ key: "a", hot: true, cells: [{ top: "A strong line", under: "A quiet one under it" }, <Track key="t" stage={5} end="person" />, "1,200", <TextLink key="l">Open</TextLink>] }, { key: "b", cells: ["Plain words", <Track key="t" stage={9} end="happened" />, "", ""] }]} />
        <div style={row}><Track stage={4} end="stopped" /><Track stage={8} end="open" /><Track stage={4} end="waits" /></div>
      </Section>
      <Section title="Asked for, decided, found">
        <Comparison columns={[{ name: "Asked for", under: "The agent’s words" }, { name: "Decided, and sent once", under: "One grant, for exactly this" }, { name: "Found in the system", under: "Our own read" }]} foot={["A last line", "When the grant was spent", "How it was read"]}
          rows={FOUND.map((item) => ({ name: item.name, cells: [{ words: "“about this”" }, { words: "Exactly this" }, { words: "This", finding: item.finding }] }))} />
      </Section>
      <WithSide side={<><Box title="A quiet box"><Facts rows={[{ name: "Name", value: "Value", under: "A quieter line" }, { name: "Another", value: <TextLink>A link</TextLink> }]} /></Box><Box title="A dark box" dark><p>Only for what Decurrent itself proved or said.</p></Box></>}>
        <Section title="Nine stages"><Steps rows={STEP_NAMES.map((name, i) => ({ kind: KINDS[i] ?? "done", what: `${name}, as ${KINDS[i]}.`, by: "Who did it", time: "09:41:08" }))} /></Section>
        <Section title="Checks"><Checks items={[{ mark: "yes", title: "It holds" }, { mark: "no", title: "It doesn’t", text: "Why" }, { mark: "open", title: "It can’t be said yet" }, { mark: "later", title: "Not checked", right: <TextLink>Check it</TextLink> }]} /></Section>
      </WithSide>
      <Section title="Fields and choices">
        <div className="two">
          <div><Field label="A field" name="a" value="With a value" hint="A hint under it" /><Field label="With an error" name="b" error="What is wrong, and what to do" /><Field label="A reason" name="c" long /></div>
          <Choice name="d" label="Two answers" chosen="1" options={[{ value: "1", title: "The first", text: "What it does" }, { value: "2", title: "The second", text: "What it does" }]} />
        </div>
      </Section>
      <Section title="A listing"><div style={{ marginTop: 20 }}><Listing title="A request" right="POST">{"{\n  "}<span className="k">"operation"</span>{': "shipment.hold.release"\n}'}</Listing></div></Section>
      <Section title="Nothing in a list"><Empty title="Nothing here yet" text="What will appear, and what to do." act={<Button kind="line">Do it</Button>} /></Section>
      <Section title="A panel" right={<Button kind="line" onClick={() => setOpen(true)}>Open it</Button>}><p className="f">It comes over the page from the right, and on a phone from the bottom.</p></Section>
      {open ? <Dialog title="A panel" text="The keyboard stays inside, and Escape closes it." onClose={() => setOpen(false)} acts={<Button onClick={() => setOpen(false)}>Close</Button>} /> : null}
      <Group title="Icons">{(Object.keys(ICON_PATHS) as IconName[]).map((name) => <span key={name} style={{ width: 122 }}><Icon name={name} /><span className="s f">{name}</span></span>)}</Group>
    </main>
  );
}

function Group({ title, children }: { title: string; children: ReactNode }) {
  return <Section title={title}><div style={row}>{children}</div></Section>;
}
