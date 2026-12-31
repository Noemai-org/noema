import { useStr } from "../copy.js";

/** The logo and the name, with the surface's name beside them. One part, in the page frame of every screen (design 11B). The reversed logo is chosen by the theme, never by a screen. */
export function Brand({ home, reversed }: { home: string; reversed: boolean }) {
  const name = useStr("brand.name");
  const surface = useStr("brand.surface");
  const logo = reversed ? "assets/logo/decurrent-logo-reversed.svg" : "assets/logo/decurrent-logo.svg";
  return (
    <span className="brandline" data-part="brand">
      <a className="brand" href={home} aria-label={name}><img src={`${rootPrefix(home)}${logo}`} alt={name} /></a>
      <strong>{name}</strong>
      <span className="surface">{surface}</span>
    </span>
  );
}
function rootPrefix(home: string): string {
  return home.endsWith("/") ? home : `${home}/`;
}
