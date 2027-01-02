package chain

// BEN-39 P1d (A1490, A1518; REQ-AUD-001; INV-10, INV-12; AGENT-15): the writer's own checks for record-event.v6, before the database is touched. SYNTHETIC values.

import "testing"

func v6Event(eventType, actor, kind, version string) Event {
	return Event{TenantID: "ten_ver", CorrelationID: "corr_abc123", WrittenBy: "core-edge", Actor: actor, EventType: eventType, Kind: kind, ObjectRef: "prp_ver001", SchemaVersion: version}
}

func writerAccepts(ev Event) error {
	if err := validate(ev); err != nil {
		return err
	}
	return checkVersion(ev)
}

func TestTheWriterGivesTheModeTwoTypesMajorSix(t *testing.T) {
	for _, typ := range []string{"PROPOSAL_RECEIVED", "PROPOSAL_DEDUPLICATED", "AGENT_KEY_LIST_STATE_CHANGED"} {
		if v := versionOf(v6Event(typ, "core-edge", "", "")); v != SchemaVersionV6 {
			t.Errorf("%s is written as %q, want %q", typ, v, SchemaVersionV6)
		}
	}
	if v := versionOf(v6Event("GRANT_SPENT", "core-edge", "", "")); v != SchemaVersion {
		t.Errorf("a v3 type is written as %q, want %q (its hashed bytes do not change)", v, SchemaVersion)
	}
	if v := versionOf(v6Event("EFFECT_SLOT_RESERVED", "core-edge", "", "")); v != SchemaVersionV4 {
		t.Errorf("a v4-only type is written as %q, want %q", v, SchemaVersionV4)
	}
}

func TestTheWriterRefusesAModeTwoEventOutsideV6(t *testing.T) {
	accepted := []Event{
		v6Event("PROPOSAL_RECEIVED", "end_user:usr_SYN01", "", ""),
		v6Event("PROPOSAL_DEDUPLICATED", "end_user:usr_SYN01", "", "6.0"),
		v6Event("AGENT_KEY_LIST_STATE_CHANGED", "core-edge", "", ""),
		v6Event("SECURITY_EVENT", "end_user:usr_SYN01", "DELEGATION_INVALID", "6.0"),
		v6Event("SECURITY_EVENT", "end_user:usr_SYN01", "CREDENTIAL_REVOKED", "6.0"),
		v6Event("SECURITY_EVENT", "end_user:usr_SYN01", "PROPOSAL_REPLAYED", "6.0"),
		v6Event("SECURITY_EVENT", "end_user:usr_SYN01", "SIGNATURE_INVALID", "6.0"),
		v6Event("SECURITY_EVENT", StoredKind(KindEndUser)+":usr_SYN01", "SIGNATURE_INVALID", ""),
	}
	for _, ev := range accepted {
		if err := writerAccepts(ev); err != nil {
			t.Errorf("%s %s %s: refused: %v", ev.EventType, ev.Kind, ev.Actor, err)
		}
	}
	refused := []struct {
		name string
		ev   Event
	}{
		{"a Mode 2 type named as v3", v6Event("AGENT_KEY_LIST_STATE_CHANGED", "core-edge", "", "3.0")},
		{"a Mode 2 type named as v4", v6Event("AGENT_KEY_LIST_STATE_CHANGED", "core-edge", "", "4.0")},
		{"a Mode 2 type named as v5", v6Event("PROPOSAL_RECEIVED", "end_user:usr_SYN01", "", "5.0")},
		{"a Mode 2 kind in v3", v6Event("SECURITY_EVENT", StoredKind(KindEndUser)+":usr_SYN01", "DELEGATION_INVALID", "")},
		{"a Mode 2 kind in v4", v6Event("SECURITY_EVENT", StoredKind(KindEndUser)+":usr_SYN01", "CREDENTIAL_REVOKED", "4.0")},
		{"the v1 to v4 kind name in v6", v6Event("PROPOSAL_RECEIVED", StoredKind(KindEndUser)+":usr_SYN01", "", "")},
		{"the v6 kind name in v3", v6Event("GRANT_SPENT", "end_user:usr_SYN01", "", "")},
		{"an agent actor", v6Event("PROPOSAL_RECEIVED", "agent:agt_SYN01", "", "")},
		{"an unknown kind in v6", v6Event("SECURITY_EVENT", "end_user:usr_SYN01", "AGENT_SAID_SO", "6.0")},
		{"major 9 (major 7 is admitted since R17, TRU-14, and has its own tests in v7_test.go)", v6Event("PROPOSAL_RECEIVED", "end_user:usr_SYN01", "", "9.0")},
	}
	for _, c := range refused {
		if err := writerAccepts(c.ev); err == nil {
			t.Errorf("%s: accepted", c.name)
		}
	}
}
