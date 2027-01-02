// The example company every screen shows. One set of people, agents, systems and records, so a name,
// a number or a time is the same wherever it appears. Import from here. Never retype one in a screen.

export const COMPANY = { name: "Halden Group" } as const;

/** "Now" on the console is 14:02 on Tuesday 12 January 2027, in UTC. */
export const NOW = { day: "Tuesday 12 January 2027", clock: "14:02", zone: "UTC" } as const;

export const PEOPLE = {
  amara: { name: "Amara Oyelaran", role: "Operator, Approver. Signed in to the console" },
  ines: { name: "Ines Duarte", role: "The fulfilment agent acts for them" },
  tomas: { name: "Tomas Lindqvist", role: "Buyer. The procurement agent acts for them" },
  ruth: { name: "Ruth Adeyemi", role: "Handles claims. The claims agent acts for them" },
  kofi: { name: "Kofi Mensah", role: "Owns contracts" },
  priya: { name: "Priya Raman", role: "Uses Pocket Assistant" },
  sade: { name: "Sade Bakare", role: "Planner" },
  marta: { name: "Marta Wilk", role: "IT platform. Owns the IT service agent" },
  henrik: { name: "Henrik Vale", role: "Looks after supplier records" },
} as const;

/** A mode belongs to one operation in one system, never to an agent. */
export const AGENTS = ["Fulfilment agent", "Procurement agent", "Claims agent", "IT service agent", "Contracts agent", "Pocket Assistant"] as const;

export const SYSTEMS = ["ERP", "Warehouse", "Claims system", "Identity directory", "Contracts", "Health records"] as const;

/**
 * The example that runs through the console, the principal’s page, the sandbox, the receipt and the docs: releasing one held shipment.
 * These are the only numbers and times for it. All times are in UTC.
 */
export const RELEASE = {
  invocation: "inv_7KwQ2mXc",
  proposal: "prp_7KwQ2mXc",
  receipt: "rcp_7KwQ2mXc",
  operation: "shipment.hold.release",
  shipment: "SH-2207",
  to: "Dock 4, Rotterdam",
  pallets: "48 of 480",
  policy: "Policy 41, shipments",
  /** In the order they happened. */
  times: { asked: "09:41:08", decided: "09:41:10", saidYes: "09:41:52", granted: "09:41:53", sent: "09:41:54", readBack: "09:42:24", receipt: "09:42:25" },
} as const;

/** What the menu counts: what waits for a person. */
export const COUNTS = { approvals: 4, held: 13, handoffs: 2 } as const;
