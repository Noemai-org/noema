package main

// SEC-20 (REQ-SEC-005, REQ-EXE-001; INV-03, INV-29; SoT §47.4, F-5). "A test shows that the Execution wiring has no handle to Trust's private key." Execution and the worker's Controller are built from
// types that can verify with Trust's public keys and cannot sign with them: the verifier's method set is Authorise alone, and no type reachable from the Execution wiring's parts, the worker's
// step parts or the Controller is a grants.Signer, offers a method called Sign, or holds a private key. The test walks the types with reflection, so a field added later that carries a signer fails here.

import (
	"crypto/ed25519"
	"reflect"
	"sort"
	"testing"

	"github.com/Noemai-org/noema/services/core/execution/controller"
	"github.com/Noemai-org/noema/services/core/platform/sigverify"
	"github.com/Noemai-org/noema/services/core/trust/grants"
)

// signerLike reports why a type can sign as Trust: it satisfies grants.Signer, has a method named Sign, is a private key, or is crypto/ed25519.PrivateKey.
func signerLike(t reflect.Type) string {
	switch {
	case t == reflect.TypeOf(ed25519.PrivateKey(nil)):
		return "is an Ed25519 private key"
	case t.Implements(reflect.TypeOf((*grants.Signer)(nil)).Elem()):
		return "is a grants.Signer"
	}
	// A signature is made over something, so a signer's Sign takes an argument; big.Int's Sign() returns a number's sign and signs nothing.
	if t.Kind() != reflect.Interface {
		if m, ok := reflect.PointerTo(t).MethodByName("Sign"); ok && m.Type.NumIn() > 1 {
			return "has a method Sign"
		}
	}
	receiver := 1
	if t.Kind() == reflect.Interface {
		receiver = 0
	}
	if m, ok := t.MethodByName("Sign"); ok && m.Type.NumIn() > receiver {
		return "has a method Sign"
	}
	return ""
}

// walk visits every type reachable through fields, elements and pointers, once, and returns what is signer-like with the path that reaches it.
func walk(t reflect.Type, path string, seen map[reflect.Type]bool, out *[]string) {
	if seen[t] {
		return
	}
	seen[t] = true
	if why := signerLike(t); why != "" {
		*out = append(*out, path+": "+t.String()+" "+why)
	}
	switch t.Kind() {
	case reflect.Pointer, reflect.Slice, reflect.Array, reflect.Chan:
		walk(t.Elem(), path+"[]", seen, out)
	case reflect.Map:
		walk(t.Key(), path+"[key]", seen, out)
		walk(t.Elem(), path+"[]", seen, out)
	case reflect.Struct:
		for i := 0; i < t.NumField(); i++ {
			walk(t.Field(i).Type, path+"."+t.Field(i).Name, seen, out)
		}
	}
}

func TestTheExecutionWiringHoldsNoHandleToTrustsPrivateKey(t *testing.T) {
	roots := map[string]reflect.Type{
		"executionSeams": reflect.TypeOf(executionSeams{}),
		"executionSide":  reflect.TypeOf(executionSide{}),
		"stepParts":      reflect.TypeOf(stepParts{}), // what the worker's activities are made of
		"stepExecutor":   reflect.TypeOf(tenantGrantExecutor{}),
		"Controller":     reflect.TypeOf(controller.Controller{}),
	}
	names := make([]string, 0, len(roots))
	for n := range roots {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		var found []string
		walk(roots[n], n, map[reflect.Type]bool{}, &found)
		for _, f := range found {
			t.Errorf("the Execution wiring reaches a signer: %s", f)
		}
	}
}

// The verifier is the whole of what Execution holds: its interface has one method, Authorise, and the production loader's registry has no method that signs.
func TestExecutionsVerifierCanOnlyAuthorise(t *testing.T) {
	kv := reflect.TypeOf((*controller.KeyVerifier)(nil)).Elem()
	if kv.NumMethod() != 1 || kv.Method(0).Name != "Authorise" {
		t.Fatalf("controller.KeyVerifier has %d methods; want exactly Authorise", kv.NumMethod())
	}
	keys, ok := reflect.TypeOf(controller.Controller{}).FieldByName("Keys")
	if !ok || keys.Type != kv {
		t.Fatalf("Controller.Keys is %v, want controller.KeyVerifier", keys.Type)
	}
	reg := reflect.TypeOf((*sigverify.Registry)(nil))
	for i := 0; i < reg.NumMethod(); i++ {
		if n := reg.Method(i).Name; n == "Sign" || n == "SignWith" {
			t.Errorf("sigverify.Registry has a signing method %s", n)
		}
	}
	var found []string
	walk(reg, "Registry", map[reflect.Type]bool{}, &found)
	for _, f := range found {
		t.Errorf("the registry reaches a signer: %s", f)
	}
	// the production loader's value, built over a directory with a public key and nothing else
	dir := t.TempDir()
	putPublicKey(t, dir)
	v, err := loadGrantVerifier(dir, 1)
	if err != nil {
		t.Fatal(err)
	}
	if why := signerLike(reflect.TypeOf(v)); why != "" {
		t.Errorf("the verifier Execution gets %s", why)
	}
}

// Mutation guard for the walk itself: a Signer slipped into a part of the wiring is found.
func TestTheWalkFindsASignerInAnyField(t *testing.T) {
	type sneaky struct {
		Inner struct{ S []map[string]grants.Signer }
	}
	var found []string
	walk(reflect.TypeOf(sneaky{}), "sneaky", map[reflect.Type]bool{}, &found)
	if len(found) == 0 {
		t.Fatal("the walk does not find a Signer behind a struct, a slice and a map")
	}
	found = nil
	walk(reflect.TypeOf(struct{ K ed25519.PrivateKey }{}), "k", map[reflect.Type]bool{}, &found)
	if len(found) == 0 {
		t.Fatal("the walk does not find a private key")
	}
}
