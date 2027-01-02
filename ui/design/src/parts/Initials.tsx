import { color, type Color } from "../styles/tokens";
import { Icon } from "./Icon";
import type { IconName } from "./icon-paths";

/** A person. A round tile with their initials. */
export function Initials({ name, size = 30 }: { name: string; size?: number }) {
  const letters = name.split(" ").slice(0, 2).map((word) => word[0]).join("");
  return (
    <span className={size < 40 ? "small-strong" : "read-strong"} aria-hidden="true"
      style={{ display: "inline-flex", alignItems: "center", justifyContent: "center", flex: "none", width: size, height: size, borderRadius: "50%", background: color("clay-pale"), color: color("rust-dark") }}>
      {letters}
    </span>
  );
}

/** An agent or a system. A square tile with an icon, so it never looks like a person. */
export function Mark({ icon, size = 30, ground = "panel", tone = "white" }: { icon: IconName; size?: number; ground?: Color; tone?: Color }) {
  return (
    <span style={{ display: "inline-flex", alignItems: "center", justifyContent: "center", flex: "none", width: size, height: size, borderRadius: "var(--radius-label)", background: color(ground) }}>
      <Icon name={icon} size={size * 0.6} tone={tone} />
    </span>
  );
}
