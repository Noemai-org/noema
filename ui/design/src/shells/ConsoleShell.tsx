import { Fragment, type ReactNode } from "react";
import { Link } from "react-router";
import { explain } from "../dev/explain";
import { Icon, Initials, LineIcon, Logo, StopSign, Text } from "../parts";
import type { IconName } from "../parts/icon-paths";
import { COMPANY, COUNTS } from "../data/halden";
import { HELP, PLACES, type PageName, type PlaceKey, url } from "../routes";
import { color, type Color } from "../styles/tokens";
import css from "./ConsoleShell.module.css";

/** What the bar at the top says about the whole of Decurrent. `<TopBar> status=` in a layout file. */
export type RunStatus = "running" | "pausing" | "one-unresolved" | "paused" | "not-delivered" | "cannot-be-read";

const RUN: Record<RunStatus, { words: string; dot: Color; act: string; red: boolean; to: string }> = {
  running: { words: "Running", dot: "green", act: "Stop everything", red: true, to: url("console-stop") },
  pausing: { words: "Pausing, 3 left", dot: "amber-bright", act: "Stop ordered", red: false, to: url("console-stop--finishing") },
  "one-unresolved": { words: "Paused, 1 not known", dot: "amber-bright", act: "Lift the stop", red: false, to: url("console-lift") },
  paused: { words: "Paused", dot: "ink", act: "Lift the stop", red: false, to: url("console-lift") },
  "not-delivered": { words: "Stop not delivered", dot: "red", act: "Try the stop again", red: true, to: url("console-stop--finishing") },
  "cannot-be-read": { words: "Can’t be read", dot: "red", act: "Stop everything", red: true, to: url("console-stop") },
};

type Props = { place: PlaceKey; page?: PageName; status?: RunStatus; counts?: boolean; person?: string; children: ReactNode };

export function ConsoleShell({ place, page, status = "running", counts = true, person = "Amara Oyelaran", children }: Props) {
  const run = RUN[status];
  return (
    <div className={css.shell}>
      <aside className={css.sidebar}>
        <div>
          <Link className={css.logo} to={url("console-home")} aria-label="Decurrent, home"><Logo height={19} /></Link>
          <button type="button" className={css.org} onClick={() => explain("Lists the organisations and environments you belong to. Production is a separate one.")}>
            <span><Text as="span" look="ui-strong"><span style={{ display: "block" }}>{COMPANY.name}</span></Text><Text as="span" look="small" tone="rust"><span style={{ display: "block" }}>{COMPANY.environment}</span></Text></span>
            <LineIcon name="updown" tone="faded" stroke={1.4} />
          </button>
          <nav className={css.places} aria-label="Console">
            {PLACES.map((item) => {
              const here = item.key === place;
              const open = here && item.pages.length > 0;
              return (
                <div key={item.key}>
                  <Link to={item.to} className={`${css.place} ${here ? "ui-strong" : "ui"} ${here && !open ? css.here : ""}`} aria-current={here && !open ? "page" : undefined}>
                    <span><Icon name={item.icon as IconName} />{item.name}</span>
                    {counts && item.key === "actions" && !here ? <span className="small-strong">{COUNTS.waitingOnPeople}</span> : null}
                  </Link>
                  {open ? (
                    <div className={css.pages} style={{ marginTop: 1 }}>
                      {item.pages.map((sub) => (
                        <Fragment key={sub.name}>
                        {"group" in sub ? <Text as="span" look="small" tone="faded" className={css.group}>{sub.group}</Text> : null}
                        <Link to={sub.to} className={`${css.page} ${sub.name === page ? `${css.pageHere} ui-strong` : "ui"}`} aria-current={sub.name === page ? "page" : undefined}>
                          {sub.name}{counts && "count" in sub ? <span className={`small-strong ${css.count}`}>{sub.count}</span> : null}
                        </Link>
                        </Fragment>
                      ))}
                    </div>
                  ) : null}
                </div>
              );
            })}
          </nav>
        </div>
        <nav aria-label="Help">
          {HELP.map((item) => <Link key={item.name} to={item.to} className={`${css.help} ui`}><Icon name={item.icon as IconName} tone="faded" />{item.name}</Link>)}
        </nav>
      </aside>
      <div className={css.work}>
        <header className={css.top}>
          <button type="button" className={css.search} onClick={() => explain("Opens search over this page. Ctrl K does the same.")}>
            <span><Icon name="search" size={17} tone="faded" /><Text as="span" tone="stone">Find an action, agent, receipt or page</Text></span>
            <Text as="span" look="mono-small" tone="stone">Ctrl K</Text>
          </button>
          <div className={css.right}>
            <span className={css.status} role="status"><span className={css.dot} style={{ background: color(run.dot) }} /><Text as="span" look="ui-strong">{run.words}</Text></span>
            <Link to={run.to} className={`${css.stop} ui-strong ${run.red ? css.stopRed : css.stopInk}`}><StopSign />{run.act}</Link>
            <Link to={url("console-you")} className={css.you} aria-label={`${person}, your account`}><Initials name={person} /></Link>
          </div>
        </header>
        <main className={css.content}>{children}</main>
      </div>
    </div>
  );
}
