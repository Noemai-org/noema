import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { dirname, join } from "node:path";

export const ROOT = join(dirname(fileURLToPath(import.meta.url)), "..", "..");
const json = (path) => JSON.parse(readFileSync(join(ROOT, path), "utf8"));

export const SCREENS = json("design/routes.json").screens;
const COPY = {};
/** The words of a state, in order. The state lists keys. The sentences are in design/copy, one file for each surface. */
export function wordsOf(id) {
  const surface = SCREENS.find((screen) => screen.states.some((state) => state.id === id)).surface;
  COPY[surface] ??= json(`design/copy/${surface}.json`);
  return json(`design/words/${id}.json`).words.split(" ").map((key) => {
    const at = key.indexOf(".");
    const words = COPY[surface][key.slice(0, at)]?.[key.slice(at + 1)];
    if (words === undefined) throw new Error(`design/copy/${surface}.json has no ${key}, and ${id} uses it.`);
    return words;
  });
}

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
