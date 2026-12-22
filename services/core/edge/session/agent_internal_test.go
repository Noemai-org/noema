package session

import (
	"reflect"
	"strings"
	"testing"
)

// A1683 (P3): the walk's closed member set is exactly agentClaims's claim names, and cnf's; a name added to one and not the other fails here.
func TestAgentClaimMembersAreTheClaimSet(t *testing.T) {
	if got, want := agentClaimMembers, membersOf(reflect.TypeOf(agentClaims{})); !reflect.DeepEqual(got, want) {
		t.Fatalf("walk set %v, claim set %v", got, want)
	}
}

func membersOf(rt reflect.Type) memberSet {
	m := memberSet{}
	for i := 0; i < rt.NumField(); i++ {
		f := rt.Field(i)
		name := strings.Split(f.Tag.Get("json"), ",")[0]
		ft := f.Type
		if ft.Kind() == reflect.Pointer {
			ft = ft.Elem()
		}
		if ft.Kind() == reflect.Struct {
			m[name] = membersOf(ft)
		} else {
			m[name] = nil
		}
	}
	return m
}

// A1683 (P3): the walk refuses two names equal under case folding even where a set would allow both spellings, and an object where the set expects none.
// SYNTHETIC documents.
func TestTheStrictWalkRefusesFoldedRepeatsAndUnexpectedObjects(t *testing.T) {
	both := memberSet{"a": nil, "A": nil}
	flat := memberSet{"a": nil}
	nested := memberSet{"o": memberSet{"k": nil}}
	refused := map[string]struct {
		doc string
		set memberSet
	}{
		"a then A":                 {`{"a":1,"A":2}`, both},
		"a then a":                 {`{"a":1,"a":2}`, flat},
		"an object under a scalar": {`{"a":{}}`, flat},
		"an object in an array":    {`{"a":[{}]}`, flat},
		"an unknown name":          {`{"b":1}`, flat},
		"an object in an array where the member is an object": {`{"o":[{"k":1}]}`, nested},
		"a second value after the document":                   {`{"a":1} {}`, flat},
		"a top-level object, nil":                             {`{}`, nil},
		"deeper than the bound":                               {`{"a":` + strings.Repeat("[", maxClaimDepth+2) + strings.Repeat("]", maxClaimDepth+2) + `}`, flat},
	}
	for name, c := range refused {
		if strictMembers([]byte(c.doc), c.set) {
			t.Errorf("%s: accepted", name)
		}
	}
	if !strictMembers([]byte(`{"A":[1,"x"]}`), both) || !strictMembers([]byte(`{"a":1}`), flat) || !strictMembers([]byte(`{"o":{"k":1}}`), nested) {
		t.Fatal("an exact, unrepeated document must pass")
	}
}
