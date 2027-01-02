import { color, LOOKS, type Color, type Look } from "../styles/tokens";

/** The share of the type size above and below the baseline, read from the font files. */
const RISE = { text: 1.005, mono: 0.925 } as const;
const FALL = { text: 0.295, mono: 0.275 } as const;

type Props = { x: number; /** The top of the first line, as in the drawings. */ y: number; children: string; look?: Look; tone?: Color; align?: "start" | "middle" | "end" };

/** Words inside a drawing. They stay real text, in the same type styles as the page. Use "\n" for a second line. */
export function SvgText({ x, y, children, look = "small", tone = "ink", align = "start" }: Props) {
  const { font, weight, size, line, tracking } = LOOKS[look];
  const base = (line - (RISE[font] + FALL[font]) * size) / 2 + RISE[font] * size;
  return (
    <text fill={color(tone)} fontFamily={`var(--font-${font})`} fontSize={size} fontWeight={weight} letterSpacing={tracking * size} textAnchor={align}>
      {children.split("\n").map((words, i) => <tspan key={words} x={x} y={y + base + i * line}>{words}</tspan>)}
    </text>
  );
}
