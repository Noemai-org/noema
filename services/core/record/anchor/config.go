package anchor

import "errors"

// LoadConfig reads the publisher's schedule and retry budget from the pack's anchor_limits.json. Not built yet.
func LoadConfig(data []byte) (Config, error) {
	return Config{}, errors.New(errPrefix + "not built")
}
