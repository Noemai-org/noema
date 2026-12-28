// Package access maps the enterprise's groups to the console's roles and says which screens and actions each role has (UI-08 slice 1; REQ-UI-003, REQ-SEC-001; A1905, A2022).
//
// The map is a file the enterprise's administrator writes: {"groups": {"<group>": "<role>"}}. A group that is not in it gets NOTHING. A person whose groups map to two different roles gets
// nothing too: the session carries exactly one role (ruling A1), and the safer reading of two is none. The three roles are ops, approver and audit; the role of the end user is not one of them.
//
// May import: the standard library and internal/contracts (the generated names of the screens and the actions).
//
// Must never: grant a role for a group the file does not name; match a group by prefix, case or trimmed text; give a role an action the table below does not.
package access

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
)

// Role is a console role (console-common.v1 Role).
type Role string

// The three roles.
const (
	Ops      Role = "ops"
	Approver Role = "approver"
	Audit    Role = "audit"
)

type s = contracts.ConsoleCommonV1Screen
type a = contracts.ConsoleCommonV1ActionKind

// The table of design note 7.1 and 7.2: a role's screens and actions, and no more.
var (
	screens = map[Role][]s{
		Ops:      {contracts.ConsoleCommonV1ScreenDashboard, contracts.ConsoleCommonV1ScreenAnalytics, contracts.ConsoleCommonV1ScreenCapabilities, contracts.ConsoleCommonV1ScreenHandoffs, contracts.ConsoleCommonV1ScreenActions, contracts.ConsoleCommonV1ScreenHealth},
		Approver: {contracts.ConsoleCommonV1ScreenApprovals, contracts.ConsoleCommonV1ScreenActions},
		Audit:    {contracts.ConsoleCommonV1ScreenDashboard, contracts.ConsoleCommonV1ScreenAnalytics, contracts.ConsoleCommonV1ScreenCapabilities, contracts.ConsoleCommonV1ScreenApprovals, contracts.ConsoleCommonV1ScreenHandoffs, contracts.ConsoleCommonV1ScreenActions, contracts.ConsoleCommonV1ScreenHealth},
	}
	actions = map[Role][]a{
		Ops:      {contracts.ConsoleCommonV1ActionKindModeChange, contracts.ConsoleCommonV1ActionKindBrakeEngage, contracts.ConsoleCommonV1ActionKindBrakeClear, contracts.ConsoleCommonV1ActionKindHandoffOpen},
		Approver: {contracts.ConsoleCommonV1ActionKindApprovalAnswer},
		Audit:    nil,
	}
)

// Screens returns a copy of the screens of the role; nil for a role that is not one of the three.
func (r Role) Screens() []contracts.ConsoleCommonV1Screen {
	return append([]contracts.ConsoleCommonV1Screen(nil), screens[r]...)
}

// Actions returns a copy of the actions the role may start; nil for none.
func (r Role) Actions() []contracts.ConsoleCommonV1ActionKind {
	return append([]contracts.ConsoleCommonV1ActionKind(nil), actions[r]...)
}

// Contract is the role's value in console-common.v1.
func (r Role) Contract() contracts.ConsoleCommonV1Role { return contracts.ConsoleCommonV1Role(r) }

const (
	maxFile       = 1 << 20
	maxGroups     = 10000
	maxGroupBytes = 1024
)

// Map is the group map. It is read once and never changes.
type Map struct{ groups map[string]Role }

type file struct {
	Groups map[string]json.RawMessage `json:"groups"`
}

// Load reads and checks the map. It refuses an unknown member, an unknown role, an empty or overlong group name, a duplicate group and a map that grants nothing.
func Load(r io.Reader) (*Map, error) {
	raw, err := io.ReadAll(io.LimitReader(r, maxFile+1))
	if err != nil || len(raw) > maxFile {
		return nil, errors.New("access: the group map cannot be read or is too large")
	}
	if err := noDuplicateGroups(raw); err != nil {
		return nil, err
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	var f file
	if err := dec.Decode(&f); err != nil {
		return nil, errors.New("access: the group map is not the expected document")
	}
	if dec.More() {
		return nil, errors.New("access: the group map has data after the document")
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, errors.New("access: the group map has data after the document")
	}
	if len(f.Groups) == 0 || len(f.Groups) > maxGroups {
		return nil, errors.New("access: the group map names no group or too many")
	}
	m := &Map{groups: make(map[string]Role, len(f.Groups))}
	for g, rawRole := range f.Groups {
		if g == "" || len(g) > maxGroupBytes {
			return nil, errors.New("access: a group name is empty or too long")
		}
		var name string
		if err := json.Unmarshal(rawRole, &name); err != nil {
			return nil, errors.New("access: a role is not a word")
		}
		switch role := Role(name); role {
		case Ops, Approver, Audit:
			m.groups[g] = role
		default:
			return nil, fmt.Errorf("access: a group maps to a role that is not ops, approver or audit")
		}
	}
	return m, nil
}

// noDuplicateGroups refuses a group written twice: the decoder keeps the last of two, which would let a later line quietly change an earlier one.
func noDuplicateGroups(raw []byte) error {
	dec := json.NewDecoder(bytes.NewReader(raw))
	if t, err := dec.Token(); err != nil || t != json.Delim('{') {
		return errors.New("access: the group map is not the expected document")
	}
	for dec.More() {
		key, err := dec.Token()
		if err != nil {
			return errors.New("access: the group map is not the expected document")
		}
		if key != "groups" {
			var skip json.RawMessage
			if err := dec.Decode(&skip); err != nil {
				return errors.New("access: the group map is not the expected document")
			}
			continue
		}
		if t, err := dec.Token(); err != nil || t != json.Delim('{') {
			return errors.New("access: the group map is not the expected document")
		}
		seen := map[string]bool{}
		for dec.More() {
			g, err := dec.Token()
			name, ok := g.(string)
			if err != nil || !ok {
				return errors.New("access: the group map is not the expected document")
			}
			if seen[name] {
				return errors.New("access: a group is written twice")
			}
			seen[name] = true
			var skip json.RawMessage
			if err := dec.Decode(&skip); err != nil {
				return errors.New("access: the group map is not the expected document")
			}
		}
		if _, err := dec.Token(); err != nil {
			return errors.New("access: the group map is not the expected document")
		}
	}
	return nil
}

// Resolve returns the one role of a person's groups. A group not in the map adds nothing; no mapped group, or mapped groups of two different roles, is no role.
func (m *Map) Resolve(groups []string) (Role, bool) {
	if m == nil {
		return "", false
	}
	var found Role
	for _, g := range groups {
		role, ok := m.groups[g]
		if !ok {
			continue
		}
		if found != "" && found != role {
			return "", false
		}
		found = role
	}
	return found, found != ""
}
