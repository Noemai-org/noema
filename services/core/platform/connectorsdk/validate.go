package connectorsdk

import (
	"regexp"
	"strings"
	"time"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
)

// The patterns of the contract (action-connector.v1 and common.v1). The generated Go types do not check them, so the SDK does.
var (
	commandRe   = regexp.MustCompile(`\A[a-z][a-z0-9_.]{1,63}\z`)
	effectRefRe = regexp.MustCompile(`\A[A-Za-z0-9_.:-]{1,128}\z`)
	codeRe      = regexp.MustCompile(`\A[A-Z][A-Z0-9_]{1,63}\z`)
	keyRe       = regexp.MustCompile(`\Aidk_v1_[0-9a-f]{64}\z`)
	tenantRe    = regexp.MustCompile(`\Aten_[0-9A-Za-z]{2,32}\z`)
	subjectRe   = regexp.MustCompile(`\A[a-z][a-z0-9]*\.[a-z][a-z0-9_]*:[A-Za-z0-9_.-]{1,64}\z`)
	stampRe     = regexp.MustCompile(`\A[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}(\.[0-9]{1,9})?Z\z`)
)

// ContractVersion is the major.minor of action-connector.v1 this SDK speaks.
const ContractVersion contracts.CommonV1SchemaVersion = "1.0"

const stampLayout = "2006-01-02T15:04:05Z"

// majorOne reports whether a schema version is one of the 1.x contract (a minor change is additive, a new major is another contract).
func majorOne(v contracts.CommonV1SchemaVersion) bool {
	major, minor, ok := strings.Cut(string(v), ".")
	return ok && major == "1" && minor != "" && strings.Trim(minor, "0123456789") == ""
}

func validEffect(e contracts.ActionConnectorV1Effect) bool {
	return commandRe.MatchString(e.Command) && effectRefRe.MatchString(e.EffectRef) && validStamp(string(e.AppliedAt))
}

func validStamp(s string) bool {
	if !stampRe.MatchString(s) {
		return false
	}
	_, err := time.Parse(time.RFC3339Nano, s)
	return err == nil
}

// stamp renders an instant as the contract's UTC timestamp.
func stamp(t time.Time) contracts.CommonV1Timestamp {
	return contracts.CommonV1Timestamp(t.UTC().Format(stampLayout))
}
