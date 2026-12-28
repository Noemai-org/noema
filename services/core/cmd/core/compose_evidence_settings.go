package main

// The settings of the Evidence adapter's pack-facing half (A1000): the intent slot that holds the transaction, the resource kind its reference must have, and the four source roles.
// All are required together, with no default in code (AGENT-16), and opaque: the core checks a shape and nothing else (INV-14).

import (
	"fmt"
	"regexp"
)

const (
	EnvEvidenceTransactionSlot   = "NOEMA_EVIDENCE_TRANSACTION_SLOT"
	EnvEvidenceResourceKind      = "NOEMA_EVIDENCE_RESOURCE_KIND"
	EnvEvidenceSourcePrimary     = "NOEMA_EVIDENCE_SOURCE_PRIMARY"
	EnvEvidenceSourceSwitch      = "NOEMA_EVIDENCE_SOURCE_SWITCH"
	EnvEvidenceSourceDestination = "NOEMA_EVIDENCE_SOURCE_DESTINATION"
	// A1250: the finality item is read from the destination's answer.
	EnvEvidenceSourceFinality = "NOEMA_EVIDENCE_SOURCE_FINALITY"
)

// evidenceAdapterSettings is what the settings say.
type evidenceAdapterSettings struct {
	TransactionSlot, ResourceKind                  string
	PrimarySource, SwitchSource, DestinationSource string
	FinalitySource                                 string
}

// buildEvidenceAdapterSettings reads the five settings. With none it returns nothing (not configured: /readyz names "evidence"). With some but not all it returns the names of the
// missing ones. A present setting of a wrong shape is an error that names it.
func buildEvidenceAdapterSettings(getenv func(string) string) (*evidenceAdapterSettings, []string, error) {
	names := []string{EnvEvidenceTransactionSlot, EnvEvidenceResourceKind, EnvEvidenceSourcePrimary, EnvEvidenceSourceSwitch, EnvEvidenceSourceDestination,
		EnvEvidenceSourceFinality}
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
	}
	for _, sh := range shapes {
		if !sh.re.MatchString(getenv(sh.name)) {
			return nil, nil, fmt.Errorf("cmd/core: %s is not of the shape the Evidence adapter accepts", sh.name)
		}
	}
	return &evidenceAdapterSettings{
		FinalitySource:  getenv(EnvEvidenceSourceFinality),
		TransactionSlot: getenv(EnvEvidenceTransactionSlot), ResourceKind: getenv(EnvEvidenceResourceKind),
		PrimarySource: getenv(EnvEvidenceSourcePrimary), SwitchSource: getenv(EnvEvidenceSourceSwitch), DestinationSource: getenv(EnvEvidenceSourceDestination),
	}, nil, nil
}

// The shapes the read adapter itself accepts (readseal, portread): nothing here says what a slot, a kind or a source is called.
var (
	evidenceSlotRe   = regexp.MustCompile(`^[a-z][a-z0-9_]{0,63}$`)
	evidenceKindRe   = regexp.MustCompile(`^[a-z][a-z0-9]*\.[a-z][a-z0-9_]*$`)
	evidenceSourceRe = regexp.MustCompile(`^[a-z][a-z0-9]*(\.[a-z][a-z0-9_]*)+$`)
)
