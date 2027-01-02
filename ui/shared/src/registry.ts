import type { ReactNode } from "react";
import type { Copy, Surface } from "./copy.js";
import type { PartState } from "./parts/index.js";
import { consoleSample } from "./screens/console-sample.js";
import { personSample } from "./screens/person-sample.js";

// The screen registry (design v3.3 section 11A): route, name, required permission, parts used, copy keys and states. Adding a screen is one entry here plus one screen file; no router, shell or frame is edited.
export interface ScreenContext { copy: Copy; state: PartState; data: unknown; surface: Surface }
export interface StateRow { parts: string[]; copyKeys: string[] }
export interface ScreenEntry {
  route: string;
  surface: Surface;
  nameKey: string;               // the copy key of the screen's name (the page title and the navigation)
  permission: string | null;     // null: no permission beyond a session
  nav: boolean;                  // listed in the navigation
  parts: string[];
  copyKeys: string[];
  states: Record<PartState, StateRow>;
  render: (ctx: ScreenContext) => ReactNode;
}

const allStates = (normal: StateRow): Record<PartState, StateRow> => {
  const rest: StateRow = { parts: ["StateMessage"], copyKeys: ["state.next"] };
  return { normal, loading: rest, empty: rest, partial: rest, stale: rest, denied: rest, refused: rest, held: rest, unknown: rest, running: rest };
};

export const SCREENS: readonly ScreenEntry[] = [
  { route: "/console/sample", surface: "console", nameKey: "sample.name", permission: "console.read", nav: true, parts: ["Panel", "Table", "StageList", "Button"],
    copyKeys: ["sample.title", "home.table.caption", "home.table.action", "home.table.state", "stages.label", "stages.rest"], states: allStates({ parts: ["Panel", "Table", "StageList"], copyKeys: ["sample.title"] }), render: consoleSample },
  { route: "/person/sample", surface: "person", nameKey: "sample.name", permission: null, nav: false, parts: ["ConfirmationPacket"],
    copyKeys: ["packet.heading", "packet.no", "packet.yes"], states: allStates({ parts: ["ConfirmationPacket"], copyKeys: ["packet.heading"] }), render: personSample },
];
