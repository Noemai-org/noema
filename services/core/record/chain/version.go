package chain

import (
	"fmt"
	"regexp"
)

// SchemaVersionV4 is the contract version the writer gives an event whose type only record-event.v4 has, when the caller names none (REC-16, A1090). A caller
// that owns a later minor (4.2 for a VERIFICATION_READ that records a find_effect answer, 4.3 for CONNECTOR_QUALIFIED) names it in Event.SchemaVersion.
const SchemaVersionV4 = "4.0"

// v4VersionRe is the schema_version pattern of record-event.v4.json: major 4, any minor.
var v4VersionRe = regexp.MustCompile(`^4\.[0-9]+$`)

// typesOf returns the event types the schema version admits, and false for a version this package neither writes nor verifies. The version is the one inside
// the signed bytes (A1089): the verifier calls this with the body's version, never with the column alone. Major 5 is not written by this chain yet (A1089),
// so it is refused here, which is what keeps a v3 or v4 event from verifying as v5.
func typesOf(version string) (map[string]bool, bool) {
	switch {
	case version == SchemaVersion:
		return eventTypes, true
	case v4VersionRe.MatchString(version):
		return eventTypesV4, true
	}
	return nil, false
}

// versionOf is the schema_version an event is written with: the one the caller names, or "3.0" for a type of record-event.v3 (existing hashed bytes are unchanged),
// or "4.0" for a type only record-event.v4 has.
func versionOf(ev Event) string {
	switch {
	case ev.SchemaVersion != "":
		return ev.SchemaVersion
	case eventTypes[ev.EventType]:
		return SchemaVersion
	}
	return SchemaVersionV4
}

// checkVersion refuses an event whose version is not "3.0" or a v4 minor, or whose type the version does not admit.
func checkVersion(ev Event) error {
	v := versionOf(ev)
	types, ok := typesOf(v)
	if !ok {
		return fmt.Errorf("%sschema_version %q is neither %s nor a record-event.v4 minor", errPrefix, v, SchemaVersion)
	}
	if !types[ev.EventType] {
		return fmt.Errorf("%sevent_type %q is not a Record event type of schema_version %s", errPrefix, ev.EventType, v)
	}
	return nil
}
