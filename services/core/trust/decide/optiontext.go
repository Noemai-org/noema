package decide

// Described is a candidate as the person was shown it: its id and every label of it.
type Described struct {
	ID     string
	Labels []string
}

// MatchDescribed is a stub: no words name a candidate yet.
func MatchDescribed(string, []Described, []string) (string, bool) { return "", false }

// IsAnswerWord is a stub.
func IsAnswerWord(string) bool { return true }
