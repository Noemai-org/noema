package ids

import (
	"crypto/sha256"
	"encoding/hex"
)

// NameUUID is the lower-case UUID made from the SHA-256 of the bytes given: the same bytes always give the same UUID. It is version 8 (RFC 9562: a value made in the application's own way), so it
// can be told apart from a random one.
func NameUUID(name []byte) string {
	sum := sha256.Sum256(name)
	b := sum[:16]
	b[6], b[8] = b[6]&0x0f|0x80, b[8]&0x3f|0x80
	h := hex.EncodeToString(b)
	return h[:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:]
}
