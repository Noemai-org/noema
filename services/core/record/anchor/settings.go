package anchor

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
)

// storeSettingsSchemaVersion is the schema_version of a store settings file.
const storeSettingsSchemaVersion = "1.0"

// Names of the files that hold the two identities of the store. They are file-mounted, one per identity, so a process holds only the identity it needs: the publisher the put-only writer, the
// verifier the read-only reader (SEC-14).
const (
	EnvWriterFile   = "NOEMA_ANCHOR_WRITER_FILE"
	EnvVerifierFile = "NOEMA_ANCHOR_VERIFIER_FILE"
)

// StoreSettings is one S3 identity of the anchor store, read from a file-mounted document (REC-07). The values are the Founder's to restore (SEC-16); the code holds none and takes none from anywhere
// else. The Secret is a credential: it is never printed, logged or put in an error.
type StoreSettings struct {
	Region, Bucket, KeyID, Secret string
}

type storeDocument struct {
	SchemaVersion string `json:"schema_version"`
	Region        string `json:"region"`
	Bucket        string `json:"bucket"`
	KeyID         string `json:"key_id"`
	Secret        string `json:"secret"`
}

// LoadStoreSettings reads the bytes of a store settings file. The document is strict: an unknown member, a missing or empty member, another schema version, a region or bucket that is not a
// name of the shape NewS3 accepts, and trailing data are all errors. An error names the problem and never a value.
func LoadStoreSettings(data []byte) (StoreSettings, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	var doc storeDocument
	if err := dec.Decode(&doc); err != nil {
		return StoreSettings{}, errors.New(errPrefix + "the store settings are not a valid document")
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return StoreSettings{}, errors.New(errPrefix + "the store settings carry data after the document")
	}
	switch {
	case doc.SchemaVersion != storeSettingsSchemaVersion:
		return StoreSettings{}, errors.New(errPrefix + "the store settings name another schema version")
	case doc.Region == "" || doc.Bucket == "" || doc.KeyID == "" || doc.Secret == "":
		return StoreSettings{}, errors.New(errPrefix + "the store settings lack a value: region, bucket, key_id and secret are all required")
	case !regionRe.MatchString(doc.Region):
		return StoreSettings{}, errors.New(errPrefix + "the store settings name a region that is not an AWS region name")
	case !bucketRe.MatchString(doc.Bucket):
		return StoreSettings{}, errors.New(errPrefix + "the store settings name a bucket that is not a valid bucket name")
	}
	return StoreSettings{Region: doc.Region, Bucket: doc.Bucket, KeyID: doc.KeyID, Secret: doc.Secret}, nil
}
