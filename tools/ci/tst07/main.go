// Command tst07 binds the packs whose manifests it is given to one tenant through the core's own pack-set resolver (services/core/trust/packset) (TST-07; A1053; INV-14, INV-16).
// It is run from a throwaway module outside the tree (tools/ci/tst07/run.sh), so it changes nothing under services/.
//
// What it shows: each pack loads through its own manifest with the core's own loader (services/core/platform/packload), the core's unchanged resolver accepts them together as one
// tenant's set under their manifest hashes, each pack's bytes are read only through its own ref, their capability and rule identifiers never meet, and a binding that does not match
// fails the whole set. The ref is `<pack_id>@1`. It starts no service and reads no database.
//
// Usage: tst07 <pack directory> <manifest path inside it> <manifest path inside it> ...
package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/Noemai-org/noema/services/core/platform/packload"
	"github.com/Noemai-org/noema/services/core/trust/packset"
)

// maxFileBytes bounds each file the loader reads here.
const maxFileBytes = 1 << 20

type document struct {
	PackID       string `json:"pack_id"`
	Capabilities []struct {
		ID string `json:"capability_id"`
	} `json:"capabilities"`
	Policy struct {
		Rules []struct {
			ID string `json:"rule_id"`
		} `json:"rules"`
	} `json:"policy"`
}

func run(dir string, paths []string) error {
	if len(paths) < 2 {
		return errors.New("at least two packs are needed")
	}
	var bindings []packset.Binding
	var verified []packset.Verified
	files := map[string][]byte{}
	owner := map[string]string{}
	for _, path := range paths {
		loaded, err := packload.Load(dir, path, maxFileBytes)
		if err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
		data := loaded.Pack
		var d document
		if err := json.Unmarshal(data, &d); err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
		ids := []string{}
		for _, c := range d.Capabilities {
			ids = append(ids, c.ID)
		}
		for _, r := range d.Policy.Rules {
			ids = append(ids, r.ID)
		}
		if len(d.Capabilities) == 0 || len(d.Policy.Rules) == 0 {
			return fmt.Errorf("%s: no capability or no rule was read", path)
		}
		for _, id := range ids {
			if !strings.HasPrefix(id, d.PackID+".") {
				return fmt.Errorf("%s: %s is outside the pack's namespace", path, id)
			}
			if other, taken := owner[id]; taken {
				return fmt.Errorf("%s: %s is also in %s", path, id, other)
			}
			owner[id] = path
		}
		ref, hash := d.PackID+"@1", loaded.ManifestSHA256
		files[ref] = data
		bindings = append(bindings, packset.Binding{Ref: ref, ManifestSHA256: hash})
		verified = append(verified, packset.Verified{Ref: ref, ManifestSHA256: hash, Members: map[string][]byte{"pack": data}})
	}

	set, err := packset.Resolve(bindings, verified)
	if err != nil {
		return fmt.Errorf("the packs do not resolve as one set: %w", err)
	}
	if len(set.Refs()) != len(paths) {
		return fmt.Errorf("the set holds %d packs, %d were bound", len(set.Refs()), len(paths))
	}
	for _, l := range set.Loaded() {
		got, ok := set.Member(l.Ref, "pack")
		if !ok || !bytes.Equal(got, files[l.Ref]) {
			return fmt.Errorf("%s does not give its own bytes", l.Ref)
		}
		fmt.Fprintf(os.Stdout, "tst07: one tenant, bound and resolved: %s %s\n", l.Ref, l.ManifestSHA256)
	}
	if _, err := packset.Resolve(bindings, verified[:1]); !errors.Is(err, packset.ErrUnverified) {
		return fmt.Errorf("a bound pack that is not verified must fail the whole set, got %v", err)
	}
	wrong := append([]packset.Binding(nil), bindings...)
	wrong[1].ManifestSHA256 = wrong[0].ManifestSHA256
	if _, err := packset.Resolve(wrong, verified); !errors.Is(err, packset.ErrUnverified) {
		return fmt.Errorf("a binding with another pack's hash must fail the whole set, got %v", err)
	}
	fmt.Fprintf(os.Stdout, "tst07: %d capability and rule identifiers, none shared; a missing or mismatched pack fails the whole set\n", len(owner))
	return nil
}

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "tst07 FAIL: no pack directory")
		os.Exit(1)
	}
	if err := run(os.Args[1], os.Args[2:]); err != nil {
		fmt.Fprintln(os.Stderr, "tst07 FAIL:", err)
		os.Exit(1)
	}
}
