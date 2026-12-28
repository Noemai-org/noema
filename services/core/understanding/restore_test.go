package understanding_test

// A827 (interim, relayed; REQ-INT-001; INV-12, INV-16): Gate.Restore reconstitutes a stored, previously admitted intent verbatim, verifies the stored hash against a recomputation, fails
// closed, and never takes a caller-supplied identity. All data is SYNTHETIC.

import (
	"bytes"
	"encoding/json"
	"errors"
	"reflect"
	"testing"

	"github.com/Noemai-org/noema/services/core/understanding"
)

func admittedForRestore(t *testing.T) understanding.AdmittedIntent {
	t.Helper()
	a, err := gate(t).Admit(raw(t, nil), session, corr)
	if err != nil {
		t.Fatal(err)
	}
	return a.Intent
}

func TestARestoredIntentIsTheAdmittedOneVerbatim(t *testing.T) {
	a := admittedForRestore(t)
	got, err := gate(t).Restore(a.JSON(), a.Hash())
	if err != nil {
		t.Fatalf("Restore: %v", err)
	}
	if got.Hash() != a.Hash() || !bytes.Equal(got.JSON(), a.JSON()) || !reflect.DeepEqual(got.Object(), a.Object()) {
		t.Errorf("restored %s (%s); want the admitted intent %s (%s)", got.JSON(), got.Hash(), a.JSON(), a.Hash())
	}
	if p := got.Object().Principal; string(p.PrincipalId) != session.PrincipalID || string(p.AuthnRef) != session.AuthnRef {
		t.Errorf("principal %+v; want the stored identity, whatever session restores it", p)
	}
}

func TestTheDocumentAsTheDatabaseReturnsItRestoresWhenItsKeysAreReorderedAndSpaced(t *testing.T) {
	a := admittedForRestore(t)
	var generic any
	if err := json.Unmarshal(a.JSON(), &generic); err != nil {
		t.Fatal(err)
	}
	spaced, err := json.MarshalIndent(generic, "", "  ") // jsonb text has its own spacing and key order
	if err != nil {
		t.Fatal(err)
	}
	got, err := gate(t).Restore(spaced, a.Hash())
	if err != nil || got.Hash() != a.Hash() || !bytes.Equal(got.JSON(), a.JSON()) {
		t.Errorf("restored %v, %v; want the canonical form and the stored hash", got.Hash(), err)
	}
}

func TestARestoreFailsClosed(t *testing.T) {
	a := admittedForRestore(t)
	altered := func(f func(m map[string]any)) []byte {
		var m map[string]any
		_ = json.Unmarshal(a.JSON(), &m)
		f(m)
		b, _ := json.Marshal(m)
		return b
	}
	other, err := gate(t).Admit(raw(t, func(m map[string]any) { m["intent_id"] = "int_01J9X4" }), session, corr)
	if err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string]struct {
		doc  []byte
		hash string
	}{
		"another hash":            {a.JSON(), "sha256:" + string(bytes.Repeat([]byte("0"), 64))},
		"no hash":                 {a.JSON(), ""},
		"another document's hash": {a.JSON(), other.Intent.Hash()},
		"the principal altered":   {altered(func(m map[string]any) { m["principal"].(map[string]any)["principal_id"] = "usr_99999" }), a.Hash()},
		"a slot altered":          {altered(func(m map[string]any) { m["slots"].(map[string]any)["amount"].(map[string]any)["value"] = 1 }), a.Hash()},
		"the tenant altered":      {altered(func(m map[string]any) { m["tenant_id"] = "ten_other" }), a.Hash()},
		"an unknown member":       {altered(func(m map[string]any) { m["extra"] = true }), a.Hash()},
		"empty":                   {nil, a.Hash()},
		"not JSON":                {[]byte("{"), a.Hash()},
		"two documents":           {append(append([]byte{}, a.JSON()...), a.JSON()...), a.Hash()},
		"a null member":           {altered(func(m map[string]any) { m["status"] = nil }), a.Hash()},
	} {
		if got, err := gate(t).Restore(c.doc, c.hash); !errors.Is(err, understanding.ErrRestore) || got.Hash() != "" || len(got.JSON()) != 0 {
			t.Errorf("%s: %v, %q; want ErrRestore and no intent", name, err, got.Hash())
		}
	}
}

func TestRestoreTakesNoIdentityFromACaller(t *testing.T) { // INV-12, A827: the signature is the stored document and its hash, nothing else
	m, ok := reflect.TypeOf(&understanding.Gate{}).MethodByName("Restore")
	if !ok {
		t.Fatal("Gate has no Restore")
	}
	if m.Type.NumIn() != 3 || m.Type.In(1) != reflect.TypeOf([]byte(nil)) || m.Type.In(2).Kind() != reflect.String {
		t.Errorf("Restore takes %v; want the stored document and its hash only", m.Type)
	}
}
