package accounts

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"strings"
)

// BreachList says whether a password is on a list of breached passwords. The list is local: it is read from a file the deployment holds, and nothing here reaches a network
// (Founder decision of 2 Jan 2027). A nil list in Deps means no check is made.
type BreachList interface {
	Known(password string) bool
}

// BreachHash is the line form of a password in a breach list file: the lowercase hex SHA-256 of its bytes.
func BreachHash(password string) string {
	h := sha256.Sum256([]byte(password))
	return hex.EncodeToString(h[:])
}

type breachSet map[string]struct{}

func (b breachSet) Known(password string) bool { _, ok := b[BreachHash(password)]; return ok }

// NewBreachList reads one lowercase hex SHA-256 per line. A line that is not one is an error, never skipped: a list that silently dropped lines would check less than it claims.
func NewBreachList(r io.Reader) (BreachList, error) {
	set := breachSet{}
	sc := bufio.NewScanner(r)
	for n := 1; sc.Scan(); n++ {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		if raw, err := hex.DecodeString(line); err != nil || len(raw) != sha256.Size || line != strings.ToLower(line) {
			return nil, fmt.Errorf("accounts: breach list line %d is not a lowercase hex SHA-256", n)
		}
		set[line] = struct{}{}
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("accounts: breach list: %w", err)
	}
	return set, nil
}
