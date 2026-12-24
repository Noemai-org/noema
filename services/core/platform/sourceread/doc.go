// Package sourceread holds the generic evidence port (EVD-07 slice 1; A1766, A1800; design note in status/EVD-07.md, noema#1606; REQ-CTX-001, REQ-CTX-002, REQ-CTX-004, REQ-CTX-008; INV-12, INV-14, INV-19,
// AGENT-04, AGENT-09). Every evidence read is one Request to one Target about one subject; one Answer carries one or more Observations that share one Provenance (A1250). Versions is a
// separate, optional capability (A1425). The port names no industry, no source, no case, no complaint, no escalation and no route (A1399, A1425): it reads records about a subject.
// Connectors under adapters implement it; evidence imports only it (A1108, NEU-03).
//
// May import: the standard library only. Must never: read a pack, name a source or a field, decide a status (evidence/layer does), or act on RetryAfter.
package sourceread
