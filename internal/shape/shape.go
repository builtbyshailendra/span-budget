// Package shape turns a name into its shape: the name with every part that
// looks like an ID replaced by {id}. Names that differ only by an ID have the
// same shape.
package shape

import (
	"regexp"
	"strings"
)

// Placeholder replaces each part of a name that looks like an ID.
const Placeholder = "{id}"

var (
	uuid   = regexp.MustCompile(`(?i)[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}`)
	token  = regexp.MustCompile(`[A-Za-z0-9]+`)
	hex    = regexp.MustCompile(`^[0-9a-fA-F]+$`)
	number = regexp.MustCompile(`[0-9]+`)
	word   = regexp.MustCompile(`[a-z]{5}`)
)

// Of returns the shape of name.
func Of(name string) string {
	s := uuid.ReplaceAllString(name, Placeholder)
	return token.ReplaceAllStringFunc(s, func(t string) string {
		if t == "id" && strings.Contains(s, Placeholder) {
			return t
		}
		if LooksLikeID(t) {
			return Placeholder
		}
		return t
	})
}

// LooksLikeID says whether a single token, without separators, looks like an
// ID rather than a word: only digits, a long hex string with a digit in it, or
// a long mix of letters and digits that isn't a name from code.
func LooksLikeID(t string) bool {
	digits, letters := 0, 0
	for _, r := range t {
		switch {
		case r >= '0' && r <= '9':
			digits++
		case (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z'):
			letters++
		default:
			return false
		}
	}
	switch {
	case digits == 0:
		return false
	case letters == 0:
		return true
	case len(t) >= 8 && hex.MatchString(t):
		return true
	case len(t) >= 16:
		return !fromCode(t)
	}
	return false
}

// fromCode says whether a long token is a name from code, like
// OAuth2LoginHandler or Sha256PasswordHasher: whole words, and one number of at
// most four digits. A random ID of that length seldom looks like this.
func fromCode(t string) bool {
	n := number.FindAllString(t, -1)
	return len(n) == 1 && len(n[0]) <= 4 && word.MatchString(t)
}

// HasID says whether a shape contains at least one placeholder.
func HasID(s string) bool { return strings.Contains(s, Placeholder) }
