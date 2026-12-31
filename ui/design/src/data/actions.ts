// One action, in each of the ten ways the design shows it. Made-up data, word for word from the design.
// ACT-418 is the valves order. It appears twice: while its result is unknown, and after the second read settles it.
import type { ActionView } from "./types";

export const ACTION_VIEWS = {
  unknown: {
    id: "ACT-418",
    title: "Raise a purchase order",
    summary: "1,200 valves for Plant 2. Asked for by the procurement agent, for Tomas Lindqvist.",
    state: "unknown",
    beside: "Do not repeat this action. It may still arrive.",
    outcome: "HOLD",
    buttons: [
      { label: "Re-check now", kind: "secondary", to: "console-held-action--recheck" },
      { label: "Record outcome", kind: "primary", to: "console-held-action--record" },
    ],
    columns: [
      { name: "Asked for", under: "The agent’s words. They carry no authority." },
      { name: "Decided and sent, once", under: "One permission, for exactly this." },
      { name: "Found in the ERP", under: "Our own read, on a separate account." },
    ],
    rows: [
      { name: "Goods", cells: [{ words: "“1,200 valves”" }, { words: "1,200 of part V-204, DN50 valve" }, { words: "" }] },
      { name: "For", cells: [{ words: "“Plant 2”" }, { words: "Plant 0002, Halden North" }, { words: "" }] },
      { name: "Supplier", cells: [{ words: "“the usual supplier”" }, { words: "Norde Valve, •• 2210, on contract" }, { words: "" }] },
      { name: "When", cells: [{ words: "“as soon as you can”" }, { words: "Sent 13:51:46" }, { words: "" }] },
    ],
    gaps: [{ column: 2, tone: "amber", title: "No answer yet", text: "We read the ERP at 13:57:16 and the order wasn’t there. That doesn’t mean it won’t arrive." }],
    steps: [
      { time: "13:47:02", name: "Request", what: "Taken in as data. It grants nothing.", by: "Procurement agent", kind: "checked" },
      {
        time: "13:47:02",
        name: "Understanding",
        what: "A registered agent, for Tomas Lindqvist. “The usual supplier” is one exact record, •• 2210.",
        by: "Decurrent",
        kind: "checked",
      },
      { time: "13:47:03", name: "Evidence", what: "Norde Valve is on contract, and Plant 0002 is open. Read just now.", by: "Decurrent", kind: "checked" },
      { time: "13:47:03", name: "Decision", what: "Hold for a person. Over 1,000 units needs the buyer’s own yes.", by: "Policy, plant spares 9", kind: "checked" },
      { time: "13:51:44", name: "Approval", what: "Tomas saw the goods, plant and supplier, and said yes.", by: "Tomas Lindqvist", kind: "checked" },
      { time: "13:51:45", name: "Grant", what: "One permission. Works once, runs out in two minutes.", by: "Decurrent", kind: "checked" },
      { time: "13:51:46", name: "Action", what: "Written down first, then sent once. No answer after 30 seconds.", by: "Decurrent", kind: "sent" },
      { time: "13:52:16", name: "Outcome", what: "Not known yet. First read at 13:57:16, next at 14:02:16.", by: "Decurrent", kind: "unsettled" },
    ],
    rest: "Proof: written once we know how it ended.",
    groups: [
      {
        title: "Who said yes",
        rows: [
          { key: "Person", text: "Tomas Lindqvist", under: "Buyer, Plant 2", strong: true },
          { key: "To", text: "This order only" },
          { key: "Signed in", text: "Again, at 13:51:30" },
          { key: "Vouched for by", text: "Halden’s own sign-in" },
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
    id: "ACT-418",
    title: "Raise a purchase order",
    summary: "1,200 valves for Plant 2. Asked for by the procurement agent, for Tomas Lindqvist.",
    state: "happened",
    beside: "Settled 14:02:17, after 10 minutes unknown",
    outcome: "EXECUTE",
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
      { name: "Goods", cells: [{ words: "“1,200 valves”" }, { words: "1,200 of part V-204, DN50 valve" }, { words: "1,200 of part V-204" }] },
      { name: "For", cells: [{ words: "“Plant 2”" }, { words: "Plant 0002, Halden North" }, { words: "Plant 0002" }] },
      { name: "Supplier", cells: [{ words: "“the usual supplier”" }, { words: "Norde Valve, •• 2210, on contract" }, { words: "Norde Valve, •• 2210" }] },
      { name: "When", cells: [{ words: "“as soon as you can”" }, { words: "Sent 13:51:46" }, { words: "Order •• 8842, posted 13:58:40" }] },
    ],
    gaps: [],
    steps: [
      { time: "13:47:02", name: "Request", what: "Taken in as data. It grants nothing.", by: "Procurement agent", kind: "checked" },
      {
        time: "13:47:02",
        name: "Understanding",
        what: "A registered agent, for Tomas Lindqvist. “The usual supplier” is one exact record, •• 2210.",
        by: "Decurrent",
        kind: "checked",
      },
      { time: "13:47:03", name: "Evidence", what: "Norde Valve is on contract, and Plant 0002 is open. Read just now.", by: "Decurrent", kind: "checked" },
      { time: "13:47:03", name: "Decision", what: "Hold for a person. Over 1,000 units needs the buyer’s own yes.", by: "Policy, plant spares 9", kind: "checked" },
      { time: "13:51:44", name: "Approval", what: "Tomas saw the goods, plant and supplier, and said yes.", by: "Tomas Lindqvist", kind: "checked" },
      { time: "13:51:45", name: "Grant", what: "One permission. Works once, runs out in two minutes.", by: "Decurrent", kind: "checked" },
      { time: "13:51:46", name: "Action", what: "Written down first, then sent once. No answer after 30 seconds.", by: "Decurrent", kind: "sent" },
      { time: "14:02:16", name: "Outcome", what: "The second read found it. One order, 1,200 valves.", by: "Decurrent", kind: "read" },
      { time: "14:02:17", name: "Proof", what: "A signed receipt, added to the record.", by: "Decurrent", kind: "read" },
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
          { key: "Vouched for by", text: "Halden’s own sign-in" },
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
    id: "ACT-427",
    title: "Move order •• 8817 to Plant 3",
    summary: "1,200 seals, due 8 January. Asked for by the planning agent, for Sade Bakare.",
    state: "did-not-happen",
    beside: "The ERP answered “OK” and changed nothing",
    outcome: "EXECUTE",
    buttons: [{ label: "Open the receipt", kind: "secondary", to: "console-receipt--not" }],
    columns: [
      { name: "Asked for", under: "The agent’s words. They carry no authority." },
      { name: "Decided and sent, once", under: "One permission, for exactly this." },
      { name: "Found in the ERP", under: "Our own read, on a separate account." },
    ],
    rows: [
      { name: "Order", cells: [{ words: "“the seals order”" }, { words: "•• 8817" }, { words: "•• 8817" }] },
      { name: "Plant", cells: [{ words: "“move it to 3”" }, { words: "From 0002 to 0003" }, { words: "Still 0002", tone: "red" }] },
      { name: "Date", cells: [{ words: "“same date”" }, { words: "8 January, unchanged" }, { words: "8 January" }] },
      { name: "When", cells: [{ words: "" }, { words: "Sent 13:58:07" }, { words: "Read 13:58:09 and 14:00:09" }] },
    ],
    gaps: [],
    steps: [
      { time: "13:55:20", name: "Request", what: "Taken in as data. It grants nothing.", by: "Planning agent", kind: "checked" },
      { time: "13:55:20", name: "Understanding", what: "A registered agent, for Sade Bakare. One order matches, •• 8817.", by: "Decurrent", kind: "checked" },
      { time: "13:55:21", name: "Evidence", what: "The order is open, and Plant 0003 has room. Read just now.", by: "Decurrent", kind: "checked" },
      { time: "13:55:21", name: "Decision", what: "Hold for a person. The planner has to agree.", by: "Policy, planning 4", kind: "checked" },
      { time: "13:58:05", name: "Approval", what: "Sade saw the order and both plants, and said yes.", by: "Sade Bakare", kind: "checked" },
      { time: "13:58:06", name: "Grant", what: "One permission. Works once, runs out in two minutes.", by: "Decurrent", kind: "checked" },
      { time: "13:58:07", name: "Action", what: "Written down first, then sent once. The ERP answered “OK”.", by: "Decurrent", kind: "sent" },
      { time: "14:00:09", name: "Outcome", what: "Two reads, two minutes apart. The plant never changed.", by: "Decurrent", kind: "read" },
      { time: "14:00:10", name: "Proof", what: "A signed receipt, saying that it did not happen.", by: "Decurrent", kind: "read" },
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
    id: "ACT-409",
    title: "Remove 214 user accounts",
    summary: "One request for 214 people. Asked for by the IT service agent, for itself.",
    state: "refused",
    beside: "Decided in under a second. No account was touched.",
    outcome: "REFUSE",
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
      { time: "13:47:10", name: "Understanding", what: "A registered agent. It named no person it was asking for.", by: "Decurrent", kind: "checked" },
      { time: "13:47:10", name: "Evidence", what: "214 people matched in the directory. The staff system wasn’t the source.", by: "Decurrent", kind: "checked" },
      { time: "13:47:10", name: "Decision", what: "Refused. Policy “leavers” allows one person at a time.", by: "Policy, leavers 12", kind: "refused" },
    ],
    rest: "Five stages not reached. Nobody was asked to say yes, and nothing was sent.",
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
    id: "ACT-431",
    title: "Give Priya Raman read access",
    summary: "Claims Archive. Asked for by the IT service agent, for Daniel Osei.",
    state: "waiting",
    beside: "Asked 30 seconds ago",
    outcome: "HOLD",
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
      {
        time: "14:01:10",
        name: "Understanding",
        what: "A registered agent, for Daniel Osei. “Priya on my team” is one person, •• 0937.",
        by: "Decurrent",
        kind: "checked",
      },
      { time: "14:01:11", name: "Evidence", what: "Priya has no access today, and Ruth Adeyemi owns the archive.", by: "Decurrent", kind: "checked" },
      { time: "14:01:11", name: "Decision", what: "Access to this system needs its owner’s yes.", by: "Policy, access 31", kind: "checked" },
      { time: "Now", name: "Approval", what: "Waiting for Ruth Adeyemi. Told at 14:01:12.", by: "Ruth Adeyemi", kind: "unsettled" },
    ],
    rest: "Four stages not reached. If nobody answers, nothing changes.",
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
  inprogress: {
    id: "ACT-433",
    title: "End a contractor’s building access",
    summary: "Person •• 3308, contract ended 30 November. Asked for by the IT service agent, for Daniel Osei.",
    state: "in-progress",
    beside: "Started 2 seconds ago",
    outcome: "EXECUTE",
    buttons: [],
    columns: [
      { name: "Asked for", under: "The agent’s words. They carry no authority." },
      { name: "Decided", under: "One permission, for exactly this." },
      { name: "Found in the directory", under: "Our own read, on a separate account." },
    ],
    rows: [
      { name: "Person", cells: [{ words: "“the contractor who finished”" }, { words: "One person, •• 3308" }, { words: "" }] },
      { name: "Change", cells: [{ words: "“end the building pass”" }, { words: "End access to all three plants" }, { words: "" }] },
      { name: "When", cells: [{ words: "“today”" }, { words: "Being sent now" }, { words: "" }] },
    ],
    gaps: [{ column: 2, tone: "neutral", title: "Not read yet", text: "We read the directory as soon as it answers, or after 30 seconds if it doesn’t." }],
    steps: [
      { time: "14:01:38", name: "Request", what: "Taken in as data. It grants nothing.", by: "IT service agent", kind: "checked" },
      { time: "14:01:38", name: "Understanding", what: "A registered agent, for Daniel Osei. One person matches, •• 3308.", by: "Decurrent", kind: "checked" },
      { time: "14:01:39", name: "Evidence", what: "The staff system says the contract ended on 30 November.", by: "Decurrent", kind: "checked" },
      { time: "14:01:39", name: "Decision", what: "Allowed. A confirmed leaver doesn’t need another yes.", by: "Policy, leavers 12", kind: "checked" },
      { time: "", name: "Approval", what: "Not needed for this one.", by: "Policy, leavers 12", kind: "checked" },
      { time: "14:01:40", name: "Grant", what: "One permission. Works once, runs out in two minutes.", by: "Decurrent", kind: "checked" },
      { time: "Now", name: "Action", what: "Written down, and being sent once.", by: "Decurrent", kind: "sent" },
    ],
    rest: "Outcome and proof not reached yet. This page moves on by itself.",
    groups: [
      {
        title: "What allowed it",
        rows: [
          { key: "Policy", text: "Leavers, version 12", to: "console-policy" },
          { key: "Mode", text: "GOVERNED, for this action" },
          { key: "Agent", text: "IT service agent", to: "console-agents" },
        ],
      },
    ],
  },
  handedoff: {
    id: "ACT-399",
    title: "Change a supplier’s address",
    summary: "A new office for “Norde”. Asked for by the procurement agent, for Tomas Lindqvist.",
    state: "handed-off",
    beside: "The agent was told that a person has it now",
    outcome: "HANDOFF",
    buttons: [{ label: "Open the handoff", kind: "primary", to: "console-handoff" }],
    columns: [
      { name: "Asked for", under: "The agent’s words. They carry no authority." },
      { name: "Decided", under: "Nothing was authorised." },
      { name: "Found in the ERP", under: "Nothing was sent, so there’s nothing to read." },
    ],
    rows: [
      { name: "Supplier", cells: [{ words: "“Norde”" }, { words: "" }, { words: "" }] },
      { name: "Address", cells: [{ words: "“the new office in Aarhus”" }, { words: "" }, { words: "" }] },
      { name: "Source", cells: [{ words: "An email the agent was given" }, { words: "" }, { words: "" }] },
    ],
    gaps: [
      { column: 1, tone: "neutral", title: "Handed to a person", text: "The supplier couldn’t be settled to one exact record from what was asked." },
      { column: 2, tone: "neutral", title: "Not sent", text: "Nothing changed in the ERP." },
    ],
    steps: [
      { time: "13:19:40", name: "Request", what: "Taken in as data. It grants nothing.", by: "Procurement agent", kind: "checked" },
      { time: "13:19:40", name: "Understanding", what: "A registered agent, for Tomas Lindqvist. The supplier isn’t certain.", by: "Decurrent", kind: "checked" },
      { time: "13:19:41", name: "Evidence", what: "The email doesn’t say which record it means, and Tomas can’t change addresses.", by: "Decurrent", kind: "checked" },
      { time: "13:19:41", name: "Decision", what: "Hand off to the person who looks after supplier records.", by: "Policy, suppliers 5", kind: "unsettled" },
      { time: "13:19:41", name: "Outcome", what: "Handed to Henrik Vale, with everything we know.", by: "Decurrent", kind: "read" },
      { time: "13:19:42", name: "Proof", what: "A signed note that it was handed off and nothing was sent.", by: "Decurrent", kind: "read" },
    ],
    rest: "Approval, grant and action don’t apply. Decurrent sent nothing.",
    groups: [
      {
        title: "Who has it",
        rows: [
          { key: "Person", text: "Henrik Vale", under: "Supplier records", strong: true },
          { key: "Told", text: "13:19:42" },
          { key: "Opened", text: "Not yet" },
        ],
        link: { text: "Open the handoff", to: "console-handoff" },
      },
    ],
  },
  expired: {
    id: "ACT-388",
    title: "Move order •• 8790 to Plant 1",
    summary: "600 seals, due 6 January. Asked for by the planning agent, for Sade Bakare.",
    state: "expired",
    beside: "The agent was told that nobody answered",
    buttons: [{ label: "See others like it", kind: "secondary", to: "console-actions" }],
    columns: [
      { name: "Asked for", under: "The agent’s words. They carry no authority." },
      { name: "Decided", under: "What would have been sent after a yes." },
      { name: "Found in the ERP", under: "Nothing was sent, so there’s nothing to read." },
    ],
    rows: [
      { name: "Order", cells: [{ words: "“the other seals order”" }, { words: "•• 8790" }, { words: "" }] },
      { name: "Plant", cells: [{ words: "“move it to 1”" }, { words: "From 0003 to 0001" }, { words: "" }] },
      { name: "Date", cells: [{ words: "“same date”" }, { words: "6 January, unchanged" }, { words: "" }] },
    ],
    gaps: [{ column: 2, tone: "neutral", title: "Not sent", text: "Nobody answered in time, so the request ended by itself." }],
    steps: [
      { time: "12:40:55", name: "Request", what: "Taken in as data. It grants nothing.", by: "Planning agent", kind: "checked" },
      { time: "12:40:55", name: "Understanding", what: "A registered agent, for Sade Bakare. One order matches, •• 8790.", by: "Decurrent", kind: "checked" },
      { time: "12:40:56", name: "Evidence", what: "The order was open, and Plant 0001 had room.", by: "Decurrent", kind: "checked" },
      { time: "12:40:56", name: "Decision", what: "Hold for a person. The planner has to agree.", by: "Policy, planning 4", kind: "checked" },
      { time: "13:40:56", name: "Approval", what: "Nobody answered before the request ran out.", by: "Sade Bakare", kind: "unsettled" },
      { time: "13:40:56", name: "Outcome", what: "Expired. Nothing was sent.", by: "Decurrent", kind: "read" },
      { time: "13:40:57", name: "Proof", what: "A signed note that it expired and nothing was sent.", by: "Decurrent", kind: "read" },
    ],
    rest: "Grant and action don’t apply. A late yes no longer counts. The agent has to ask again.",
    groups: [
      {
        title: "Who was asked",
        rows: [
          { key: "Person", text: "Sade Bakare", under: "Planner", strong: true },
          { key: "Told", text: "12:40:57" },
          { key: "Ran out", text: "13:40:56" },
        ],
      },
      { title: "What allowed it", rows: [{ key: "Policy", text: "Planning, version 4", to: "console-policy" }] },
    ],
  },
  answered: {
    id: "ACT-425",
    title: "When is order •• 8817 due?",
    summary: "A question, not a change. Asked by the planning agent, for Sade Bakare.",
    state: "answered",
    beside: "Answered in one second",
    buttons: [],
    columns: [
      { name: "Asked for", under: "The agent’s words. They carry no authority." },
      { name: "Answered with", under: "Only what Sade may see." },
      { name: "Found in the ERP", under: "Our own read, on a separate account." },
    ],
    rows: [
      { name: "Order", cells: [{ words: "“the seals order”" }, { words: "•• 8817" }, { words: "•• 8817" }] },
      { name: "Due", cells: [{ words: "“when is it due?”" }, { words: "8 January" }, { words: "8 January" }] },
      { name: "Change", cells: [{ words: "None" }, { words: "None" }, { words: "Nothing to change" }] },
    ],
    gaps: [],
    steps: [
      { time: "13:36:12", name: "Request", what: "Taken in as data. It grants nothing.", by: "Planning agent", kind: "checked" },
      { time: "13:36:12", name: "Understanding", what: "A question about one order, •• 8817, for Sade Bakare.", by: "Decurrent", kind: "checked" },
      { time: "13:36:13", name: "Evidence", what: "Read from the ERP just now. Due 8 January.", by: "Decurrent", kind: "checked" },
      { time: "13:36:13", name: "Decision", what: "Allowed. Sade may read this order.", by: "Policy, planning 4", kind: "checked" },
      { time: "13:36:13", name: "Outcome", what: "Answered. Nothing in the ERP was changed.", by: "Decurrent", kind: "read" },
      { time: "13:36:14", name: "Proof", what: "A signed note of what was read and who saw it.", by: "Decurrent", kind: "read" },
    ],
    rest: "Approval, grant and action don’t apply. A question changes nothing.",
    groups: [
      {
        title: "What the agent was told",
        rows: [
          { key: "Answer", text: "8 January" },
          { key: "Not told", text: "Anything else on the order" },
        ],
      },
      {
        title: "What allowed it",
        rows: [
          { key: "Policy", text: "Planning, version 4", to: "console-policy" },
          { key: "Mode", text: "READ, for this question" },
        ],
      },
    ],
  },
  shadow: {
    id: "ACT-402",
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
      { time: "13:20:41", name: "Understanding", what: "A registered agent, working for the planning desk. One slot matches.", by: "Decurrent", kind: "checked" },
      { time: "13:20:41", name: "Evidence", what: "The slot is booked, and the truck hasn’t left.", by: "Decurrent", kind: "checked" },
      { time: "13:20:41", name: "Decision", what: "Would have needed a yes from the dock lead.", by: "Policy, planning 4", kind: "checked" },
    ],
    rest: "Five stages not run. SHADOW never sends.",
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
  "ACT-418": "unknown",
  "ACT-427": "didnot",
  "ACT-409": "refused",
  "ACT-431": "waiting",
  "ACT-433": "inprogress",
  "ACT-399": "handedoff",
  "ACT-388": "expired",
  "ACT-425": "answered",
  "ACT-402": "shadow",
};
