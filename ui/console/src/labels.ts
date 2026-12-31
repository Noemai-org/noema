// UI-08, the control on a held action (REQ-UI-003; AGENTS.md section 7 "plain-language status text, never internal codes"; the Steward's O9 of docs#485; A2381): the one place the console's words for the five states
// of an action's execution and for the four controls on a held action are kept. The backend sends a code; the page shows these words and never the code. No word here is a customer-service word (the
// Steward's vocabulary rule), and test/console-held.test.mjs holds every code to a word, every word to plain text, and the five to be different.

export const EXECUTION_STATE_WORDS = {
  NOT_COMMITTED: "Not committed yet",
  NOT_SENT: "Not sent",
  SENT_RESULT_UNKNOWN: "Sent, result not known",
  VERIFIED_HAPPENED: "Verified: it happened",
  VERIFIED_DID_NOT_HAPPEN: "Verified: it did not happen",
} as const;

/** One sentence for each state: what it means for the action, in the words of the Steward's record (O9). */
export const EXECUTION_STATE_HELP = {
  NOT_COMMITTED: "Decurrent has not yet recorded a decision for this action. Nothing is authorised and nothing is sent.",
  NOT_SENT: "The decision is recorded and permission exists, but nothing has gone to the target system. It can still be stopped.",
  SENT_RESULT_UNKNOWN: "The change may have reached the target system and Decurrent cannot yet say what happened. It is never sent again blind.",
  VERIFIED_HAPPENED: "Decurrent read the target system itself and found the intended change there.",
  VERIFIED_DID_NOT_HAPPEN: "Decurrent read the target system itself and found the change absent. Only now can a new permission be considered.",
} as const;

export const CONTROL_WORDS = { OVERRIDE: "Override", REFUSE: "Refuse", RECHECK: "Re-check now", RECORD_OUTCOME: "Record outcome" } as const;

/** What a control does, said in the popup before the person decides. The backend decides whether it is allowed; these say only what it is. */
export const CONTROL_HELP = {
  OVERRIDE: "An override records your approval of this exact action and asks Decurrent to decide it again from the current facts. It sends nothing by itself.",
  REFUSE: "Refusing stops this action. It will not be sent.",
  RECHECK: "Re-checking asks Decurrent to read the target system again. It is read-only and changes nothing.",
  RECORD_OUTCOME: "Record what you saw at the target system. Your note is kept as evidence from you; it is not a check by Decurrent.",
} as const;

export const OBSERVED_WORDS = { HAPPENED: "It happened", DID_NOT_HAPPEN: "It did not happen" } as const;

/** What the popup says about the sign-in that makes the decision the person's own (A2305). The backend decides how strong it is; these say only that one follows. */
export const SIGN_IN_WORDS = {
  FRESH: "To confirm that it is you, you will be asked to sign in again for this decision, then brought back here.",
  READ: "You will be asked to sign in, then brought back here. Re-checking changes nothing.",
  GOING: "Going to your sign-in. You will come back to this action.",
} as const;

/** Every other word of the held-action screen, by key (the copy file of this screen): held-view.ts holds no sentence of its own, so a re-skin changes no behaviour. */
export const HELD_WORDS = {
  UNAVAILABLE: "This is unavailable right now. Nothing was decided. Try again.",
  SESSION_ENDED: "Your session has ended. Sign in again to continue. Nothing was decided.",
  HEADING: "This action",
  WHY_HELD_LEAD: "Why it is held: ",
  SAY_WHAT_YOU_SAW: "Say what you saw.",
  ACTION: "Action",
  TARGET: "Target",
  NO_TARGET: "No target",
  STATE: "State",
  WHY_HELD: "Why it is held",
  NOT_HELD: "Not held",
  EVIDENCE: "Evidence",
  NONE: "None",
  WHAT_YOU_SAW: "What you saw",
  YOUR_REASON: "Your reason",
  WORKING: "Working…",
  CLOSE: "Close",
  CANCEL: "Cancel",
  GONE: "This action is not held now. Nothing was decided.",
  HOLD_UNREADABLE: "The hold on this action could not be read.",
} as const;
