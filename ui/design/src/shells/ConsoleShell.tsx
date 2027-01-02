import type { ReactNode } from "react";
import { Link } from "react-router";
import { Brand, Button, classes, Icon, MenuSign, PlaceTabs } from "../parts";
import { COMPANY, COUNTS, PEOPLE } from "../data/halden";
import { HELP, PLACES, type PageKey, type PlaceKey, url } from "../routes";
import { say } from "../words";

/** What the bar at the top says about the whole of Decurrent. It is always in words, never only in colour. */
export type RunStatus = "on" | "finishing" | "settled" | "off" | "not-delivered" | "cannot-be-read";

const RUN: Record<RunStatus, { words: string; dot: "g" | "a" | "x"; stopped: boolean }> = {
  on: { words: say("everywhere.on"), dot: "g", stopped: false },
  finishing: { words: say("console-stop.finishing-3-left"), dot: "a", stopped: true },
  settled: { words: say("console-stop.settled-1-held"), dot: "a", stopped: true },
  off: { words: say("console-stop.off"), dot: "x", stopped: true },
  "not-delivered": { words: say("console-stop.stop-not-delivered"), dot: "x", stopped: false },
  "cannot-be-read": { words: say("console-stop.cant-be-read"), dot: "a", stopped: false },
};

type Props = { place: PlaceKey; /** The page inside the place. Its tabs show under the top bar. */ page?: PageKey; status?: RunStatus; person?: string; children: ReactNode };

/** The frame of every console page. Wide enough, the places stand at the side. On a tablet and a phone they are behind the menu button. The logo and the stop are always in view. */
export function ConsoleShell({ place, page, status = "on", person = PEOPLE.amara.name, children }: Props) {
  const run = RUN[status];
  const here = PLACES.find((item) => item.key === place);
  const initials = person.split(" ").slice(0, 2).map((word) => word[0]).join("");
  return (
    <div className="app">
      <aside className="sidebar">
        <Brand surface={say("everywhere.console")} to={url("console-home")} />
        <Link className="ws" to={url("account-pick")}><b>{COMPANY.name}</b></Link>
        <nav aria-label={say("everywhere.places")}><Places on={place} /></nav>
        <ul className="help">{HELP.map((item) => <li key={item.name}><Link to={item.to}><Icon name={item.icon} /><span>{item.name}</span></Link></li>)}</ul>
      </aside>
      <div className="work">
        <div className={classes("top topbar", run.words.length > 4 && "long")}>
          <details className="menu" data-again><summary aria-label="Menu"><MenuSign /></summary><Places on={place} drop /></details>
          <Brand surface={say("everywhere.console")} to={url("console-home")} again />
          <Link className="find" to={url("console-search")}>{say("everywhere.find-an-action-agent-system-or-receipt")}</Link>
          <Link className={`run ${run.dot}`} to={url("console-stop")} role="status"><i />{run.words}</Link>
          {run.stopped ? <Button stop to={url("console-lift")}>{say("console-stop.lift-the-stop")}</Button> : <Button kind="stop" stop to={url("console-stop")}>{say("everywhere.stop-everything")}</Button>}
          <Link className="me" to={url("console-you")} aria-label={say("everywhere.your-account")}>{initials}</Link>
        </div>
        <main>
          {here && page ? <PlaceTabs label={here.name} items={here.pages} on={here.pages.find((item) => item.key === page)?.name ?? ""} /> : null}
          {children}
        </main>
      </div>
    </div>
  );
}

const WAITING = COUNTS.approvals + COUNTS.held + COUNTS.handoffs;

function Places({ on, drop }: { on: PlaceKey; drop?: boolean }) {
  return (
    <ul className={drop ? "drop" : undefined}>
      {PLACES.map((item) => <li key={item.key}><Link to={item.to} aria-current={item.key === on ? "page" : undefined}><Icon name={item.icon} /><span>{item.name}</span>{item.key === "actions" && WAITING ? <em>{WAITING}</em> : null}</Link></li>)}
    </ul>
  );
}
