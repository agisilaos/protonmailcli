package eml

import "strings"

// Remove nested comments outside angle brackets and quoted strings.
// A space prevents joining two tokens that were originally separated.
func withoutComments(s string) string {
	if !strings.Contains(s, "(") {
		return s
	}
	var b strings.Builder
	depth := 0
	escaped, angle, quoted := false, false, false
	for _, r := range s {
		if escaped {
			if depth == 0 {
				b.WriteRune(r)
			}
			escaped = false
			continue
		}
		if r == '\\' && (depth > 0 || quoted) {
			escaped = true
		}
		if depth > 0 {
			switch r {
			case '(':
				depth++
			case ')':
				depth--
			}
			continue
		}
		switch {
		case r == '"' && !angle:
			quoted = !quoted
		case quoted:
		case r == '<':
			angle = true
		case r == '>':
			angle = false
		case r == '(' && !angle:
			depth++
			b.WriteByte(' ')
			continue
		}
		b.WriteRune(r)
	}
	if depth != 0 {
		return ""
	}
	return strings.TrimSpace(b.String())
}
