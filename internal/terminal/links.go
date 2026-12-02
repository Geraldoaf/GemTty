package terminal

import (
	"strings"
	"unicode"
)

func isURLChar(ch rune) bool {
	if ch == 0 || unicode.IsSpace(ch) {
		return false
	}
	switch ch {
	case '<', '>', '"', '\'', '`', '{', '}':
		return false
	default:
		return true
	}
}

func trimTrailingURLPunct(s string) string {
	return strings.TrimRight(s, ".,;:!?)]}\"'")
}

// FindURLAt detecta uma URL http:// ou https:// na linha sob a coluna col.
func FindURLAt(rowRunes []rune, col int) (string, int, int) {
	if col < 0 || col >= len(rowRunes) || !isURLChar(rowRunes[col]) {
		return "", 0, 0
	}

	start := col
	for start > 0 && isURLChar(rowRunes[start-1]) {
		start--
	}
	end := col
	for end+1 < len(rowRunes) && isURLChar(rowRunes[end+1]) {
		end++
	}

	token := string(rowRunes[start : end+1])
	idx := strings.Index(token, "https://")
	if idx < 0 {
		idx = strings.Index(token, "http://")
	}
	if idx < 0 {
		return "", 0, 0
	}

	start += idx
	rawURL := token[idx:]
	cleaned := trimTrailingURLPunct(rawURL)
	if cleaned == "http://" || cleaned == "https://" || len(cleaned) <= len("http://") {
		return "", 0, 0
	}
	end = start + len([]rune(cleaned)) - 1
	if col < start || col > end {
		return "", 0, 0
	}
	return cleaned, start, end
}
