package anchor

// REC-07 (REQ-AUD-007, REQ-OPS-003; AGENT-13, AGENT-16): the store's identity is read from a file-mounted document. Every member is required and none has a default; an error
// names the problem and never a value. All values here are SYNTHETIC.

import (
	"strings"
	"testing"
)

const goodStoreFile = `{"schema_version":"1.0","region":"eu-west-1","bucket":"synthetic-anchor-bucket","key_id":"SYNTHETICWRITER","secret":"synthetic-writer-secret"}`

func TestAStoreSettingsFileIsReadWithEveryMember(t *testing.T) {
	got, err := LoadStoreSettings([]byte(goodStoreFile))
	if err != nil {
		t.Fatal(err)
	}
	want := StoreSettings{Region: "eu-west-1", Bucket: "synthetic-anchor-bucket", KeyID: "SYNTHETICWRITER", Secret: "synthetic-writer-secret"}
	if got != want {
		t.Fatalf("got %+v", got)
	}
}

func TestAStoreSettingsFileWithAMissingEmptyOrExtraMemberIsRefusedWithoutEchoingAValue(t *testing.T) {
	cases := map[string]string{
		"empty file":      ``,
		"not json":        `region=eu-west-1`,
		"no region":       `{"schema_version":"1.0","bucket":"synthetic-anchor-bucket","key_id":"SYNTHETICWRITER","secret":"synthetic-writer-secret"}`,
		"empty secret":    `{"schema_version":"1.0","region":"eu-west-1","bucket":"synthetic-anchor-bucket","key_id":"SYNTHETICWRITER","secret":""}`,
		"empty key id":    `{"schema_version":"1.0","region":"eu-west-1","bucket":"synthetic-anchor-bucket","key_id":"","secret":"synthetic-writer-secret"}`,
		"no bucket":       `{"schema_version":"1.0","region":"eu-west-1","key_id":"SYNTHETICWRITER","secret":"synthetic-writer-secret"}`,
		"bad region":      `{"schema_version":"1.0","region":"evil.example.com/x","bucket":"synthetic-anchor-bucket","key_id":"SYNTHETICWRITER","secret":"synthetic-writer-secret"}`,
		"bad bucket":      `{"schema_version":"1.0","region":"eu-west-1","bucket":"A..b","key_id":"SYNTHETICWRITER","secret":"synthetic-writer-secret"}`,
		"another version": `{"schema_version":"2.0","region":"eu-west-1","bucket":"synthetic-anchor-bucket","key_id":"SYNTHETICWRITER","secret":"synthetic-writer-secret"}`,
		"extra member":    `{"schema_version":"1.0","region":"eu-west-1","bucket":"synthetic-anchor-bucket","key_id":"SYNTHETICWRITER","secret":"synthetic-writer-secret","endpoint":"https://evil.example.com"}`,
		"trailing data":   goodStoreFile + ` {}`,
	}
	for name, doc := range cases {
		t.Run(name, func(t *testing.T) {
			got, err := LoadStoreSettings([]byte(doc))
			if err == nil || got != (StoreSettings{}) {
				t.Fatalf("got %+v, %v: want a refusal and no settings", got, err)
			}
			for _, v := range []string{"synthetic-writer-secret", "SYNTHETICWRITER", "evil.example.com"} {
				if strings.Contains(err.Error(), v) {
					t.Fatalf("the error echoes %q: %v", v, err)
				}
			}
		})
	}
}
