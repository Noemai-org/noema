// The names of tokens.css, so that TypeScript refuses a token that is not in the file (E46). No value is held here: a value is in tokens.css and nowhere else.
export const TOKEN_NAMES = [
  "alabaster", "white", "pearl", "chalk", "stone", "faded", "ink", "black",
  "green", "green-tint", "amber", "amber-line", "amber-tint", "red", "red-tint", "info", "info-tint",
  "font-text", "font-mono",
  "type-page-title-size", "type-page-title-line", "type-page-title-weight", "type-section-size", "type-section-line", "type-section-weight",
  "type-body-size", "type-body-line", "type-body-weight", "type-read-size", "type-read-line", "type-read-weight",
  "type-label-size", "type-label-line", "type-label-weight", "type-faded-size", "type-faded-line", "type-faded-weight", "type-mono-size", "type-mono-line", "type-mono-weight",
  "space-1", "space-2", "space-3", "space-4", "space-5", "space-6", "space-7", "target", "edge", "edge-focus", "reading", "console-max", "col-min", "logo-height",
  "radius-card", "radius-control", "motion-hover", "motion-menu", "motion-panel", "brand-normal-display", "brand-reversed-display",
] as const;
export type TokenName = (typeof TOKEN_NAMES)[number];
export const token = (name: TokenName): string => `var(--${name})`;
