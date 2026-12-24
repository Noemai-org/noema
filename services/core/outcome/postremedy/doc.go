// Package postremedy writes Outcome's post-remedy watch and incident events (OUT-06, slice 3; A1113 Outcome row, A1115; REQ-VER-007, REQ-AUD-001, REQ-SEC-004; INV-37, INV-11, INV-12, INV-38;
// AGENT-08, AGENT-16; EC-E16, PERD 32.4).
//
// A remedy of a write whose outcome was not known is watched for a window. If the original lands late, that is a late success (A893) and Outcome opens an incident for the effect it realised. Outcome is the
// writer of three Record events, as core-outcome, with the payloads of record-event.v4 minor 4.4: POST_REMEDY_WATCH_OPENED, POST_REMEDY_WATCH_CLOSED and INCIDENT_OPENED, and of the first read of the
// original that a watch takes when it opens (A1147), a VERIFICATION_READ. Trust reads them from the
// Record and releases or keeps the exposure itself (trust/exposure). This package calls no Trust function and holds no Trust privilege; the hand-off is the Record and nothing else.
//
// Every write is one transaction on Outcome's own tenant login: the Record event is appended first, and only then does the database function that binds the table row to that event run
// (post_remedy_watch_open, incident_open, post_remedy_watch_close; migrations 0064, 0066 and 0067). If the append fails nothing else happens, and the failed transaction leaves neither an event nor a row. No file here
// inserts, updates or deletes a table: the functions are the only writers (a test reads the source).
//
// The window of a watch is pack and qualification data and has no default here (AGENT-16): a missing or zero one is a fault. Time comes only from the injected clock. An incident is opened only on a late
// success that the verified Record proves (a FOUND read written by Outcome) and is recorded in full, whether or not Trust holds a reservation (A1134). A watch that closed already is a replay and
// writes nothing. OpenIn and OpenIncident write in the caller's transaction, so the watch opens in the transaction that stores the remedy's ACHIEVED verdict (A1132).
//
// The package imports no trust, execution, adapter, provider, workflow or orchestrator package (a test).
package postremedy
