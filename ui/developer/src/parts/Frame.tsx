import type { ReactNode } from "react";
import { Brand } from "./Brand.js";
import { Chip } from "./Basic.js";
import { useStr } from "../copy.js";
import { GROUP_ORDER, REGISTRY, type Screen } from "../registry.js";

/** The page frame. It carries the Brand part, the environment and the API version on every screen; a screen cannot leave them out (design 11B, unified spec 9.2). */
export function Frame({ screen, reversed, apiVersion, children }: { screen: Screen; reversed: boolean; apiVersion: string; children: ReactNode }) {
  return (
    <div className="page" data-part="frame">
      <header className="frame-head" data-part="frame-head">
        <Brand home="/developers" reversed={reversed} />
        <span className="envline">
          <Chip tone="information"><span data-part="environment">{useStr("env.sandbox")}</span></Chip>
          <Chip><span data-part="api-version">{useStr("env.api")} <span data-literal="">{apiVersion}</span></span></Chip>
          <span className="faded">{useStr("env.credentials")}</span>
        </span>
      </header>
      <div className="frame-body">
        <Nav current={screen.id} />
        <main className="frame-main" id="main">{children}</main>
      </div>
    </div>
  );
}

function Nav({ current }: { current: string }) {
  const label = useStr("nav.label");
  return (
    <nav className="frame-nav" aria-label={label} data-part="nav">
      {GROUP_ORDER.map((g) => (
        <GroupLinks key={g} group={g} current={current} />
      ))}
    </nav>
  );
}
function GroupLinks({ group, current }: { group: string; current: string }) {
  const title = useStr(`nav.group.${group}`);
  const items = REGISTRY.filter((s) => s.group === group && s.nav !== false && s.kind !== "concept");
  return (
    <>
      <span className="faded">{title}</span>
      {items.map((s) => <NavLink key={s.id} s={s} current={current} />)}
    </>
  );
}
function NavLink({ s, current }: { s: Screen; current: string }) {
  const name = useStr(`screen.${s.id}.name`);
  return <a href={s.path} aria-current={s.id === current ? "page" : undefined}>{name}</a>;
}
