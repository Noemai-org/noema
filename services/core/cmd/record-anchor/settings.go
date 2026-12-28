package main

import (
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/Noemai-org/noema/services/core/record/anchor"
)

// The settings, all required, none with a default. Files are file-mounted; the values in them are never printed.
const (
	envDSNFile       = "NOEMA_RECORD_ANCHOR_DSN_FILE"
	envResultDSNFile = "NOEMA_RECORD_ANCHOR_RESULT_DSN_FILE"
	envWriterFile    = anchor.EnvWriterFile
	envVerifierFile  = anchor.EnvVerifierFile
	envLimitsFile    = "NOEMA_ANCHOR_LIMITS_FILE"
	envPackID        = "NOEMA_ANCHOR_PACK_ID"
	envRunTimeout    = "NOEMA_RECORD_ANCHOR_RUN_TIMEOUT_S"
	// envPinnedKeysFile is optional: the correction keys pinned outside the database. Not set: no correction is ever honoured.
	envPinnedKeysFile = "NOEMA_RECORD_ANCHOR_CORRECTION_PINNED_KEYS_FILE"
)

var packIDRe = regexp.MustCompile(`\A[A-Za-z0-9][A-Za-z0-9_.-]{0,63}\z`)

// settingError names a setting and what is wrong with it, never a value.
type settingError struct{ name, why string }

func (e settingError) Error() string { return fmt.Sprintf("record-anchor: %s %s", e.name, e.why) }

// filePath reads the name of a setting that holds the absolute path of a file-mounted document.
func filePath(env func(string) string, name string) (string, error) {
	p := strings.TrimSpace(env(name))
	switch {
	case p == "":
		return "", settingError{name, "is not set"}
	case !filepath.IsAbs(p):
		return "", settingError{name, "is not an absolute path"}
	}
	return p, nil
}

// fileBytes reads a file-mounted setting. An absent or empty file is an error naming the setting.
func fileBytes(env func(string) string, readFile func(string) ([]byte, error), name string) ([]byte, error) {
	p, err := filePath(env, name)
	if err != nil {
		return nil, err
	}
	b, err := readFile(p)
	if err != nil {
		return nil, settingError{name, "names a file that could not be read"}
	}
	if len(strings.TrimSpace(string(b))) == 0 {
		return nil, settingError{name, "names an empty file"}
	}
	return b, nil
}

// runTimeout reads the run timeout in whole seconds: required, at least 1 and at most one day.
func runTimeout(env func(string) string) (time.Duration, error) {
	raw := strings.TrimSpace(env(envRunTimeout))
	if raw == "" {
		return 0, settingError{envRunTimeout, "is not set"}
	}
	n, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || n < 1 || n > maxRunTimeoutS || strconv.FormatInt(n, 10) != raw {
		return 0, settingError{envRunTimeout, "is not a whole number of seconds from 1 to 86400"}
	}
	return time.Duration(n) * time.Second, nil
}

// storeSettings reads one identity of the store from its file.
func storeSettings(env func(string) string, readFile func(string) ([]byte, error), name string) (anchor.StoreSettings, error) {
	b, err := fileBytes(env, readFile, name)
	if err != nil {
		return anchor.StoreSettings{}, err
	}
	s, err := anchor.LoadStoreSettings(b)
	if err != nil {
		return anchor.StoreSettings{}, settingError{name, "does not hold a complete store identity"}
	}
	return s, nil
}

// dsn reads the connection string of the verification login from its file.
func dsn(env func(string) string, readFile func(string) ([]byte, error)) (string, error) {
	b, err := fileBytes(env, readFile, envDSNFile)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(b)), nil
}

// resultDSN reads the connection string of the result writer's login from its file. It must not be the verification login's string: a verifier that can write its own results is the
// take-over the separate login prevents (A2240).
func resultDSN(env func(string) string, readFile func(string) ([]byte, error), verifierDSN string) (string, error) {
	b, err := fileBytes(env, readFile, envResultDSNFile)
	if err != nil {
		return "", err
	}
	v := strings.TrimSpace(string(b))
	if v == verifierDSN {
		return "", settingError{envResultDSNFile, "holds the verification login's connection string: the result writer is a login of its own"}
	}
	return v, nil
}

// schedule reads the publisher's schedule and retry budget from the pack's anchor limits: the interval and the budget are pack data, and the pack's id is a setting the code does not know.
func schedule(env func(string) string, readFile func(string) ([]byte, error)) (anchor.Config, error) {
	id := strings.TrimSpace(env(envPackID))
	switch {
	case id == "":
		return anchor.Config{}, settingError{envPackID, "is not set"}
	case !packIDRe.MatchString(id):
		return anchor.Config{}, settingError{envPackID, "is not a valid pack id"}
	}
	b, err := fileBytes(env, readFile, envLimitsFile)
	if err != nil {
		return anchor.Config{}, err
	}
	cfg, err := anchor.LoadConfig(b, id)
	if err != nil {
		return anchor.Config{}, errors.Join(settingError{envLimitsFile, "does not hold complete anchor limits for the pack"})
	}
	return cfg, nil
}
