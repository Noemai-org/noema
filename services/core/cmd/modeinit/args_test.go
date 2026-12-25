package main

// TRU-22 (REQ-TRU-017; AGENT-13, AGENT-16): the arguments of the provisioning command. Every one is required and none has a default; a secret is never an argument (the DSN and the keys are files); a refused
// value is never repeated. SYNTHETIC.

import (
	"strings"
	"testing"
)

func goodArgs() []string {
	return []string{"--tenant", "ten_aa", "--operator", "provisioner_1", "--dsn-file", "/run/dsn/ten_aa", "--key-dir", "/run/keys", "--key-max-active", "2",
		"--pack-dir", "/run/pack", "--pack-manifest", "fintech/manifest.v3.json", "--pack-max-bytes", "1048576", "--evidence-dir", "/run/evidence", "--modes-file", "/run/modes.json"}
}

func without(args []string, flag string) []string {
	var out []string
	for i := 0; i < len(args); i++ {
		if args[i] == flag {
			i++
			continue
		}
		out = append(out, args[i])
	}
	return out
}

func with(args []string, flag, val string) []string {
	out := without(args, flag)
	return append(out, flag, val)
}

func TestEveryArgumentIsRequiredAndNoneHasADefault(t *testing.T) { // AGENT-16
	s, ok := parseArgs(goodArgs())
	if !ok || s.tenant != "ten_aa" || s.operator != "operator:provisioner_1" || s.keyMaxActive != 2 || s.packs.MaxBytes != 1048576 || s.modesFile != "/run/modes.json" {
		t.Fatalf("%+v %v", s, ok)
	}
	for _, f := range []string{"--tenant", "--operator", "--dsn-file", "--key-dir", "--key-max-active", "--pack-dir", "--pack-manifest", "--pack-max-bytes", "--evidence-dir", "--modes-file"} {
		if _, ok := parseArgs(without(goodArgs(), f)); ok {
			t.Errorf("without %s: accepted", f)
		}
	}
}

func TestARefusedArgumentIsNeverRepeated(t *testing.T) { // AGENT-13
	for name, bad := range map[string][]string{
		"a tenant that is not an ID":     with(goodArgs(), "--tenant", "alpha"),
		"another tenant's shape":         with(goodArgs(), "--tenant", "ten_aa;drop"),
		"an operator with a space":       with(goodArgs(), "--operator", "a b"),
		"an operator that spells a role": with(goodArgs(), "--operator", "operator:x"),
		"an empty operator":              with(goodArgs(), "--operator", ""),
		"a repeat":                       append(goodArgs(), "--tenant", "ten_bb"),
		"no key count":                   with(goodArgs(), "--key-max-active", "none"),
		"a key count of zero":            with(goodArgs(), "--key-max-active", "0"),
		"a negative bound":               with(goodArgs(), "--pack-max-bytes", "-1"),
		"a bound of zero":                with(goodArgs(), "--pack-max-bytes", "0"),
		"a stray argument":               append(goodArgs(), "extra"),
		"an unknown flag":                append(goodArgs(), "--default-mode", "GOVERNED"),
		"a flag for a default mode":      append(goodArgs(), "--mode", "GOVERNED"),
		"a flag that carries a secret":   append(goodArgs(), "--dsn", "postgres://u:secret@h/db"),
	} {
		if _, ok := parseArgs(bad); ok {
			t.Errorf("%s: accepted", name)
		}
	}
	var sink strings.Builder
	code := run(append(goodArgs(), "--dsn", "postgres://u:SECRET-VALUE@h/db"), &sink, &sink)
	if code != exitUsage || strings.Contains(sink.String(), "SECRET-VALUE") {
		t.Errorf("exit %d output %q", code, sink.String())
	}
}

// A2116: the pack set is given whole or not at all.
func TestThePackSetIsGivenWholeOrNotAtAll(t *testing.T) {
	root := with(goodArgs(), "--pack-set-root", "/run/pack-set")
	if s, ok := parseArgs(with(root, "--pack-set-manifests", "va@1=va/manifest.v3.json")); !ok || s.packs.SetRoot != "/run/pack-set" || s.packs.SetManifests != "va@1=va/manifest.v3.json" {
		t.Fatalf("%+v %v", s, ok)
	}
	if _, ok := parseArgs(root); ok {
		t.Error("a root with no manifests: accepted")
	}
	if _, ok := parseArgs(with(goodArgs(), "--pack-set-manifests", "va@1=va/manifest.v3.json")); ok {
		t.Error("manifests with no root: accepted")
	}
}
