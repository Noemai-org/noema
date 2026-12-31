import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { dirname, join } from "node:path";

export const ROOT = join(dirname(fileURLToPath(import.meta.url)), "..", "..");
const json = (path) => JSON.parse(readFileSync(join(ROOT, path), "utf8"));

export const SCREENS = json("design/routes.json").screens;
/** Size and weight of each type style. */
export const TYPE = json("design/type.json");
const CHANGES = json("design/word-changes.json").changes;
/** The words of a state, with what changed after it was drawn. */
export const wordsOf = (id) => json(`design/words/${id}.json`).words.map((word) => {
  const change = (text) => CHANGES.reduce((now, { exact, part, to, not = [] }) => {
    if (not.includes(id.split("--")[0])) return now;
    return exact ? (now === exact ? to : now) : now.replaceAll(part, to);
  }, text);
  return { ...word, t: change(word.t), ...(word.lines && { lines: word.lines.map(change) }) };
});

/**
 * Turns what was typed into a list of states to check.
 *   built                    every screen listed in design/built.json
 *   console-action           one screen, every state
 *   console-action--unknown  one state
 *   piece-3                  every screen in a piece of the build order
 */
export function pick(args) {
  if (!args.length) throw new Error("Say what to check: built, a screen, a state or piece-3. The names are in design/routes.json.");
  const chosen = args.flatMap((arg) => {
    const names = arg === "built" ? json("design/built.json") : [arg];
    return names.flatMap((name) => {
      const found = SCREENS.flatMap((screen) => screen.states
        .filter((state) => state.id === name || screen.screen === name || `piece-${screen.piece}` === name)
        .map((state) => ({ ...state, screen: screen.screen })));
      if (!found.length) throw new Error(`There is no screen or state called ${name}.`);
      return found;
    });
  });
  return [...new Map(chosen.map((state) => [state.id, state])).values()];
}

/** Compares letters only, so spacing, line breaks and capitals set by CSS don't matter. */
export const bare = (text) => text.replace(/\s+/g, "").toLowerCase();
