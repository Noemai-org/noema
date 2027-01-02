package accounts

import (
	"bufio"
	"crypto/sha1" // #nosec G505: the offline public list is keyed by SHA-1; the hash only looks a password up, it protects nothing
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

type sha1Set map[string]struct{}

func (b sha1Set) Known(password string) bool {
	h := sha1.Sum([]byte(password)) // #nosec G401: the public list's key, see the import
	_, ok := b[strings.ToUpper(hex.EncodeToString(h[:]))]
	return ok
}

// NewBreachListSHA1 reads the offline form of the public Pwned Passwords list: "<40 upper-case hex of the SHA-1>:<count>" per line. A line in any other shape is an error.
func NewBreachListSHA1(r io.Reader) (BreachList, error) {
	set := sha1Set{}
	sc := bufio.NewScanner(r)
	for n := 1; sc.Scan(); n++ {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		sum, count, ok := strings.Cut(line, ":")
		raw, err := hex.DecodeString(sum)
		if !ok || err != nil || len(raw) != sha1.Size || sum != strings.ToUpper(sum) || count == "" {
			return nil, fmt.Errorf("accounts: breach list line %d is not an upper-case hex SHA-1 and a count", n)
		}
		set[sum] = struct{}{}
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("accounts: breach list: %w", err)
	}
	return set, nil
}
