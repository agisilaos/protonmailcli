package app

import (
	"strings"
	"unicode"
)

// The KMP prefix table lets a partial match continue across the single
// space between fields without allocating a combined string.
type textPattern struct {
	query  []rune
	prefix []int
}

func compilePattern(query string) textPattern {
	q := []rune(strings.ToLower(query))
	p := textPattern{query: q, prefix: make([]int, len(q))}
	for i := 1; i < len(q); i++ {
		p.prefix[i] = p.advance(p.prefix[i-1], q[i])
	}
	return p
}

func (p textPattern) advance(n int, r rune) int {
	for n > 0 && p.query[n] != r {
		n = p.prefix[n-1]
	}
	if p.query[n] == r {
		n++
	}
	return n
}

// scan carries the matched prefix length between fields. A complete
// match is terminal, so later fields never need to be read.
func (p textPattern) scan(n int, field string) int {
	if n == len(p.query) {
		return n
	}
	first := p.query[0]
	for _, r := range field {
		if r > unicode.MaxASCII {
			r = unicode.ToLower(r)
		} else {
			// ASCII case pairs differ only by bit 0x20. A shared bit pattern
			// still needs an exact check, since punctuation can share it too.
			if n == 0 && r|0x20 != first|0x20 {
				continue
			}
			if 'A' <= r && r <= 'Z' {
				r += 'a' - 'A'
			}
		}
		n = p.advance(n, r)
		if n == len(p.query) {
			break
		}
	}
	return n
}

func (p textPattern) subjectBody(subject, body string) int {
	n := p.scan(0, subject)
	n = p.scan(n, " ")
	return p.scan(n, body)
}

func (p textPattern) matches(subject, body string) bool {
	return p.subjectBody(subject, body) == len(p.query)
}

func (p textPattern) matchesSearch(subject, body string, to []string) bool {
	n := p.subjectBody(subject, body)
	if n == len(p.query) {
		return true
	}
	// Search includes the separator after the body even without recipients.
	if len(to) == 0 {
		return p.advance(n, ' ') == len(p.query)
	}
	for _, recipient := range to {
		n = p.scan(p.advance(n, ' '), recipient)
		if n == len(p.query) {
			return true
		}
	}
	return false
}
