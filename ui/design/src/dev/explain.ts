/**
 * Stands in for behaviour that isn't built yet. The words come from `says "..."` in a layout file:
 * they describe what a press does and are never copy for the page. Replace every call before launch.
 */
export function explain(what: string) {
  if (import.meta.env.DEV) console.info(`Not built yet: ${what}`);
}
