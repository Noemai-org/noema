import { SvgText } from "../../parts";
import { NOW, VALVES_ORDER } from "../../data/halden";
import { color, type Color } from "../../styles/tokens";
import { say } from "../../words";

const WIDTH = 1144;
const HEIGHT = 266;
const LEFT = 132;
/** The axis runs from 13:46.4 to 14:03.4. */
const START = 46.4;
const END = 63.4;
const PER_MINUTE = (WIDTH - LEFT - 10) / (END - START);
const LANES = [[say("console-action.agent"), 22], [say("parts.decurrent"), 84], [say("parts.tomas"), 150], [say("console-action.erp"), 212]] as const;

const at = (minutes: number) => LEFT + (minutes - START) * PER_MINUTE;
/** Where a wall-clock time sits on the axis. */
const place = (clock: string) => {
  const [h = 0, m = 0, s = 0] = clock.split(":").map(Number);
  return at((h - 13) * 60 + m + s / 60);
};

type Moment = { time?: string; what: string; where?: string; tone: "ink" | "line" | "amber" | "rust" | "red" | "green" };

/** The same moments as a list, for a page too narrow to read a clock on. The design shows one or the other, never both. */
function moments(settled: boolean): Moment[] {
  const t = VALVES_ORDER.times;
  return [
    { time: t.asked, what: say("console-action.asks-for-the-valves"), where: say("console-action.agent"), tone: "ink" },
    { time: "13:47:03", what: say("console-action.decided-in-a-second-then-waited"), where: say("console-action.decurrent"), tone: "line" },
    { time: t.saidYes, what: say("console-action.says-yes"), where: say("console-action.tomas"), tone: "ink" },
    { time: t.sent, what: say("console-action.sent-once"), where: say("parts.decurrent-to-the-erp"), tone: "ink" },
    { time: t.markedUnknown, what: say("console-action.not-known-nothing-is-sent-again"), where: say("console-action.decurrent"), tone: "amber" },
    { time: t.firstRead, what: say("console-action.first-read-not-there"), where: say("parts.decurrent-reads-the-erp"), tone: "rust" },
    ...(settled
      ? [{ time: t.posted, what: say("parts.posted"), where: say("console-action.erp"), tone: "ink" }, { time: t.secondRead, what: say("console-action.second-read-found"), where: say("parts.decurrent-reads-the-erp"), tone: "green" }] satisfies Moment[]
      : [{ what: say("parts.now", { time: NOW.exact }), tone: "red" }, { time: t.secondRead, what: say("console-action.reads-again"), where: say("parts.decurrent-reads-the-erp"), tone: "line" }] satisfies Moment[]),
  ];
}

export function OrderTimeline({ settled }: { settled: boolean }) {
  return (
    <figure className="fig two dw960 tbl-box" style={{ ["--w" as string]: `${WIDTH}px` }}>
      <div className="fig-wide"><Clock settled={settled} /></div>
      <div className="fig-narrow" data-again>
        <ol className="nline">{moments(settled).map((m) => <li key={m.what} className={`n-${m.tone}`}>{m.time ? <span className="mono-small">{m.time}</span> : null}<strong>{m.what}</strong>{m.where ? <span>{m.where}</span> : null}</li>)}</ol>
      </div>
    </figure>
  );
}

/** The valves order drawn against the clock, so the ten minutes of not knowing can be seen. */
function Clock({ settled }: { settled: boolean }) {
  const t = VALVES_ORDER.times;
  const [asked, yes, sent, unknown, posted, first, second, now] = [t.asked, t.saidYes, t.sent, t.markedUnknown, t.posted, t.firstRead, t.secondRead, NOW.exact].map(place) as [number, number, number, number, number, number, number, number];
  const barEnd = settled ? second : now;
  const minutes = Array.from({ length: 17 }, (_, i) => 47 + i);
  const line = (d: string, tone: Color, width: number, dash?: string) => <path d={d} fill="none" stroke={color(tone)} strokeWidth={width} strokeLinecap="round" strokeLinejoin="round" strokeDasharray={dash} />;
  const dot = (x: number, y: number) => <circle cx={x} cy={y} r={5} fill={color("ink")} stroke={color("white")} strokeWidth={2} />;
  return (
    <svg viewBox={`0 0 ${WIDTH} ${HEIGHT}`} role="img" aria-label={settled ? say("parts.clock-settled") : say("parts.clock-open")}>
      {LANES.map(([name, y]) => <g key={name}><SvgText x={0} y={y - 10} look="ui-strong">{name}</SvgText><rect x={LEFT} y={y} width={WIDTH - LEFT} height={1} fill={color("line")} /></g>)}
      {minutes.map((m) => (
        <g key={m}>
          <rect x={at(m)} y={238} width={1} height={6} fill={color("stone")} />
          {m % 2 ? <SvgText x={at(m)} y={247} look="mono-small" tone="faded" align="middle">{`${13 + Math.floor(m / 60)}:${String(m % 60).padStart(2, "0")}`}</SvgText> : null}
        </g>
      ))}
      {line(`M${asked} 22V84`, "ink", 1.4)}{dot(asked, 22)}
      <SvgText x={asked + 12} y={0} tone="faded">{say("console-action.asks-for-the-valves")}</SvgText>
      <rect x={asked} y={79} width={yes - asked} height={10} rx={5} fill={color("white")} stroke={color("ink")} strokeWidth={1.3} />
      <SvgText x={asked + 12} y={95} tone="faded">{say("console-action.decided-in-a-second-then-waited")}</SvgText>
      {line(`M${yes} 145V89`, "ink", 1.4)}{dot(yes, 150)}
      <SvgText x={yes - 12} y={156} tone="faded" align="end">{say("console-action.says-yes")}</SvgText>
      {line(`M${sent + 7} 89V212`, "ink", 1.8)}
      {line(`M${sent + 2.5} 200L${sent + 7} 206L${sent + 11.5} 200`, "ink", 1.6)}
      <SvgText x={sent + 16} y={166} tone="faded">{say("console-action.sent-once")}</SvgText>
      <rect x={unknown} y={73} width={barEnd - unknown} height={22} rx={4} fill={color("amber-bright")} />
      <SvgText x={unknown + 12} y={75} look="small-strong" tone="black">{say("console-action.not-known-nothing-is-sent-again")}</SvgText>
      {line(`M${first} 212V98`, "rust", 1.5, "1 4")}{line(`M${first - 4} 104L${first} 97L${first + 4} 104`, "rust", 1.4)}
      <SvgText x={first - 9} y={117} tone="faded" align="end">{say("console-action.first-read-not-there")}</SvgText>
      {settled ? (
        <>
          {dot(posted, 212)}<SvgText x={posted} y={219} align="middle">{say("parts.posted-at", { time: t.posted })}</SvgText>
          {line(`M${second} 212V98`, "rust", 1.5, "1 4")}{line(`M${second - 4} 104L${second} 97L${second + 4} 104`, "rust", 1.4)}
          <SvgText x={second - 9} y={117} look="small-strong" tone="green" align="end">{say("console-action.second-read-found")}</SvgText>
        </>
      ) : (
        <>
          {line(`M${now} 0V234`, "red", 1.2)}<SvgText x={now - 7} y={0} look="small-strong" tone="red" align="end">{say("parts.now", { time: NOW.exact })}</SvgText>
          {line(`M${second} 212V98`, "soft-line", 1.5, "1 4")}<SvgText x={second + 7} y={150} tone="faded">{say("parts.reads-again-short")}</SvgText>
        </>
      )}
    </svg>
  );
}
