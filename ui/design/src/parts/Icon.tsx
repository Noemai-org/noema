import { color, type Color } from "../styles/tokens";
import { ICON_PATHS, type IconName } from "./icon-paths";
import { LOGO_BOX, LOGO_PATH, MARK_BOX, MARK_PATH } from "./logo-path";

/** A line icon from the set. It is decoration beside words, so it is hidden from screen readers. */
export function Icon({ name, size = 18, tone = "ink" }: { name: IconName; size?: number; tone?: Color }) {
  return (
    <svg width={size} height={size} viewBox="0 0 24 24" fill="none" aria-hidden="true" style={{ flex: "none" }}>
      <path d={ICON_PATHS[name]} stroke={color(tone)} strokeWidth={1.5} strokeMiterlimit={4} />
    </svg>
  );
}

const LINES = {
  tick: "M3 8.5L6.5 12L13 4.5",
  cross: "M4 4L12 12M12 4L4 12",
  plus: "M8 2.5V13.5M2.5 8H13.5",
  arrow: "M2.5 8H13.5M9 3.5L13.5 8L9 12.5",
  down: "M4 6.5L8 10.5L12 6.5",
  updown: "M5 6.3L8 3.3L11 6.3M5 9.7L8 12.7L11 9.7",
} as const;

/** The six small signs drawn on a 16 box: `<LineIcon>` in a layout file. */
export function LineIcon({ name, size = 16, stroke = 1.6, tone = "ink" }: { name: keyof typeof LINES; size?: number; stroke?: number; tone?: Color }) {
  return (
    <svg width={size} height={size} viewBox="0 0 16 16" fill="none" aria-hidden="true" style={{ flex: "none" }}>
      <path d={LINES[name]} stroke={color(tone)} strokeWidth={stroke} strokeLinecap="round" strokeLinejoin="round" />
    </svg>
  );
}

/** The stop sign. White on red by default, as on the Stop everything button. */
export function StopSign({ size = 16, outer = "white", inner = "red" }: { size?: number; outer?: Color; inner?: Color }) {
  return (
    <svg width={size} height={size} viewBox="0 0 16 16" aria-hidden="true" style={{ flex: "none" }}>
      <path d="M5.1 1H10.9L15 5.1V10.9L10.9 15H5.1L1 10.9V5.1Z" fill={color(outer)} />
      <rect x="5.25" y="5.25" width="5.5" height="5.5" rx=".5" fill={color(inner)} />
    </svg>
  );
}

export function Logo({ height, tone = "ink" }: { height: number; tone?: Color }) {
  return <svg height={height} width={(height * 597.79) / 96} viewBox={LOGO_BOX} role="img" aria-label="Decurrent" style={{ flex: "none" }}><path d={LOGO_PATH} fill={color(tone)} /></svg>;
}

export function LogoMark({ height, tone = "ink" }: { height: number; tone?: Color }) {
  return <svg height={height} width={(height * 93) / 96} viewBox={MARK_BOX} role="img" aria-label="Decurrent" style={{ flex: "none" }}><path d={MARK_PATH} fill={color(tone)} /></svg>;
}
