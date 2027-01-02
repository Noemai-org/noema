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
	"slices"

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

// permissionOf names the permission an action needs; ok is false for an action that is not one of the map's (the approver's answer of an approval is not).
func permissionOf(k contracts.ConsoleCommonV1ActionKind) (string, bool) {
	switch k {
	case contracts.ConsoleCommonV1ActionKindModeChange, contracts.ConsoleCommonV1ActionKindBrakeEngage, contracts.ConsoleCommonV1ActionKindBrakeClear, contracts.ConsoleCommonV1ActionKindHandoffOpen:
		return string(k), true
	}
	return "", false
}

// The permissions the enterprise's groups may carry (A2022): exactly the four writes of the ops role.
var permissionNames = map[string]bool{"mode.change": true, "brake.engage": true, "brake.clear": true, "handoff.open": true, "held.override": true, "held.decide": true}

// ActionsFor returns the actions of the role that a person holding these permissions may start: an action that needs a permission is offered only with it; the approver's answer needs none of
// this map's. The order is the role's.
func (r Role) ActionsFor(permissions []string) []contracts.ConsoleCommonV1ActionKind {
	var out []contracts.ConsoleCommonV1ActionKind
	for _, k := range actions[r] {
		need, mapped := permissionOf(k)
		if !mapped || slices.Contains(permissions, need) {
			out = append(out, k)
		}
	}
	return out
}

// Contract is the role's value in console-common.v1.
func (r Role) Contract() contracts.ConsoleCommonV1Role { return contracts.ConsoleCommonV1Role(r) }

const (
	maxFile       = 1 << 20
	maxGroups     = 10000
	maxGroupBytes = 1024
)

// Map is the group map. It is read once and never changes.
type Map struct {
	groups      map[string]Role
	permissions map[string][]string
}

type file struct {
	Groups      map[string]json.RawMessage `json:"groups"`
	Permissions json.RawMessage            `json:"permissions"`
}

// Load reads and checks the map. It refuses an unknown member, an unknown role, an empty or overlong group name, a duplicate group and a map that grants nothing.
func Load(r io.Reader) (*Map, error) {
	raw, err := io.ReadAll(io.LimitReader(r, maxFile+1))
	if err != nil || len(raw) > maxFile {
		return nil, errors.New("access: the group map cannot be read or is too large")
	}
	if err := noDuplicateGroups(raw, "groups"); err != nil {
		return nil, err
	}
	if err := noDuplicateGroups(raw, "permissions"); err != nil {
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
	if len(f.Permissions) > 0 {
		perms, err := loadPermissions(f.Permissions, m.groups)
		if err != nil {
			return nil, err
		}
		m.permissions = perms
	}
	return m, nil
}

// loadPermissions reads the permissions of the groups: every group named has a role, the role is ops, the list is not empty, every permission is one of the four and none is repeated.
func loadPermissions(raw json.RawMessage, groups map[string]Role) (map[string][]string, error) {
	var in map[string][]string
	dec := json.NewDecoder(bytes.NewReader(raw))
	if err := dec.Decode(&in); err != nil || in == nil {
		return nil, errors.New("access: the permissions are not a map of groups to lists")
	}
	out := make(map[string][]string, len(in))
	for g, list := range in {
		role, ok := groups[g]
		if !ok {
			return nil, errors.New("access: a group with permissions has no role")
		}
		if role != Ops {
			return nil, errors.New("access: only the ops role holds a permission to act")
		}
		if len(list) == 0 {
			return nil, errors.New("access: a group names no permission")
		}
		seen := map[string]bool{}
		for _, p := range list {
			if !permissionNames[p] || seen[p] {
				return nil, errors.New("access: a permission is unknown or repeated")
			}
			seen[p] = true
		}
		out[g] = slices.Clone(list)
	}
	return out, nil
}

// Permissions is the union of the permissions of the groups the map names, sorted and without repeat. A group the map does not name adds nothing, and a map with no permissions gives none (A2022).
func (m *Map) Permissions(groups []string) []string {
	if m == nil {
		return nil
	}
	var out []string
	for _, g := range groups {
		for _, p := range m.permissions[g] {
			if !slices.Contains(out, p) {
				out = append(out, p)
			}
		}
	}
	slices.Sort(out)
	return out
}

// noDuplicateGroups refuses a group written twice under one top-level key: the decoder keeps the last of two, which would let a later line quietly change an earlier one.
func noDuplicateGroups(raw []byte, section string) error {
	dec := json.NewDecoder(bytes.NewReader(raw))
	if t, err := dec.Token(); err != nil || t != json.Delim('{') {
		return errors.New("access: the group map is not the expected document")
	}
	for dec.More() {
		key, err := dec.Token()
		if err != nil {
			return errors.New("access: the group map is not the expected document")
		}
		if key != section {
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
