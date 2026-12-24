package mailboxes

import (
	"regexp"
	"strings"
)

var spamEntry = regexp.MustCompile(`^[a-zA-Z0-9@.\-_*+=]{1,254}$`)

// ValidSpamEntry accepts what MXRoute does, except entries without a letter or digit: "*" would match
// all mail, and ".." is not safe in a URL.
func ValidSpamEntry(s string) bool {
	return spamEntry.MatchString(s) && strings.ContainsFunc(s, func(r rune) bool { return r >= '0' && r <= '9' || r >= 'A' && r <= 'Z' || r >= 'a' && r <= 'z' })
}

// ValidAddress says whether mail can be sent to s.
func ValidAddress(s string) bool { return destination.MatchString(s) }
