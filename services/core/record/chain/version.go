package chain

import (
	"fmt"
	"regexp"
)

// SchemaVersionV4 is the contract version the writer gives an event whose type only record-event.v4 has, when the caller names none (REC-16, A1090). A caller
// that owns a later minor (4.2 for a VERIFICATION_READ that records a find_effect answer, 4.3 for CONNECTOR_QUALIFIED) names it in Event.SchemaVersion.
const SchemaVersionV4 = "4.0"

// SchemaVersionV6 is the contract version the writer gives an event whose type only record-event.v6 has (the three Mode 2 types, BEN-39 P1d), when the caller names
// none. A caller may name a later v6 minor.
const SchemaVersionV6 = "6.0"

// v4VersionRe is the schema_version pattern of record-event.v4.json: major 4, any minor.
var v4VersionRe = regexp.MustCompile(`^4\.[0-9]+$`)

// SchemaVersionV8 is the contract version the writer gives an event whose type only record-event.v8 has (the four hold types, ING-22), when the caller names none.
const SchemaVersionV8 = "8.0"

// SchemaVersionV7 is the contract version of record-event.v7 (TRU-14, A2411, R17 of 2 Jan 2027): the v6 set with every core reason code read from enums.v7. The writer names it on the events whose
// payload may carry a code of enums.v7 that an earlier minor does not list; it is the caller's to name, since every type of v7 is also a type of an earlier major.
const SchemaVersionV7 = "7.0"

// v7VersionRe is the schema_version pattern of record-event.v7.json: major 7, any minor.
var v7VersionRe = regexp.MustCompile(`^7\.[0-9]+$`)

// v8VersionRe is the schema_version pattern of record-event.v8.json: major 8, any minor. Major 7 is written by Trust for a refusal that carries a core reason code (R17).
var v8VersionRe = regexp.MustCompile(`^8\.[0-9]+$`)

// v6VersionRe is the schema_version pattern of record-event.v6.json: major 6, any minor.
var v6VersionRe = regexp.MustCompile(`^6\.[0-9]+$`)

// typesOf returns the event types the schema version admits, and false for a version this package neither writes nor verifies. The version is the one inside
// the signed bytes (A1089): the verifier calls this with the body's version, never with the column alone. Major 5 is not written by this chain yet (A1089),
// so it is refused here, which is what keeps a v3 or v4 event from verifying as v5. Major 6 (BEN-39 P1d) is v5 plus the three Mode 2 types; it is written
// for those three types only unless a caller names it.
func typesOf(version string) (map[string]bool, bool) {
	switch {
	case version == SchemaVersion:
		return eventTypes, true
	case v4VersionRe.MatchString(version):
		return eventTypesV4, true
	case v6VersionRe.MatchString(version):
		return eventTypesV6, true
	case v7VersionRe.MatchString(version):
		return eventTypesV6, true
	case v8VersionRe.MatchString(version):
		return eventTypesV8, true
	}
	return nil, false
}

// isV6 reports whether version is a record-event.v6 version: the rules of v6 (its SecurityKinds, its principal kinds) apply to it and to no other.
func isV6(version string) bool {
	return v6VersionRe.MatchString(version) || v7VersionRe.MatchString(version) || v8VersionRe.MatchString(version)
}

// versionOf is the schema_version an event is written with: the one the caller names, or "3.0" for a type of record-event.v3 (existing hashed bytes are unchanged),
// "4.0" for a type only record-event.v4 has, or "6.0" for a type only record-event.v6 has.
func versionOf(ev Event) string {
	switch {
	case ev.SchemaVersion != "":
		return ev.SchemaVersion
	case eventTypes[ev.EventType]:
		return SchemaVersion
	case eventTypesV4[ev.EventType]:
		return SchemaVersionV4
	case eventTypesV6[ev.EventType]:
		return SchemaVersionV6
	case eventTypesV8[ev.EventType]:
		return SchemaVersionV8
	}
	return SchemaVersionV4
}

// checkVersion refuses an event whose version is not "3.0", a v4 minor or a v6 minor, whose type the version does not admit, whose SECURITY_EVENT kind or
// GRANT_VOIDED reason the version does not list, or whose actor is not a principal of the version.
func checkVersion(ev Event) error {
	v := versionOf(ev)
	types, ok := typesOf(v)
	if !ok {
		return fmt.Errorf("%sschema_version %q is neither %s nor a record-event.v4 or v6 minor", errPrefix, v, SchemaVersion)
	}
	if !types[ev.EventType] {
		return fmt.Errorf("%sevent_type %q is not a Record event type of schema_version %s", errPrefix, ev.EventType, v)
	}
	if ev.Kind != "" && !kindsOf(v)[ev.Kind] {
		return fmt.Errorf("%skind %q is not a security kind of schema_version %s", errPrefix, ev.Kind, v)
	}
	if ev.EventType == "GRANT_VOIDED" && !voidReasonsOf(v)[ev.Reason] {
		return fmt.Errorf("%sreason %q is not a grant-void reason of schema_version %s", errPrefix, ev.Reason, v)
	}
	if !validActorFor(ev.Actor, ev.WrittenBy, v) {
		return fmt.Errorf("%sactor %q is not a principal of schema_version %s", errPrefix, ev.Actor, v)
	}
	return nil
}

// kindsOf is the SecurityKind set of a version: v4 lists one more than v3 (minor 4.14, A1960), and v6 three more than v4 (BEN-39 P1d).
func kindsOf(version string) map[string]bool {
	switch {
	case isV6(version):
		return securityKindsV6
	case v4VersionRe.MatchString(version):
		return securityKindsV4
	}
	return securityKinds
}

// voidReasonsOf is the grant-void reason set of a version: v4 and v6 list one more than v3 (minor 4.14, CAP-01).
func voidReasonsOf(version string) map[string]bool {
	if version == SchemaVersion {
		return grantVoidReasons
	}
	return grantVoidReasonsV4
}

// validActorFor is validActor read with the principal kinds of the version. record-event.v5 and v6 spell an end user's kind end_user (A1072); v1 to v4
// spell it with the stored name (principal_kind.go). A v6 event never carries the stored name, and a v1 to v4 event never carries end_user.
func validActorFor(actor, writtenBy, version string) bool {
	if !isV6(version) {
		return validActor(actor, writtenBy)
	}
	if m := personRe.FindStringSubmatch(actor); m != nil {
		return principalKindsV6()[m[1]]
	}
	return actors.emitters[writtenBy] && actor == writtenBy
}
