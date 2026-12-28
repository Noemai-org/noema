package main

// INV-14, PCK-07 (A1051): the core's tests spell no pack's namespace, unit, reason or role. Every such name here is read from the shipped fintech pack file and its role file at start-up, the way
// firstPackID and firstPackNode read a pack's own ids (compose_packroute_test.go). SYNTHETIC test data.

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// shippedPack is the part of the pack file the tests name.
type shippedPack struct {
	Nodes []struct {
		Slots []struct {
			ResourceKind string `json:"resource_kind"`
		} `json:"slots"`
	} `json:"intent_nodes"`
	Units []struct {
		Code string `json:"code"`
	} `json:"units"`
	Reasons []struct {
		Code string `json:"code"`
	} `json:"case_reasons"`
}

func readShippedPack() shippedPack {
	raw, err := os.ReadFile(filepath.Join(psrcPacks(), "fintech_v1.json"))
	if err != nil {
		panic(err)
	}
	var doc shippedPack
	if err := json.Unmarshal(raw, &doc); err != nil {
		panic(err)
	}
	return doc
}

var (
	// packUnit is the pack's money unit; packReasons are its case-reason codes in file order (at least two); packResourceKind is the kind of the first resource slot of its first node that has one.
	packUnit         = readShippedPack().Units[0].Code
	packReasons      = readShippedReasons()
	packResourceKind = readShippedKind()
	// packEndUserRole is the role the pack's role file gives the capability that puts a failed entry right: the end user's.
	packEndUserRole = readEndUserRole()
)

func readShippedReasons() []string {
	var out []string
	for _, r := range readShippedPack().Reasons {
		out = append(out, r.Code)
	}
	if len(out) < 2 {
		panic("the pack file has fewer than two case reasons")
	}
	return out
}

func readShippedKind() string {
	for _, n := range readShippedPack().Nodes {
		for _, s := range n.Slots {
			if s.ResourceKind != "" {
				return s.ResourceKind
			}
		}
	}
	panic("the pack file has no resource slot")
}

// readEndUserRole finds, in packs/fintech/role_capabilities.json, the one role that is allowed the capability firstPackID gives for the remedy of a failed entry and no ops role.
func readEndUserRole() string {
	raw, err := os.ReadFile(filepath.Join(psrcPacks(), "fintech", "role_capabilities.json"))
	if err != nil {
		panic(err)
	}
	var doc struct {
		Roles map[string][]string `json:"roles"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		panic(err)
	}
	want := firstPackID("cap.reverse_failed_debit")
	found := ""
	for role, caps := range doc.Roles {
		for _, c := range caps {
			if c == want && role != "ops" && role != "approver" && role != "audit" {
				if found != "" && found != role {
					panic("the role file names two end-user roles")
				}
				found = role
			}
		}
	}
	if found == "" {
		panic("the role file gives the remedy to no end-user role")
	}
	return found
}
