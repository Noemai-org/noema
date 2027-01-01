// Package adapters holds the enterprise adapters, one per registered capability or read surface; the only code that talks to an enterprise system. In the POC the target is the synthetic Tushe environment (SoT §14, §35).
//
// May import: platform/*, internal/contracts. It is imported only by execution and evidence.
//
// Must never: import trust, outcome or record, call a model or provider, exist for a PROHIBITED capability (BD-08), or infer a Tushe behaviour that has not been shown.
//
// This directory holds no connector code of its own: a connector is a package under adapters/<target>/ (A1052). The core's generic ports are in package ports.
//
// Built: the reads of the stand-in (synthetic_tushe) and the governed writes, through native connectors (see README.md).
package adapters
