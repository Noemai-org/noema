package main

import "errors"

// users.go: the registry of SYNTHETIC people of the login service (A2222). Stub of the red commit.

// Person is one SYNTHETIC person of one tenant.
type Person struct {
	Name   string   `json:"name"`
	Active bool     `json:"active"`
	Groups []string `json:"groups"`
	AMR    []string `json:"amr"`
}

// Users is the whole registry: its label and, by tenant and then by subject, its people.
type Users struct {
	Label   string                       `json:"label"`
	Tenants map[string]map[string]Person `json:"tenants"`
}

var errNotBuilt = errors.New("synthetic-idp: not built")

// ParseUsers reads a registry document.
func ParseUsers(raw []byte) (Users, error) { return Users{}, errNotBuilt }

// LoadUsers reads the registry file.
func LoadUsers(path string) (Users, error) { return Users{}, errNotBuilt }
