package app

import (
	"strings"
	"unicode"

	"protonmailcli/internal/model"
)

func runFilter(f model.Filter, mode string, messages map[string]model.Message) filterApplyResponse {
	result := filterApplyResponse{FilterID: f.ID, Mode: mode}
	pattern := compileFilter(f.Contains)
	for id, m := range messages {
		if !pattern.matches(m.Subject, m.Body) {
			continue
		}
		result.Matched++
		if mode == "apply" && !contains(m.Tags, f.AddTag) {
			m.Tags = append(m.Tags, f.AddTag)
			messages[id] = m
			result.Changed++
		}
	}
	return result
}

// The KMP prefix table lets a partial match continue across the single
// space between subject and body without allocating a combined string.
type filterPattern struct {
	query  []rune
	prefix []int
}

func compileFilter(query string) filterPattern {
	q := []rune(strings.ToLower(query))
	p := filterPattern{query: q, prefix: make([]int, len(q))}
	for i := 1; i < len(q); i++ {
		p.prefix[i] = p.advance(p.prefix[i-1], q[i])
	}
	return p
}

func (p filterPattern) advance(n int, r rune) int {
	for n > 0 && p.query[n] != r {
		n = p.prefix[n-1]
	}
	if p.query[n] == r {
		n++
	}
	return n
}

func (p filterPattern) matches(subject, body string) bool {
	if len(p.query) == 0 {
		return true
	}
	n := 0
	for _, field := range [...]string{subject, " ", body} {
		for _, r := range field {
			if r > unicode.MaxASCII {
				r = unicode.ToLower(r)
			} else if 'A' <= r && r <= 'Z' {
				r += 'a' - 'A'
			}
			n = p.advance(n, r)
			if n == len(p.query) {
				return true
			}
		}
	}
	return false
}
