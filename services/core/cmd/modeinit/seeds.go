package main

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"strings"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/trust/modes"
)

// maxSeedBytes bounds the seed file. An operating limit of this command, not a safety threshold: a file names a few dozen capabilities.
const maxSeedBytes = 65536

// errSeeds is the one error of a seed file that cannot be used. It names nothing of the file (AGENT-13): the command says only that the file is refused.
var errSeeds = errors.New("modeinit: the modes file is not a list of mode-change-request.v1 that names each setting")

// parseSeeds reads the seed file: ONE JSON array of mode-change-request.v1, each through the contract's own decoder (closed member set, no null, enums). It names every setting; there is no default mode, no
// wildcard and no "all capabilities". Each item is an initial setting, so its expected_version is 0 and its segment is the default; a capability is named once; each reads as a modes.Request.
func parseSeeds(raw []byte) ([]contracts.ModeChangeRequestV1, error) {
	if len(raw) > maxSeedBytes {
		return nil, errSeeds
	}
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	if tok, err := dec.Token(); err != nil || tok != json.Delim('[') {
		return nil, errSeeds
	}
	var out []contracts.ModeChangeRequestV1
	seen := map[string]bool{}
	for dec.More() {
		var req contracts.ModeChangeRequestV1
		if err := dec.Decode(&req); err != nil {
			return nil, errSeeds
		}
		if _, err := modes.RequestOf(req); err != nil || req.ExpectedVersion != 0 || req.Segment != "" || seen[string(req.CapabilityId)] {
			return nil, errSeeds
		}
		seen[string(req.CapabilityId)] = true
		out = append(out, req)
	}
	if tok, err := dec.Token(); err != nil || tok != json.Delim(']') {
		return nil, errSeeds
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, errSeeds
	}
	return out, nil
}

// readSeedFile reads the modes file within the bound.
func readSeedFile(path string) ([]byte, error) {
	f, err := os.Open(path) // #nosec G304 -- the path is the modes file the operator names on the command line; it is read within a fixed size bound
	if err != nil {
		return nil, errSeeds
	}
	defer func() { _ = f.Close() }() // a read-only handle
	raw, err := io.ReadAll(io.LimitReader(f, maxSeedBytes+1))
	if err != nil || len(raw) > maxSeedBytes {
		return nil, errSeeds
	}
	return raw, nil
}
