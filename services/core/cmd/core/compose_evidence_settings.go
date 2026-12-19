package main

// The settings of the Evidence adapter's pack-facing half (A1000): the intent slot that holds the transaction, the resource kind its reference must have, and the three source roles.
// All are required together, with no default in code (AGENT-16), and opaque: the core checks a shape and nothing else (INV-14).

import (
	"fmt"
	"regexp"
	"strconv"
)

const (
	EnvEvidenceTransactionSlot   = "NOEMA_EVIDENCE_TRANSACTION_SLOT"
	EnvEvidenceResourceKind      = "NOEMA_EVIDENCE_RESOURCE_KIND"
	EnvEvidenceSourcePrimary     = "NOEMA_EVIDENCE_SOURCE_PRIMARY"
	EnvEvidenceSourceSwitch      = "NOEMA_EVIDENCE_SOURCE_SWITCH"
	EnvEvidenceSourceDestination = "NOEMA_EVIDENCE_SOURCE_DESTINATION"
	// A1250: the finality item is read from the destination's answer; the case lists are read through the case read port. The size limit of one list has no default (A1252).
	EnvEvidenceSourceFinality  = "NOEMA_EVIDENCE_SOURCE_FINALITY"
	EnvEvidenceSourceCase      = "NOEMA_EVIDENCE_SOURCE_CASE"
	EnvEvidenceSourceComplaint = "NOEMA_EVIDENCE_SOURCE_COMPLAINT"
	EnvEvidenceCaseKind        = "NOEMA_EVIDENCE_CASE_KIND"
	EnvEvidenceComplaintKind   = "NOEMA_EVIDENCE_COMPLAINT_KIND"
	EnvEvidenceMaxListBytes    = "NOEMA_EVIDENCE_MAX_LIST_BYTES"
	// CAP-01, A1580: the pack's read capability whose circuit guards each of the three roles' reads. Optional, all three together: the pack does not say which read capability reads a
	// source, so the deployment names it, as it names the source. None given, the reads consult no circuit; a timeout or an outage is still UNAVAILABLE or UNKNOWN evidence.
	EnvEvidenceReadCapabilityPrimary     = "NOEMA_EVIDENCE_READ_CAPABILITY_PRIMARY"
	EnvEvidenceReadCapabilitySwitch      = "NOEMA_EVIDENCE_READ_CAPABILITY_SWITCH"
	EnvEvidenceReadCapabilityDestination = "NOEMA_EVIDENCE_READ_CAPABILITY_DESTINATION"
)

// evidenceAdapterSettings is what the settings say.
type evidenceAdapterSettings struct {
	TransactionSlot, ResourceKind                  string
	PrimarySource, SwitchSource, DestinationSource string
	FinalitySource, CaseSource, ComplaintSource    string
	CaseKind, ComplaintKind                        string
	MaxListBytes                                   int
	// PrimaryRead, SwitchRead and DestinationRead are the read capabilities of the three roles' circuits; all empty when none is given.
	PrimaryRead, SwitchRead, DestinationRead string
}

