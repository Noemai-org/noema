import { color, type Color } from "../styles/tokens";
import { STATES, type ActionState } from "./State";

type Props = { state: ActionState; width?: number; height?: number; wall?: Color; ink?: Color; line?: Color };

/** How far an action got: a line in from the agent, the wall with its one way through, and the system on the right. */
export function Reach({ state, width: w = 172, height: h = 26, wall = "black", ink = "ink", line = "soft-line" }: Props) {
  const g = w * 0.6;
  const y = h / 2;
  const e = w - 9;
  const run = (from: number, to: number, tone: Color, dash?: string) => <path d={`M${from} ${y}H${to}`} stroke={color(tone)} strokeWidth={2} strokeDasharray={dash} />;
  const target = (tone: Color, dash?: string) => <rect x={w - 8} y={y - 6} width={7.4} height={12} fill="none" stroke={color(tone)} strokeWidth={1.5} strokeDasharray={dash} />;
  return (
    <svg width={w} height={h} viewBox={`0 0 ${w} ${h}`} role="img" aria-label={`How far it got: ${STATES[state].words}`} style={{ flex: "none" }}>
      <path d={`M${g} 0H${g + 9}V${y - 3.6}H${g + 4}L${g} ${y - 9}Z`} fill={color(wall)} />
      <rect x={g} y={y + 3.6} width={9} height={h - y - 3.6} fill={color(wall)} />
      {state === "happened" && <>{run(0, e, ink)}<rect x={w - 8} y={y - 6} width={7.4} height={12} fill={color("green")} /></>}
      {state === "did-not-happen" && <>{run(0, e, ink)}<rect x={w - 7.2} y={y - 5.2} width={6} height={10.4} fill={color("white")} stroke={color(ink)} strokeWidth={1.6} /></>}
      {state === "unknown" && <>{run(0, g + 14, ink)}{run(g + 17, e, "amber-bright", "3.5 3")}{target("amber-bright", "2.6 2.4")}</>}
      {state === "refused" && <>{run(0, w * 0.33, ink)}<rect x={w * 0.33} y={y - 5.5} width={2.4} height={11} fill={color("red")} />{target(line)}</>}
      {state === "waiting" && <>{run(0, w * 0.45, ink)}<circle cx={w * 0.45 + 4} cy={y} r={3.6} fill={color("white")} stroke={color(ink)} strokeWidth={1.8} />{target(line)}</>}
      {state === "watched" && <>{run(0, g - 4, "stone", "3 3")}{target(line)}</>}
      {(state === "committed" || state === "held") && <>{run(0, g - 3, ink)}{target(line)}</>}
      {state === "in-progress" && <>{run(0, g + 14, ink)}{run(g + 14, e, line)}{target(line)}</>}
      {state === "handed-off" && <>{run(0, w * 0.3, ink)}<path d={`M${w * 0.3 - 1} ${y}V${h - 3}H${w * 0.3 + 13}`} fill="none" stroke={color(ink)} strokeWidth={2} />{target(line)}</>}
      {state === "expired" && <>{run(0, w * 0.45, "stone")}<rect x={w * 0.45} y={y - 5} width={2} height={10} fill={color("stone")} />{target(line)}</>}
      {state === "answered" && <>{run(0, w * 0.33, ink)}<circle cx={w * 0.33 + 3} cy={y} r={3} fill={color(ink)} />{target(line)}</>}
    </svg>
  );
}
