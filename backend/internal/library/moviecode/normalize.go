// Package moviecode normalizes video ID strings into stable storage IDs.
package moviecode

import (
	"strings"
	"unicode"
)

// NormalizeForStorageID matches movies.id generation from scan persistence (lower, space/underscore → hyphen).
func NormalizeForStorageID(number string) string {
	id := strings.TrimSpace(number)
	id = strings.ToLower(id)
	id = strings.ReplaceAll(id, " ", "-")
	id = strings.ReplaceAll(id, "_", "-")
	return id
}

// Series mirrors movieCodeSeries in the library search and filter picker.
func Series(code string) string {
	code = strings.Map(func(r rune) rune {
		if r == '-' || r == '_' || unicode.IsSpace(r) {
			return -1
		}
		return unicode.ToUpper(r)
	}, code)
	if strings.HasPrefix(code, "FC2") {
		return "FC2"
	}
	for i, c := range code {
		if c >= '0' && c <= '9' {
			return code[:i]
		}
		if c < 'A' || c > 'Z' {
			break
		}
	}
	return ""
}
