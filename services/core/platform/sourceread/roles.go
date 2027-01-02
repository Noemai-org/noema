package sourceread

// SourceRole says what a value a source returns is, in neutral words (A1108; INV-14, AGENT-04). A pack's `candidate_features` row names the role that fills it (`source_role`), so a reader
// maps a source's values to the pack's fields without knowing any field's name. The list is closed: `pack.v3` holds the same one, and a pack that names another role is refused.
type SourceRole string

// Every source role.
const (
	RoleQuantityMinor   SourceRole = "QUANTITY_MINOR"         // the record's magnitude, an integer in minor units
	RoleUnit            SourceRole = "UNIT"                   // the unit that magnitude is in
	RoleOccurredAt      SourceRole = "OCCURRED_AT"            // when it happened, RFC 3339
	RoleDirection       SourceRole = "DIRECTION"              // which way it went
	RolePartyName       SourceRole = "PARTY_NAME"             // the other party, as text
	RolePartyKnown      SourceRole = "PARTY_KNOWN"            // whether the principal has dealt with that party before
	RolePartyOrdinal    SourceRole = "PARTY_ORDINAL"          // tells apart records of one party
	RoleContainerSuffix SourceRole = "CONTAINER_SUFFIX"       // the last four characters of the reference of what the record belongs to
	RolePartySuffix     SourceRole = "PARTY_CONTAINER_SUFFIX" // the last four digits of what the other party holds, where the source states them
)

// Known says whether r is one of the closed list.
func (r SourceRole) Known() bool {
	switch r {
	case RoleQuantityMinor, RoleUnit, RoleOccurredAt, RoleDirection, RolePartyName, RolePartyKnown, RolePartyOrdinal, RoleContainerSuffix, RolePartySuffix:
		return true
	}
	return false
}
