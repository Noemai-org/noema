package principalid

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
)

// ErrForm is returned by Check for an identifier outside the grammar (Pattern). ErrColon is the one form A2135 is about: a colon is the actor separator, so a principal whose id holds one cannot be
// an actor and cannot be suspended, and it is refused at sign-in and everywhere it could act. ErrColon is an ErrForm: errors.Is(ErrColon, ErrForm) is true.
var (
	ErrForm  = errors.New("principalid: the identifier is not one a principal can have")
	ErrColon = fmt.Errorf("%w: it holds a colon", ErrForm)
)

// Check is nil for a valid identifier, ErrColon for one that holds a colon (named first, whatever else is wrong with it) and ErrForm for any other form outside the grammar. It never returns the identifier.
func Check(s string) error {
	if strings.Contains(s, ":") {
		return ErrColon
	}
	if !Valid(s) {
		return ErrForm
	}
	return nil
}

// Digest is the content hash of the identifier in the Record's form, `sha256:` and 64 lower-case hex digits (the form the Record's payload guard admits as a hash). It stands for a refused identifier in the Record (A2135): the event shows that this identifier was refused, so two refusals of one identifier can be told
// from two identifiers, and the identifier itself is never written.
func Digest(s string) string {
	sum := sha256.Sum256([]byte(s))
	return "sha256:" + hex.EncodeToString(sum[:])
}
