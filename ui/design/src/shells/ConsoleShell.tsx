import { Fragment, type ReactNode } from "react";
import { Link } from "react-router";
import { explain } from "../dev/explain";
import { Brand, Icon, Initials, LineIcon, StopSign } from "../parts";
import type { IconName } from "../parts/icon-paths";
import { COMPANY, COUNTS } from "../data/halden";
import { HELP, PLACES, type PageName, type PlaceKey, url } from "../routes";
import { color, type Color } from "../styles/tokens";

/** What the bar at the top says about the whole of Decurrent. It is always in words, never only in colour. */
export type RunStatus = "on" | "finishing" | "settled" | "off" | "not-delivered" | "cannot-be-read";

const RUN: Record<RunStatus, { words: string; dot: Color; act: string; red: boolean; to: string }> = {
  on: { words: "On", dot: "green", act: "Stop everything", red: true, to: url("console-stop") },
  finishing: { words: "Finishing, 3 left", dot: "amber-bright", act: "Stop ordered", red: false, to: url("console-stop--finishing") },
  settled: { words: "Settled (1 held)", dot: "amber-bright", act: "Lift the stop", red: false, to: url("console-lift") },
  off: { words: "Off", dot: "ink", act: "Lift the stop", red: false, to: url("console-lift") },
  "not-delivered": { words: "Stop not delivered", dot: "red", act: "Try the stop again", red: true, to: url("console-stop--finishing") },
  "cannot-be-read": { words: "Can’t be read", dot: "red", act: "Stop everything", red: true, to: url("console-stop") },
};

type Props = { place: PlaceKey; page?: PageName; status?: RunStatus; counts?: boolean; person?: string; children: ReactNode };

/** The frame of every console page. Wide enough, the places stand at the side. On a tablet and a phone they are behind the menu button. The stop is always in view. */
export function ConsoleShell({ place, page, status = "on", counts = true, person = "Amara Oyelaran", children }: Props) {
  const run = RUN[status];
  const brand = <Brand surface="Console" to={url("console-home")} />;
  return (
    <div className="app">
      <aside className="sidebar">{brand}<Workspace /><Places place={place} page={page} counts={counts} /><Help /></aside>
      <div className="work">
        <header className="topbar">
          <div className="topbar-brand" data-again>
            <details className="menu">
              <summary aria-label="Menu"><svg viewBox="0 0 20 20" width="20" height="20" aria-hidden="true"><path d="M3 6H17M3 10H17M3 14H17" stroke="currentColor" strokeWidth="1.6" strokeLinecap="round" /></svg></summary>
              <div className="menu-panel"><Workspace /><Places place={place} page={page} counts={counts} /><Help account /></div>
            </details>
            {brand}
          </div>
          <button type="button" className="search" onClick={() => explain("Opens search over this page. Ctrl K does the same.")}>
            <Icon name="search" size={17} tone="faded" /><span>Find an action, agent, receipt or page</span><kbd className="mono-small">Ctrl K</kbd>
          </button>
          <div className="topbar-right">
            <span className="running" role="status"><span className="dot8" style={{ background: color(run.dot) }} />{run.words}</span>
            <Link to={run.to} className={run.red ? "stop" : "stop stop-dark"}><StopSign /><span>{run.act}</span></Link>
            <Link to={url("console-you")} aria-label={`${person}, your account`}><Initials name={person} /></Link>
          </div>
        </header>
        <main className="content col g26">{children}</main>
      </div>
    </div>
  );
}

function Workspace() {
  return (
    <button type="button" className="workspace" onClick={() => explain("Lists the organisations and environments you belong to. Production is a separate one.")}>
      <span><strong>{COMPANY.name}</strong></span><LineIcon name="updown" stroke={1.4} />
    </button>
  );
}

function Places({ place, page, counts }: Pick<Props, "place" | "page" | "counts">) {
  return (
    <nav aria-label="Places">
      <ul className="places">
        {PLACES.map((item) => {
          const here = item.key === place;
          const open = here && item.pages.length > 0;
          return (
            <li key={item.key}>
              <Link className="place" to={item.to} aria-current={here && !open ? "page" : undefined} data-open={open || undefined}>
                <Icon name={item.icon as IconName} /><span>{item.name}</span>{counts && item.key === "actions" && !here ? <span className="count">{COUNTS.waitingOnPeople}</span> : null}
              </Link>
              {open ? (
                <ul>
                  {item.pages.map((sub) => (
                    <Fragment key={sub.name}>
                      {"group" in sub ? <li className="small c-faded under">{sub.group}</li> : null}
                      <li><Link to={sub.to} aria-current={sub.name === page ? "page" : undefined}><span>{sub.name}</span>{counts && "count" in sub ? <span className="count">{sub.count}</span> : null}</Link></li>
                    </Fragment>
                  ))}
                </ul>
              ) : null}
            </li>
          );
        })}
      </ul>
    </nav>
  );
}

function Help({ account }: { account?: boolean }) {
  return (
    <ul className="help">
      {account ? <li><Link to={url("console-you")}><Icon name="person" tone="faded" /><span>Your account</span></Link></li> : null}
      {HELP.map((item) => <li key={item.name}><Link to={item.to}><Icon name={item.icon as IconName} tone="faded" /><span>{item.name}</span></Link></li>)}
    </ul>
  );
}
