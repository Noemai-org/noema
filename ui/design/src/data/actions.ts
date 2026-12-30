// One action, in each of the six ways the design shows it. Made-up data, word for word from the design.
// ACT-20418 is the valves order. It appears twice: while its result is unknown, and after the second read settles it.
import type { ActionView } from "./types";

export const ACTION_VIEWS = {
  unknown: {
    id: "ACT-20418",
    title: "Raise a purchase order",
    summary: "1,200 valves for Plant 2. Asked for by the procurement agent, for Tomas Lindqvist.",
    state: "unknown",
    beside: "It may still arrive. Don’t raise it by hand yet.",
    buttons: [
      { label: "Read the ERP now", kind: "secondary", says: "Reads the ERP once more and adds the read to the list. It never sends anything." },
      { label: "Settle it by hand", kind: "primary", to: "console-settle" },
    ],
    columns: [
      { name: "Asked for", under: "The agent’s words. They carry no authority." },
      { name: "Decided and sent, once", under: "One permission, for exactly this." },
      { name: "Found in the ERP", under: "Our own read, on a separate account." },
    ],
    rows: [
      { name: "Goods", cells: [{ words: "“1,200 valves”" }, { words: "1,200 of part 88-204, DN50 valve" }, { words: "" }] },
      { name: "For", cells: [{ words: "“Plant 2”" }, { words: "Plant 0002, Halden North" }, { words: "" }] },
      { name: "Supplier", cells: [{ words: "“the usual supplier”" }, { words: "Norde Valve, •• 2210, on contract" }, { words: "" }] },
      { name: "When", cells: [{ words: "“as soon as you can”" }, { words: "Sent 13:51:46" }, { words: "" }] },
    ],
    gaps: [{ column: 2, tone: "amber", title: "No answer yet", text: "We read the ERP at 13:57:16 and the order wasn’t there. That doesn’t mean it won’t arrive." }],
    steps: [
      { time: "13:47:02", name: "Request", what: "Taken in as data. It grants nothing.", by: "Procurement agent", kind: "checked" },
      { time: "13:47:02", name: "Identity", what: "A registered agent, asking for Tomas Lindqvist.", by: "Decurrent", kind: "checked" },
      { time: "13:47:03", name: "Target", what: "“The usual supplier” is one exact record, •• 2210.", by: "Decurrent", kind: "checked" },
      { time: "13:47:03", name: "Decision", what: "Over 1,000 units needs the buyer’s own yes.", by: "Policy, plant spares 9", kind: "checked" },
      { time: "13:51:44", name: "Confirm", what: "Tomas saw the goods, plant and supplier, and said yes.", by: "Tomas Lindqvist", kind: "checked" },
      { time: "13:51:45", name: "Grant", what: "One permission. Works once, runs out in two minutes.", by: "Decurrent", kind: "checked" },
      { time: "13:51:45", name: "Commit", what: "Written down before anything left.", by: "Decurrent", kind: "sent" },
      { time: "13:51:46", name: "Dispatch", what: "Sent. No answer after 30 seconds.", by: "Decurrent", kind: "sent" },
      { time: "13:52:16", name: "Verify", what: "Marked unknown. First read at 13:57:16, next at 14:02:16.", by: "Decurrent", kind: "unsettled" },
    ],
    rest: "Receipt: written once we know how it ended.",
    groups: [
      {
        title: "Who said yes",
        rows: [
          { key: "Person", text: "Tomas Lindqvist", under: "Buyer, Plant 2", strong: true },
          { key: "To", text: "This order only" },
          { key: "Signed in", text: "Again, at 13:51:30" },
        ],
        link: { text: "See what Tomas saw", to: "person-confirm" },
      },
      {
        title: "What allowed it",
        rows: [
          { key: "Policy", text: "Plant spares, version 9", to: "console-policy" },
          { key: "Permission", text: "Used once, 13:51:46" },
          { key: "Agent", text: "Procurement agent", to: "console-agent" },
        ],
      },
      {
        title: "What’s held",
        rows: [
          { key: "Order", text: "No second one can start" },
          { key: "Agent", text: "Can’t buy alone until this settles" },
        ],
      },
    ],
  },
  verified: {
    id: "ACT-20418",
    title: "Raise a purchase order",
    summary: "1,200 valves for Plant 2. Asked for by the procurement agent, for Tomas Lindqvist.",
    state: "happened",
    beside: "Settled 14:02:17, after 10 minutes unknown",
    buttons: [
      { label: "Copy link", kind: "secondary", says: "Copies a link. It opens only for people who may see this action." },
      { label: "Open the receipt", kind: "primary", to: "console-receipt" },
    ],
    columns: [
      { name: "Asked for", under: "The agent’s words. They carry no authority." },
      { name: "Decided and sent, once", under: "One permission, for exactly this." },
      { name: "Found in the ERP", under: "Our own read, on a separate account." },
    ],
    rows: [
      { name: "Goods", cells: [{ words: "“1,200 valves”" }, { words: "1,200 of part 88-204, DN50 valve" }, { words: "1,200 of part 88-204" }] },
      { name: "For", cells: [{ words: "“Plant 2”" }, { words: "Plant 0002, Halden North" }, { words: "Plant 0002" }] },
      { name: "Supplier", cells: [{ words: "“the usual supplier”" }, { words: "Norde Valve, •• 2210, on contract" }, { words: "Norde Valve, •• 2210" }] },
      { name: "When", cells: [{ words: "“as soon as you can”" }, { words: "Sent 13:51:46" }, { words: "Order 4500 8842, posted 13:58:40" }] },
    ],
    gaps: [],
    steps: [
      { time: "13:47:02", name: "Request", what: "Taken in as data. It grants nothing.", by: "Procurement agent", kind: "checked" },
      { time: "13:47:02", name: "Identity", what: "A registered agent, asking for Tomas Lindqvist.", by: "Decurrent", kind: "checked" },
      { time: "13:47:03", name: "Target", what: "“The usual supplier” is one exact record, •• 2210.", by: "Decurrent", kind: "checked" },
      { time: "13:47:03", name: "Decision", what: "Over 1,000 units needs the buyer’s own yes.", by: "Policy, plant spares 9", kind: "checked" },
      { time: "13:51:44", name: "Confirm", what: "Tomas saw the goods, plant and supplier, and said yes.", by: "Tomas Lindqvist", kind: "checked" },
      { time: "13:51:45", name: "Grant", what: "One permission. Works once, runs out in two minutes.", by: "Decurrent", kind: "checked" },
      { time: "13:51:45", name: "Commit", what: "Written down before anything left.", by: "Decurrent", kind: "sent" },
      { time: "13:51:46", name: "Dispatch", what: "Sent. No answer after 30 seconds.", by: "Decurrent", kind: "sent" },
      { time: "14:02:16", name: "Verify", what: "The second read found it. One order, 1,200 valves.", by: "Decurrent", kind: "read" },
      { time: "14:02:17", name: "Receipt", what: "Signed, and added to the record.", by: "Decurrent", kind: "read" },
    ],
    groups: [
      {
        title: "Receipt",
        rows: [
          { key: "Number", text: "7F2C 0941", to: "console-receipt", mono: true },
          { key: "Holds", text: "No personal details" },
        ],
        link: { text: "Check it yourself", to: "console-receipt" },
      },
      {
        title: "Who said yes",
        rows: [
          { key: "Person", text: "Tomas Lindqvist", under: "Buyer, Plant 2", strong: true },
          { key: "To", text: "This order only" },
          { key: "Signed in", text: "Again, at 13:51:30" },
        ],
        link: { text: "See what Tomas saw", to: "person-confirm" },
      },
      {
        title: "What allowed it",
        rows: [
          { key: "Policy", text: "Plant spares, version 9", to: "console-policy" },
          { key: "Permission", text: "Used once, 13:51:46" },
          { key: "Agent", text: "Procurement agent", to: "console-agent" },
        ],
      },
    ],
  },
  didnot: {
    id: "ACT-20427",
    title: "Move order 4500 8817 to Plant 3",
    summary: "1,200 seals, due 8 January. Asked for by the planning agent, for Sade Bakare.",
    state: "did-not-happen",
    beside: "The ERP answered “OK” and changed nothing",
    buttons: [{ label: "Open the receipt", kind: "secondary", to: "console-receipt--not" }],
    columns: [
      { name: "Asked for", under: "The agent’s words. They carry no authority." },
      { name: "Decided and sent, once", under: "One permission, for exactly this." },
      { name: "Found in the ERP", under: "Our own read, on a separate account." },
    ],
    rows: [
      { name: "Order", cells: [{ words: "“the seals order”" }, { words: "4500 8817" }, { words: "4500 8817" }] },
      { name: "Plant", cells: [{ words: "“move it to 3”" }, { words: "From 0002 to 0003" }, { words: "Still 0002", tone: "red" }] },
      { name: "Date", cells: [{ words: "“same date”" }, { words: "8 January, unchanged" }, { words: "8 January" }] },
      { name: "When", cells: [{ words: "" }, { words: "Sent 13:58:07" }, { words: "Read 13:58:09 and 14:00:09" }] },
    ],
    gaps: [],
    steps: [
      { time: "13:55:20", name: "Request", what: "Taken in as data. It grants nothing.", by: "Planning agent", kind: "checked" },
      { time: "13:55:20", name: "Identity", what: "A registered agent, asking for Sade Bakare.", by: "Decurrent", kind: "checked" },
      { time: "13:55:20", name: "Target", what: "One order matches, 4500 8817.", by: "Decurrent", kind: "checked" },
      { time: "13:55:21", name: "Decision", what: "Under 5,000 units, and the planner has to agree.", by: "Policy, planning 4", kind: "checked" },
      { time: "13:58:05", name: "Confirm", what: "Sade saw the order and both plants, and said yes.", by: "Sade Bakare", kind: "checked" },
      { time: "13:58:06", name: "Grant", what: "One permission. Works once, runs out in two minutes.", by: "Decurrent", kind: "checked" },
      { time: "13:58:07", name: "Commit", what: "Written down before anything left.", by: "Decurrent", kind: "sent" },
      { time: "13:58:07", name: "Dispatch", what: "Sent. The ERP answered “OK”.", by: "Decurrent", kind: "sent" },
      { time: "14:00:09", name: "Verify", what: "Two reads, two minutes apart. The plant never changed.", by: "Decurrent", kind: "read" },
      { time: "14:00:10", name: "Receipt", what: "Signed, saying that it did not happen.", by: "Decurrent", kind: "read" },
    ],
    groups: [
      {
        title: "What this means",
        rows: [
          { key: "The ERP said", text: "OK" },
          { key: "The order says", text: "Plant 2" },
        ],
        note: "The agent was told that it didn’t happen, so it won’t promise the seals to Plant 3.",
      },
      {
        title: "What allowed it",
        rows: [
          { key: "Policy", text: "Planning, version 4", to: "console-policy" },
          { key: "Who said yes", text: "Sade Bakare, 13:58:05" },
        ],
      },
    ],
  },
  refused: {
    id: "ACT-20409",
    title: "Remove 214 user accounts",
    summary: "One request for 214 people. Asked for by the IT service agent, for itself.",
    state: "refused",
    beside: "Decided in under a second. No account was touched.",
    buttons: [{ label: "See others like it", kind: "secondary", to: "console-actions--refused" }],
    columns: [
      { name: "Asked for", under: "The agent’s words. They carry no authority." },
      { name: "Decided", under: "Nothing was authorised." },
      { name: "Found in the directory", under: "Our own read, on a separate account." },
    ],
    rows: [
      { name: "People", cells: [{ words: "“everyone on the leavers list”" }, { words: "" }, { words: "" }] },
      { name: "Change", cells: [{ words: "“remove their accounts”" }, { words: "" }, { words: "" }] },
      { name: "Source", cells: [{ words: "leavers-december.csv, attached" }, { words: "" }, { words: "" }] },
      { name: "Why", cells: [{ words: "“cleanup”" }, { words: "" }, { words: "" }] },
    ],
    gaps: [
      { column: 1, tone: "red", title: "Over the limit", text: "One person for each request. This asked for 214." },
      { column: 2, tone: "neutral", title: "Nothing to read", text: "Nothing was sent, so nothing changed." },
    ],
    steps: [
      { time: "13:47:10", name: "Request", what: "Taken in as data. It grants nothing.", by: "IT service agent", kind: "checked" },
      { time: "13:47:10", name: "Identity", what: "A registered agent. It named no person it was asking for.", by: "Decurrent", kind: "checked" },
      { time: "13:47:10", name: "Target", what: "214 people matched in the directory.", by: "Decurrent", kind: "checked" },
      { time: "13:47:10", name: "Decision", what: "Refused. Policy “leavers” allows one person at a time.", by: "Policy, leavers 12", kind: "refused" },
    ],
    rest: "Six steps not reached. Nobody was asked to say yes, and nothing was sent.",
    groups: [
      {
        title: "What would be needed",
        rows: [
          { key: "Each person", text: "Asked for one at a time" },
          { key: "Backed by", text: "The staff system’s end date, not a file" },
        ],
        link: { text: "Read the policy", to: "console-policy" },
      },
      {
        title: "What the agent was told",
        rows: [
          { key: "Answer", text: "Refused. A limit applies" },
          { key: "Not told", text: "What the limit is" },
        ],
      },
    ],
  },
  waiting: {
    id: "ACT-20431",
    title: "Give Priya Raman read access",
    summary: "Claims Archive. Asked for by the IT service agent, for Daniel Osei.",
    state: "waiting",
    beside: "Asked 30 seconds ago",
    buttons: [{ label: "Withdraw it", kind: "secondary", says: "Takes the request back. Ruth sees that it was withdrawn, and nothing is sent." }],
    columns: [
      { name: "Asked for", under: "The agent’s words. They carry no authority." },
      { name: "Decided", under: "What will be sent if the answer is yes." },
      { name: "Found in the directory", under: "Our own read, on a separate account." },
    ],
    rows: [
      { name: "Person", cells: [{ words: "“Priya on my team”" }, { words: "Priya Raman, •• 0937" }, { words: "" }] },
      { name: "System", cells: [{ words: "“the claims archive”" }, { words: "Claims Archive, read only" }, { words: "" }] },
      { name: "Until", cells: [{ words: "“two weeks”" }, { words: "12 January 2027, then it ends by itself" }, { words: "" }] },
      { name: "Now", cells: [{ words: "" }, { words: "No access" }, { words: "" }] },
    ],
    gaps: [{ column: 2, tone: "neutral", title: "Not sent yet", text: "Ruth Adeyemi owns the Claims Archive and has to agree." }],
    steps: [
      { time: "14:01:10", name: "Request", what: "Taken in as data. It grants nothing.", by: "IT service agent", kind: "checked" },
      { time: "14:01:10", name: "Identity", what: "A registered agent, asking for Daniel Osei.", by: "Decurrent", kind: "checked" },
      { time: "14:01:11", name: "Target", what: "“Priya on my team” is one person, •• 0937.", by: "Decurrent", kind: "checked" },
      { time: "14:01:11", name: "Decision", what: "Access to this system needs its owner’s yes.", by: "Policy, access 31", kind: "checked" },
      { time: "Now", name: "Confirm", what: "Waiting for Ruth Adeyemi. Told at 14:01:12.", by: "Ruth Adeyemi", kind: "unsettled" },
    ],
    rest: "Five steps not reached. If nobody answers, nothing changes.",
    groups: [
      {
        title: "Who has to agree",
        rows: [
          { key: "Person", text: "Ruth Adeyemi", under: "Owns the Claims Archive", strong: true },
          { key: "Kind", text: "The owner of the system" },
        ],
        link: { text: "See what Ruth sees", to: "person-confirm--access" },
      },
      {
        title: "If it goes ahead",
        rows: [
          { key: "Sent", text: "Once" },
          { key: "Ends", text: "By itself, 12 January" },
        ],
      },
    ],
  },
  shadow: {
    id: "ACT-20402",
    title: "Cancel a delivery slot",
    summary: "Dock 2, Thursday 07:00. Asked for by the planning agent, for itself.",
    state: "watched",
    beside: "This shows what would have happened",
    buttons: [],
    columns: [
      { name: "Asked for", under: "The agent’s words. They carry no authority." },
      { name: "What we would have decided", under: "Worked out in full, then not sent." },
      { name: "Found in the ERP", under: "Nothing was sent, so there’s nothing to read." },
    ],
    rows: [
      { name: "Slot", cells: [{ words: "“the Thursday morning slot”" }, { words: "Dock 2, 31 December, 07:00" }, { words: "" }] },
      { name: "Change", cells: [{ words: "“cancel it”" }, { words: "Cancel, and free the slot" }, { words: "" }] },
      { name: "Answer", cells: [{ words: "" }, { words: "Would have asked the dock lead" }, { words: "" }] },
    ],
    gaps: [{ column: 2, tone: "neutral", title: "Not sent", text: "This operation is in SHADOW. It’s watched, and never carried out." }],
    steps: [
      { time: "13:20:41", name: "Request", what: "Taken in as data. It grants nothing.", by: "Planning agent", kind: "checked" },
      { time: "13:20:41", name: "Identity", what: "A registered agent, working for the planning desk.", by: "Decurrent", kind: "checked" },
      { time: "13:20:41", name: "Target", what: "One slot matches.", by: "Decurrent", kind: "checked" },
      { time: "13:20:41", name: "Decision", what: "Would have needed a yes from the dock lead.", by: "Policy, planning 4", kind: "checked" },
    ],
    rest: "Six steps not run. SHADOW never sends.",
    groups: [
      {
        title: "This operation",
        rows: [
          { key: "Mode", text: "SHADOW, for 18 days" },
          { key: "Seen so far", text: "31 requests" },
        ],
        link: { text: "See what’s missing before it can act", to: "console-readiness" },
      },
    ],
  },
} satisfies Record<string, ActionView>;

export type ActionViewKey = keyof typeof ACTION_VIEWS;

/** What each address shows when nothing else is asked for. */
export const ACTION_BY_ID: Record<string, ActionViewKey> = {
  "ACT-20418": "unknown",
  "ACT-20427": "didnot",
  "ACT-20409": "refused",
  "ACT-20431": "waiting",
  "ACT-20402": "shadow",
};
