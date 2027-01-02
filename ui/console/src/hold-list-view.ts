// UI-08 (R20 and R31 of 2 Jan 2027; REQ-UI-003; WCAG 2.2 AA; AGENT-13): the operator's list of open holds, drawn on the actions screen. Each hold is a row with the action in words, why it is held, in what state,
// when the hold ends, and a button that opens the action (where the control on the held action is). A reference or a code is never shown; the next page is asked for only with the cursor the backend gave.
import { createElement as h } from "react";
import { EXECUTION_STATE_WORDS } from "./labels.js";
import type { HoldList } from "./hold-list.js";
import { clockTime } from "./session.js";

type Props = { list: HoldList; onOpen: (actionRef: string) => void; onMore: () => void };

export function HoldListPanel({ list, onOpen, onMore }: Props) {
  return h("section", { className: "console-holds", "aria-labelledby": "holds-title" },
    h("h2", { id: "holds-title" }, "Open holds"),
    list.holds.length === 0
      ? h("p", null, "No hold is open.")
      : h("div", { className: "console-table-wrap" }, h("table", { className: "console-table" },
        h("caption", null, "Holds that wait for a person, newest first"),
        h("thead", null, h("tr", null, ["Action", "Why it is held", "State", "Ends", ""].map((c, i) => h("th", { key: i, scope: "col" }, c)))),
        h("tbody", null, list.holds.map((x) => h("tr", { key: x.ref },
          h("th", { scope: "row" }, x.action),
          h("td", { "data-label": "Why it is held" }, x.reason),
          h("td", { "data-label": "State" }, EXECUTION_STATE_WORDS[x.state]),
          h("td", { "data-label": "Ends" }, clockTime(x.notAfter)),
          h("td", null, h("button", { type: "button", className: "console-button", onClick: () => onOpen(x.actionRef) }, "Open action"))))))),
    list.nextCursor ? h("button", { type: "button", onClick: onMore }, "Show more") : null);
}
