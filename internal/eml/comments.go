package eml

import "strings"

// Remove nested comments outside angle brackets and quoted strings.
// A space prevents joining two tokens that were originally separated.
func withoutComments(s string) string {
	cleaned, ok := stripComments(s)
	if !ok {
		return ""
	}
	return cleaned
}

func emptyBlindField(s string) bool {
	cleaned, ok := stripComments(s)
	return ok && strings.TrimSpace(cleaned) == ""
}

func stripComments(s string) (string, bool) { return cleanComments(s, true) }
func mailboxComments(s string) (string, bool) {
	clean, ok := cleanComments(s, false)
	if !ok {
		return "", false
	}
	var out strings.Builder
	quoted, escaped, angle := false, false, false
	space := false
	for i := 0; i < len(clean); i++ {
		c := clean[i]
		if !quoted && angle && (c == ' ' || c == '\t') {
			space = true
			continue
		}
		if space && c != '>' && out.Len() > 0 && out.String()[out.Len()-1] != '<' {
			out.WriteByte(' ')
		}
		space = false
		if escaped {
			escaped = false
		} else if quoted && c == '\\' {
			escaped = true
		} else if c == '"' {
			quoted = !quoted
		} else if !quoted && c == '<' {
			angle = true
		} else if !quoted && c == '>' {
			angle = false
		}
		out.WriteByte(c)
	}
	return out.String(), true
}
func cleanComments(s string, preserveAngles bool) (string, bool) {
	if !strings.Contains(s, "(") {
		return s, true
	}
	var b strings.Builder
	depth := 0
	escaped, angle, quoted := false, false, false
	for i := 0; i < len(s); i++ {
		r := s[i]
		if escaped {
			if depth == 0 {
				b.WriteByte(r)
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
		case r == '"':
			quoted = !quoted
		case quoted:
		case r == '<':
			angle = true
		case r == '>':
			angle = false
		case r == '(' && (!angle || !preserveAngles):
			depth++
			b.WriteByte(' ')
			continue
		}
		b.WriteByte(r)
	}
	return strings.TrimSpace(b.String()), depth == 0
}
