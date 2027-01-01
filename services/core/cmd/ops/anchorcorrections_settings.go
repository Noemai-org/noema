package main

// REC-07 (REQ-AUD-007, REQ-SEC-001, REQ-SEC-005; INV-11, INV-12, INV-29; A2390d, A2241): the composition of the anchor correction route. The route and its adapter (anchorcorrections.go) are built; this file gives
// the ops process what a correction needs and nothing more, every part file-mounted and read by the checked reader (a regular file owned by this process, mode 0400):
//
//   - the Record key ring (identity core-record): the correction document is signed under it, and a verifier checks it against the key pinned outside the database (record-anchor's pinned keys). The event
//     on the Record is signed by the admin ring the process already holds. The Record key ring is its own directory and never the admin ring's.
//   - the put-only anchor store identity, to store the signed correction, and the read-only one, to confirm that the anchor to correct is in the store. Two identities, two files.
//
// The settings are ALL given or NONE, as the mode route's are. With none there is no route. With some, the process does not start and the error names each missing setting. They need the operator settings of
// the mode route (the person's token is verified with them); without those the process does not start. There is no second approver. No value is printed, logged or put in an error.

import (
	"errors"
	"fmt"
	"path/filepath"
	"strconv"

	"github.com/Noemai-org/noema/services/core/cmd/ops/opslistener"
	"github.com/Noemai-org/noema/services/core/execution/signing"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/record/anchor"
	"github.com/Noemai-org/noema/services/core/record/anchorcorrect"
	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/trust/grants/keyfiles"
)

const (
	// EnvRecordKeyDir and EnvRecordKeyMaxActive are the directory of the Record signing keys (core-record.ed25519.<n>.key) and how many may be mounted at once. Only the ops process reads this mount.
	EnvRecordKeyDir       = "NOEMA_OPS_RECORD_KEY_DIR"
	EnvRecordKeyMaxActive = "NOEMA_OPS_RECORD_KEY_MAX_ACTIVE"
	recordIdentity        = "core-record"
	storeFileMaxBytes     = 4096
)

// correctionSettings is every setting of the correction route once all are given and valid.
type correctionSettings struct {
	keyDir                   string
	keyMaxActive             int
	writerFile, verifierFile string
}

// loadCorrectionSettings reads the settings of the correction route. It returns nil and no error when none is set; one missing while others are set is named; one invalid is an error that names it and never
// its value. The route needs the operator settings (modes), because the person's token is verified with them.
func loadCorrectionSettings(env Env, modes *modeSettings) (*correctionSettings, error) {
	names := []string{EnvRecordKeyDir, EnvRecordKeyMaxActive, anchor.EnvWriterFile, anchor.EnvVerifierFile}
	var missing []string
	given := false
	for _, n := range names {
		if env.Getenv(n) == "" {
			missing = append(missing, n)
		} else {
			given = true
		}
	}
	if !given {
		return nil, nil
	}
	if len(missing) > 0 {
		return nil, fmt.Errorf("ops: the anchor correction's settings are all given or none, and these are missing: %v", missing)
	}
	if modes == nil {
		return nil, fmt.Errorf("ops: the anchor correction needs the operator settings that verify a person (%s and the settings that go with it)", EnvOperatorKeyDir)
	}
	if !overlapRe.MatchString(env.Getenv(EnvRecordKeyMaxActive)) {
		return nil, fmt.Errorf("ops: %s must be a whole number from 1 to 999", EnvRecordKeyMaxActive)
	}
	n, _ := strconv.Atoi(env.Getenv(EnvRecordKeyMaxActive))
	for _, p := range []string{EnvRecordKeyDir, anchor.EnvWriterFile, anchor.EnvVerifierFile} {
		if !filepath.IsAbs(env.Getenv(p)) {
			return nil, fmt.Errorf("ops: %s must be an absolute path", p)
		}
	}
	return &correctionSettings{keyDir: env.Getenv(EnvRecordKeyDir), keyMaxActive: n, writerFile: env.Getenv(anchor.EnvWriterFile), verifierFile: env.Getenv(anchor.EnvVerifierFile)}, nil
}

// readStoreIdentity reads one identity of the anchor store from its file by the checked reader. The error names the setting only.
func readStoreIdentity(name, path string) (anchor.StoreSettings, error) {
	raw, err := keyfiles.ReadFile(path, storeFileMaxBytes)
	if err != nil {
		return anchor.StoreSettings{}, fmt.Errorf("ops: %s: the file cannot be used as a secret", name)
	}
	id, err := anchor.LoadStoreSettings(raw)
	if err != nil {
		return anchor.StoreSettings{}, fmt.Errorf("ops: %s: the file does not hold a complete store identity", name)
	}
	return id, nil
}

// anchorCorrectionRouteOf is the correction route of the process: none without the correction settings, and then a nil interface (the listener serves the route exactly when the interface is not nil).
func anchorCorrectionRouteOf(env Env, clk clock.Clock, s settings, ps pools, app *chain.Appender, correlationID func() (string, error)) (opslistener.AnchorCorrector, error) {
	if s.corrections == nil {
		return nil, nil
	}
	c := s.corrections
	ring, err := signing.LoadRing(recordIdentity, c.keyDir, signing.Options{MaxActive: c.keyMaxActive})
	if err != nil || c.keyDir == s.keyDir {
		return nil, fmt.Errorf("ops: %s: the Record signing keys cannot be loaded", EnvRecordKeyDir)
	}
	writer, err := readStoreIdentity(anchor.EnvWriterFile, c.writerFile)
	if err != nil {
		return nil, err
	}
	reader, err := readStoreIdentity(anchor.EnvVerifierFile, c.verifierFile)
	if err != nil {
		return nil, err
	}
	if c.writerFile == c.verifierFile || writer.KeyID == reader.KeyID {
		return nil, fmt.Errorf("ops: %s: the read-only identity is not the put-only identity", anchor.EnvVerifierFile)
	}
	put, err := anchor.NewS3(anchor.S3Config{Region: writer.Region, Bucket: writer.Bucket, KeyID: writer.KeyID, Secret: writer.Secret, Clock: clk})
	if err != nil {
		return nil, fmt.Errorf("ops: %s: the store client cannot be made", anchor.EnvWriterFile)
	}
	get, err := anchor.NewS3(anchor.S3Config{Region: reader.Region, Bucket: reader.Bucket, KeyID: reader.KeyID, Secret: reader.Secret, Clock: clk})
	if err != nil {
		return nil, fmt.Errorf("ops: %s: the store client cannot be made", anchor.EnvVerifierFile)
	}
	if s.modes == nil || correlationID == nil || ps == nil {
		return nil, errors.New("ops: the anchor correction is not fully composed")
	}
	ver, err := operatorVerifier(env, clk, s.modes)
	if err != nil {
		return nil, err
	}
	rw := anchorcorrect.RecordWriter{Logins: ps, Appender: app, CorrelationID: correlationID, Timeout: s.switchTimeout}
	return &anchorCorrector{
		verifier:  ver,
		corrector: anchorcorrect.Corrector{Signer: ring, Reader: get, Store: put, Clock: clk},
		recorder:  anchorcorrect.PersonRecorder{Writer: rw, Clock: clk},
		timeout:   s.switchTimeout,
	}, nil
}
