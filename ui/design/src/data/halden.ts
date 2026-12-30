// The made-up company every screen shows. One set of people, agents, systems and records, so a name,
// a number or a time is the same wherever it appears. Import from here. Never retype one in a screen.

export const COMPANY = { name: "Halden Group", environment: "Sandbox, made-up data", city: "Lagos" } as const;

/** "Now" on the console is 14:01:40 on Tuesday 29 December 2026, in Lagos. */
export const NOW = { day: "Tuesday 29 December", clock: "14:01", exact: "14:01:40" } as const;

export const PEOPLE = {
  amara: { name: "Amara Oyelaran", role: "Signed in to the console. Security reviewer" },
  tomas: { name: "Tomas Lindqvist", role: "Buyer, Plant 2" },
  sade: { name: "Sade Bakare", role: "Planner" },
  daniel: { name: "Daniel Osei", role: "Asked for Priya’s access" },
  ruth: { name: "Ruth Adeyemi", role: "Owns the Claims Archive" },
  priya: { name: "Priya Raman", role: "Would get read access, •• 0937" },
  marta: { name: "Marta Wilk", role: "IT platform. Owns the IT service agent" },
  kofi: { name: "Kofi Mensah", role: "Owns the procurement agent until Friday 1 January" },
  ines: { name: "Ines Duarte", role: "Risk owner. Backup for the procurement and planning agents" },
  henrik: { name: "Henrik Vale", role: "People team. Backup for the IT service agent" },
  bisi: { name: "Bisi Adekunle", role: "Uses Pocket Assistant" },
} as const;

export const AGENTS = {
  procurement: { name: "Procurement agent", by: "Made by Tallow Works", version: "4.2", mode: "ASSISTED", owner: PEOPLE.kofi.name },
  it: { name: "IT service agent", by: "Built by Halden IT", mode: "GOVERNED", owner: PEOPLE.marta.name },
  planning: { name: "Planning agent", by: "Built by Halden Planning", mode: "ASSISTED", owner: PEOPLE.sade.name },
  pocket: { name: "Pocket Assistant", by: "Made by Fenn Labs", mode: "ASSISTED", owner: "212 people" },
  night: { name: "Night clerk", by: "Built by Halden IT", mode: "OFF", owner: "Nobody" },
} as const;

export const SYSTEMS = {
  erp: { name: "ERP", holds: "Orders, suppliers, stock" },
  directory: { name: "Identity directory", holds: "People and their access" },
  maintenance: { name: "Maintenance system", holds: "Equipment and safety checks" },
} as const;

export const SUPPLIERS = {
  valve: { name: "Norde Valve", number: "•• 2210", place: "Havnegade 4, Odense" },
  lager: { name: "Norde Lager", number: "•• 7704", place: "Industrivej 88, Kolding" },
} as const;

/**
 * The valves order. It runs through the sandbox, Tomas’s page, the console, the receipt, the docs and a support case.
 * These are the only numbers and times for it.
 */
export const VALVES_ORDER = {
  action: "ACT-20418",
  proposal: "prop_7K2M",
  receipt: "7F2C 0941",
  order: "4500 8842",
  supportCase: "CASE-0118",
  quantity: "1,200",
  part: "88-204",
  item: "DN50 valve",
  plant: "Plant 0002, Halden North",
  supplier: SUPPLIERS.valve,
  policy: "Plant spares, version 9",
  /** Wall-clock times in Lagos, in the order they happened. */
  times: {
    asked: "13:47:02",
    decided: "13:47:03",
    signedInAgain: "13:51:30",
    saidYes: "13:51:44",
    granted: "13:51:45",
    sent: "13:51:46",
    markedUnknown: "13:52:16",
    firstRead: "13:57:16",
    posted: "13:58:40",
    secondRead: "14:02:16",
    receipt: "14:02:17",
  },
} as const;

/** What the menu counts. */
export const COUNTS = { needsAPerson: 4, waitingForAYes: 2, unresolved: 2 } as const;
