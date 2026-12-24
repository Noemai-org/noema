package anchor

import "errors"

// StoreSettings is one S3 identity read from a file-mounted document (REC-07). STUB: red commit.
type StoreSettings struct {
	Region, Bucket, KeyID, Secret string
}

// LoadStoreSettings reads the bytes of a store settings file. STUB: red commit.
func LoadStoreSettings(data []byte) (StoreSettings, error) {
	return StoreSettings{}, errors.New(errPrefix + "not built")
}
