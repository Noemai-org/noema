// Package binding maps a capability to its connector operation from the pack's descriptor, and revalidates through the descriptor's declared reads (EXE-16; REQ-EXE-011; INV-14, INV-17,
// INV-03). It names no capability, parameter or status: everything it knows arrives as data from the pack. Its Descriptor type is the package's own input; it is filled from
// capability-descriptor v3 (`adapter_binding`, declared comparisons) when that contract lands, and carries only what REQ-EXE-011 names: the operation, the parameters the input schema allows,
// and each read with its comparison.
package binding
