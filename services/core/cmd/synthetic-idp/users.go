package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"
)

// users.go: the registry of SYNTHETIC people of the login service (A2222; AGENT-25, INV-12). One file names every person the service can sign in or answer for, by tenant and subject, with the
// groups the person's token carries, the authentication methods it states (`amr`) and whether the person is active. It is read strictly and refused whole when wrong in any way: a registry the
// service cannot read is a service that cannot tell, never a service that guesses. The label must be SYNTHETIC.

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

// The bounds of a registry: a document of a test tool, not a limit of the product.
const (
	syntheticLabel = "SYNTHETIC"
	maxUsersDoc    = 256 << 10
	maxPeople      = 256
	maxPersonGroup = 20
	maxAMR         = 4
)

var (
	tenantName = regexp.MustCompile(`\A[A-Za-z0-9_]{1,64}\z`)
	personName = regexp.MustCompile(`\A[A-Za-z0-9 ._-]{1,64}\z`)
	groupName  = regexp.MustCompile(`\A[A-Za-z0-9_.:-]{1,128}\z`)
)

var errRegistry = errors.New("synthetic-idp: the registry of people is not usable")

func registryError(why string) error { return fmt.Errorf("%w: %s", errRegistry, why) }

// ParseUsers reads a registry document. Unknown members, a repeated key, a label other than SYNTHETIC, a subject that is not a usr_ ID, a name or a group in another form, a missing member, a name
// used twice in one tenant and a document over its bound are each a refusal of the whole.
func ParseUsers(raw []byte) (Users, error) {
	if len(raw) == 0 || len(raw) > maxUsersDoc {
		return Users{}, registryError("the document is empty or too large")
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	var out Users
	seen := map[string]bool{}
	if err := walkObject(dec, func(key string) error {
		if seen[key] {
			return registryError("a member is repeated")
		}
		seen[key] = true
		switch key {
		case "label":
			return dec.Decode(&out.Label)
		case "tenants":
			var err error
			out.Tenants, err = readTenants(dec)
			return err
		}
		return registryError("an unknown member")
	}); err != nil {
		return Users{}, wrap(err)
	}
	if _, err := dec.Token(); err != io.EOF {
		return Users{}, registryError("data after the document")
	}
	if out.Label != syntheticLabel {
		return Users{}, registryError("the label is not " + syntheticLabel)
	}
	if !seen["tenants"] {
		return Users{}, registryError("no tenants member")
	}
	people := 0
	for tenant, ps := range out.Tenants {
		people += len(ps)
		if !tenantName.MatchString(tenant) {
			return Users{}, registryError("a tenant is not in the form of a tenant")
		}
		names := map[string]bool{}
		for sub, p := range ps {
			if !usrID.MatchString(sub) {
				return Users{}, registryError("a subject is not a usr_ ID")
			}
			if !personName.MatchString(p.Name) || names[p.Name] {
				return Users{}, registryError("a name is malformed or used twice in its tenant")
			}
			names[p.Name] = true
			if err := checkPerson(p); err != nil {
				return Users{}, err
			}
		}
	}
	if people > maxPeople {
		return Users{}, registryError("too many people")
	}
	return out, nil
}

func checkPerson(p Person) error {
	if len(p.Groups) == 0 || len(p.Groups) > maxPersonGroup {
		return registryError("a person has no group or too many")
	}
	for _, g := range p.Groups {
		if !groupName.MatchString(g) {
			return registryError("a group is not in the form of a group")
		}
	}
	if len(p.AMR) == 0 || len(p.AMR) > maxAMR {
		return registryError("a person states no authentication method or too many")
	}
	for i, m := range p.AMR {
		if !amrValue.MatchString(m) {
			return registryError("an authentication method is not a short name in lower letters")
		}
		for _, earlier := range p.AMR[:i] {
			if earlier == m {
				return registryError("an authentication method is given twice")
			}
		}
	}
	return nil
}

// wrap makes every failure of the walk a registry error without hiding one that already is.
func wrap(err error) error {
	if errors.Is(err, errRegistry) {
		return err
	}
	return registryError("the document is not a registry")
}

// walkObject reads one JSON object from dec and calls each for every key, positioned at the key's value; each must consume the value.
func walkObject(dec *json.Decoder, each func(key string) error) error {
	if t, err := dec.Token(); err != nil || t != json.Delim('{') {
		return registryError("not an object")
	}
	for dec.More() {
		k, err := dec.Token()
		key, ok := k.(string)
		if err != nil || !ok {
			return registryError("not an object")
		}
		if err := each(key); err != nil {
			return err
		}
	}
	if t, err := dec.Token(); err != nil || t != json.Delim('}') {
		return registryError("not an object")
	}
	return nil
}

func readTenants(dec *json.Decoder) (map[string]map[string]Person, error) {
	out := map[string]map[string]Person{}
	err := walkObject(dec, func(tenant string) error {
		if _, dup := out[tenant]; dup {
			return registryError("a tenant is repeated")
		}
		people := map[string]Person{}
		out[tenant] = people
		return walkObject(dec, func(sub string) error {
			if _, dup := people[sub]; dup {
				return registryError("a subject is repeated")
			}
			var raw struct {
				Name   *string  `json:"name"`
				Active *bool    `json:"active"`
				Groups []string `json:"groups"`
				AMR    []string `json:"amr"`
			}
			var doc json.RawMessage
			if err := dec.Decode(&doc); err != nil {
				return registryError("a person is not an object")
			}
			one := json.NewDecoder(bytes.NewReader(doc))
			one.DisallowUnknownFields()
			if err := one.Decode(&raw); err != nil || raw.Name == nil || raw.Active == nil {
				return registryError("a person is malformed")
			}
			if _, err := one.Token(); err != io.EOF {
				return registryError("a person is malformed")
			}
			people[sub] = Person{Name: *raw.Name, Active: *raw.Active, Groups: raw.Groups, AMR: raw.AMR}
			return nil
		})
	})
	return out, err
}

// LoadUsers reads the registry file. It is read again for every question: a person added or removed by editing the file counts at once, and a file that cannot be read answers nothing.
func LoadUsers(path string) (Users, error) {
	st, err := os.Stat(path)
	if err != nil || !st.Mode().IsRegular() || st.Size() > maxUsersDoc {
		return Users{}, registryError("the file cannot be read")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return Users{}, registryError("the file cannot be read")
	}
	return ParseUsers(raw)
}
