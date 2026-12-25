package ids

import "crypto/sha256"

// NameID is an ID with the prefix, in the form ID gives one, made from the SHA-256 of the bytes given: the same bytes always give the same ID. It holds no time.
func NameID(prefix string, name []byte) (string, error) {
	if !prefixRe.MatchString(prefix) {
		return "", ErrBadPrefix
	}
	sum := sha256.Sum256(name)
	out := []byte(prefix + "_")
	for _, b := range sum[:timeChars+randChars] {
		out = append(out, alphabet[b&(1<<bitsInChar-1)])
	}
	return string(out), nil
}
