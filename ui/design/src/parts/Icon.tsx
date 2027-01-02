import { ICON_PATHS, type IconName } from "./icon-paths";

/** A line icon from the set, in the colour of the words beside it. It is decoration, so it is hidden from screen readers. */
export function Icon({ name, size = 18 }: { name: IconName; size?: number }) {
  return (
    <svg className="ic" viewBox="0 0 24 24" width={size} height={size} fill="none" aria-hidden="true">
      <path d={ICON_PATHS[name]} stroke="currentColor" strokeWidth={1.5} strokeMiterlimit={4} />
    </svg>
  );
}

/** The three lines of a menu button. */
export function MenuSign() {
  return <svg viewBox="0 0 20 20" width={20} height={20} aria-hidden="true"><path d="M3 6H17M3 10H17M3 14H17" stroke="currentColor" strokeWidth={1.6} strokeLinecap="round" /></svg>;
}

/** The logo file, never redrawn. 597.79 by 96 is its own shape. */
export function Logo({ width }: { width: number }) {
  return <img src="/logo/decurrent-logo.svg" alt="Decurrent" width={width} height={Math.round((width * 96) / 597.79)} />;
}

/** The D alone. Only where the name is already in view, as on the document of a receipt. */
export function LogoMark({ width }: { width: number }) {
  return <img src="/logo/decurrent-mark.svg" alt="Decurrent" width={width} height={Math.round((width * 96) / 93)} />;
}