// buildEvidenceAdapterSettings reads the five settings. With none it returns nothing (not configured: /readyz names "evidence"). With some but not all it returns the names of the
// missing ones. A present setting of a wrong shape is an error that names it.
func buildEvidenceAdapterSettings(getenv func(string) string) (*evidenceAdapterSettings, []string, error) {
	names := []string{EnvEvidenceTransactionSlot, EnvEvidenceResourceKind, EnvEvidenceSourcePrimary, EnvEvidenceSourceSwitch, EnvEvidenceSourceDestination,
		EnvEvidenceSourceFinality, EnvEvidenceSourceCase, EnvEvidenceSourceComplaint, EnvEvidenceCaseKind, EnvEvidenceComplaintKind, EnvEvidenceMaxListBytes}
	var given, gaps []string
	for _, n := range names {
		if getenv(n) == "" {
			gaps = append(gaps, n)
		} else {
			given = append(given, n)
		}
	}
	if len(given) == 0 {
		return nil, nil, nil
	}
	if len(gaps) > 0 {
		return nil, gaps, nil
	}
	shapes := []struct {
		name string
		re   *regexp.Regexp
	}{
		{EnvEvidenceTransactionSlot, evidenceSlotRe},
		{EnvEvidenceResourceKind, evidenceKindRe},
		{EnvEvidenceSourcePrimary, evidenceSourceRe},
		{EnvEvidenceSourceSwitch, evidenceSourceRe},
		{EnvEvidenceSourceDestination, evidenceSourceRe},
		{EnvEvidenceSourceFinality, evidenceSourceRe},
		{EnvEvidenceSourceCase, evidenceSourceRe},
		{EnvEvidenceSourceComplaint, evidenceSourceRe},
		{EnvEvidenceCaseKind, evidenceKindRe},
		{EnvEvidenceComplaintKind, evidenceKindRe},
		{EnvEvidenceMaxListBytes, evidenceBytesRe},
	}
	for _, sh := range shapes {
		if !sh.re.MatchString(getenv(sh.name)) {
			return nil, nil, fmt.Errorf("cmd/core: %s is not of the shape the Evidence adapter accepts", sh.name)
		}
	}
	maxBytes, err := strconv.Atoi(getenv(EnvEvidenceMaxListBytes))
	if err != nil || maxBytes < 1 {
		return nil, nil, fmt.Errorf("cmd/core: %s is not of the shape the Evidence adapter accepts", EnvEvidenceMaxListBytes)
	}
	reads := []string{EnvEvidenceReadCapabilityPrimary, EnvEvidenceReadCapabilitySwitch, EnvEvidenceReadCapabilityDestination}
	var readGaps []string
	for _, n := range reads {
		switch v := getenv(n); {
		case v == "":
			readGaps = append(readGaps, n)
		case !evidenceSourceRe.MatchString(v):
			return nil, nil, fmt.Errorf("cmd/core: %s is not of the shape the Evidence adapter accepts", n)
		}
	}
	if len(readGaps) > 0 && len(readGaps) < len(reads) { // some but not all: name the missing ones
		return nil, readGaps, nil
	}
	return &evidenceAdapterSettings{
		PrimaryRead: getenv(EnvEvidenceReadCapabilityPrimary), SwitchRead: getenv(EnvEvidenceReadCapabilitySwitch), DestinationRead: getenv(EnvEvidenceReadCapabilityDestination),
		FinalitySource: getenv(EnvEvidenceSourceFinality), CaseSource: getenv(EnvEvidenceSourceCase), ComplaintSource: getenv(EnvEvidenceSourceComplaint),
		CaseKind: getenv(EnvEvidenceCaseKind), ComplaintKind: getenv(EnvEvidenceComplaintKind), MaxListBytes: maxBytes,
		TransactionSlot: getenv(EnvEvidenceTransactionSlot), ResourceKind: getenv(EnvEvidenceResourceKind),
		PrimarySource: getenv(EnvEvidenceSourcePrimary), SwitchSource: getenv(EnvEvidenceSourceSwitch), DestinationSource: getenv(EnvEvidenceSourceDestination),
	}, nil, nil
}

// The shapes the read adapter itself accepts (readseal, portread): nothing here says what a slot, a kind or a source is called.
var (
	evidenceSlotRe   = regexp.MustCompile(`^[a-z][a-z0-9_]{0,63}$`)
	evidenceKindRe   = regexp.MustCompile(`^[a-z][a-z0-9]*\.[a-z][a-z0-9_]*$`)
	evidenceBytesRe  = regexp.MustCompile(`^[0-9]{1,9}$`)
	evidenceSourceRe = regexp.MustCompile(`^[a-z][a-z0-9]*(\.[a-z][a-z0-9_]*)+$`)
)
