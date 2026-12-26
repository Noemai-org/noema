// Package principalid is the ONE grammar of a principal's identifier wherever Noema stores or names one for an approval, a refusal or a suspension (TRU-RELEASE-2; REQ-TRU-017, REQ-SEC-004,
// REQ-AUD-001; INV-12; A761, A1836). It is the grammar of the identifier part of the Record's actor `<kind>:<id>` (record-event principal pattern): the Record can carry a principal only in that form, so a
// principal id the Record cannot carry is refused wherever it enters, never accepted by one table and refused by the next. The migrations 0100 (principal_suspension), 0101
// (confirmation_refusal_noted) and 0103 (the same check on migration 0032's confirmation_request and confirmation_answer) write this pattern as a CHECK; the test
// TestOnePrincipalIDFormatAcrossTheThreeMigrations feeds each form through all three.
package principalid

import "regexp"

// Pattern is the grammar, as the SQL CHECKs of the migrations write it (POSIX ARE and RE2 read it alike).
const Pattern = `^[A-Za-z0-9][A-Za-z0-9_.-]{0,63}$`

var re = regexp.MustCompile(Pattern)

// Valid reports whether s is a principal identifier. It holds no colon (the actor separator), no '@', no space, no control character and no newline, starts with a letter or a digit and is at most 64 long.
func Valid(s string) bool { return re.MatchString(s) }
