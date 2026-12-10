// Command tst07 binds the pack files it is given to one tenant through the core's own pack-set resolver (services/core/trust/packset) (TST-07; A1053; INV-14, INV-16).
// It is run from a throwaway module outside the tree (tools/ci/tst07/run.sh), so it changes nothing under services/.
//
// What it shows: the core's unchanged resolver accepts the packs together as one tenant's set, each pack's bytes are read only through its own ref, their capability and rule identifiers
// never meet, and a binding that does not match fails the whole set. The ref `<pack_id>@1` and the hash of the file stand in for a manifest: not every pack has one yet.
// It starts no service and reads no database.
package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/Noemai-org/noema/services/core/trust/packset"
)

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

func run(paths []string) error {
	if len(paths) < 2 {
		return errors.New("at least two packs are needed")
	}
	var bindings []packset.Binding
	var verified []packset.Verified
	files := map[string][]byte{}
	owner := map[string]string{}
	for _, path := range paths {
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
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
		ref, hash := d.PackID+"@1", fmt.Sprintf("sha256:%x", sha256.Sum256(data))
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
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "tst07 FAIL:", err)
		os.Exit(1)
	}
}
