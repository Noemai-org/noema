import type { ReactNode } from "react";
import { Paras, lookup, useCopy, useStr } from "./copy.js";
import { BLOCKS } from "./blocks.js";
import { LinkButton, Panel } from "./parts/Basic.js";
import { Frame } from "./parts/Frame.js";
import { StatePanel } from "./parts/StatePanel.js";
import { url, type Screen, type StateName } from "./registry.js";

const FALLBACK_ACTION: Record<Exclude<StateName, "normal">, string> = {
  loading: "", empty: "/sandbox/run", partly_unavailable: "/docs/status", stale: "", denied: "/docs/support", refused: "/docs/errors", held: "/sandbox/requests", long_running: "/sandbox/requests",
};

function Section({ screen, sec }: { screen: Screen; sec: string }) {
  const k = `screen.${screen.id}.${sec}`;
  const body = lookup(useCopy(), `${k}.p`);
  const h = useStr(`${k}.h`);
  return (
    <section id={sec} aria-labelledby={`${sec}-h`}>
      <h2 id={`${sec}-h`}>{h}</h2>
      {sec === "lifecycle" && typeof body !== "string" ? <ol>{body.map((b, i) => <li key={i}>{b}</li>)}</ol> : <Paras k={`${k}.p`} />}
    </section>
  );
}

function Content({ screen }: { screen: Screen }) {
  return (
    <>
      <p className="faded">{useStr(`screen.${screen.id}.lead`)}</p>
      {screen.sections.map((sec) => <Section key={sec} screen={screen} sec={sec} />)}
      {(screen.blocks ?? []).map((b) => { const B = BLOCKS[b]; return B ? <div key={b} data-block={b}><B /></div> : null; })}
      {screen.id === "landing" ? (
        <div className="actions">
          <LinkButton href={url("sandbox-home")} primary>{useStr("landing.cta.sandbox")}</LinkButton>
          <LinkButton href={url("quickstart")}>{useStr("landing.cta.quickstart")}</LinkButton>
        </div>
      ) : null}
    </>
  );
}

/** One screen in one state. The state panel never replaces the Brand part or the environment: they live in the frame. */
export function ScreenView({ screen, state, apiVersion, reversed }: { screen: Screen; state: StateName; apiVersion: string; reversed: boolean }): ReactNode {
  const title = useStr(`screen.${screen.id}.title`);
  let body: ReactNode;
  if (screen.kind === "notfound") {
    body = <Panel tone="neutral"><p>{useStr("notfound.body")}</p><div className="actions"><LinkButton href={url("landing")} primary>{useStr("notfound.action")}</LinkButton></div></Panel>;
  } else if (state === "normal") {
    body = <Content screen={screen} />;
  } else {
    body = <StatePanel state={state} href={screen.stateActions?.[state] || FALLBACK_ACTION[state] || screen.path} />;
  }
  return (
    <Frame screen={screen} reversed={reversed} apiVersion={apiVersion}>
      <h1>{title}</h1>
      {body}
    </Frame>
  );
}
