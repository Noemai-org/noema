package main

// SEC-07 (SR2 on noema#2120; REQ-SEC-005, AGENT-13; SYNTHETIC): a key version above MaxInt32 never reaches the register's int32. The signing loader's own name rule (at most six digits) stops such a
// file first, so the MaxInt32 test in loadPublicKeys is a second line behind it; this test proves the end-to-end fact, from files, at the loader's edge and beyond MaxInt32. No database is needed.

import (
	"errors"
	"testing"
)

func TestAKeyVersionBeyondTheLoadersBoundAndAboveMaxInt32IsRefused(t *testing.T) {
	dir := t.TempDir()
	writeKeyFile(t, dir, "core-trust.ed25519.999999.key", "key at the edge", 0o400)
	keys, err := loadPublicKeys("core-trust", dir, 2)
	if err != nil || len(keys) != 1 || keys[0].version != 999999 {
		t.Fatalf("a version of 999999: %+v, %v; want it loaded", keys, err)
	}
	for _, name := range []string{"core-trust.ed25519.1000000.key", "core-trust.ed25519.2147483648.key"} {
		d := t.TempDir()
		writeKeyFile(t, d, name, "key above the bound", 0o400)
		if keys, err = loadPublicKeys("core-trust", d, 2); !errors.Is(err, errKeysUnusable) || keys != nil {
			t.Fatalf("%s: %+v, %v; want errKeysUnusable and no keys", name, keys, err)
		}
	}
}
