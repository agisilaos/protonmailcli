package mailview

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

type layoutStats struct {
	firstToken, lastToken, firstUnquoted, lastUnquoted                      string
	depth, paragraphs, questions, bullets, signature, longestWord, unquoted int
	todo, numbered, tab, trailing, lf, crlf                                 bool
}

// Scan line endings before trimming. Keep the same column-one quotation
// convention as quoted-lines, including for lines that contain only ">".
func (r *Record) layout() *layoutStats {
	if r.layoutCache != nil {
		return r.layoutCache
	}
	b := &layoutStats{}
	r.layoutCache = b
	for token := range strings.FieldsSeq(r.Body) {
		if b.firstToken == "" {
			b.firstToken = token
		}
		b.lastToken = token
		b.longestWord = max(b.longestWord, utf8.RuneCountInString(token))
	}
	inParagraph := false
	n := 0
	for rest := r.Body; rest != ""; {
		line, next, lf := strings.Cut(rest, "\n")
		rest = next
		n++
		if lf {
			if strings.HasSuffix(line, "\r") {
				b.crlf = true
				line = strings.TrimSuffix(line, "\r")
			} else {
				b.lf = true
			}
		}
		if line == "-- " {
			if b.signature == 0 {
				b.signature = n
			}
		} else if strings.HasSuffix(line, " ") || strings.HasSuffix(line, "\t") {
			b.trailing = true
		}
		if strings.HasPrefix(line, "\t") {
			b.tab = true
		}
		if strings.Contains(line, "?") {
			b.questions++
		}
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			inParagraph = false
			continue
		}
		if !inParagraph {
			b.paragraphs++
			inParagraph = true
		}
		if strings.HasPrefix(line, ">") {
			b.depth = max(b.depth, len(line)-len(strings.TrimLeft(line, ">")))
			continue
		}
		b.unquoted++
		if b.firstUnquoted == "" {
			b.firstUnquoted = trimmed
		}
		b.lastUnquoted = trimmed
		if strings.HasPrefix(trimmed, "- ") || strings.HasPrefix(trimmed, "+ ") || strings.HasPrefix(trimmed, "* ") {
			b.bullets++
			trimmed = strings.TrimSpace(trimmed[2:])
		} else if digits := strings.TrimLeft(trimmed, "0123456789"); len(digits) < len(trimmed) && strings.HasPrefix(digits, ". ") {
			b.numbered = true
		}
		if len(trimmed) >= 5 && strings.EqualFold(trimmed[:5], "todo:") {
			b.todo = true
		}
	}
	return b
}

func (b *layoutStats) endings() string {
	switch {
	case b.lf && b.crlf:
		return "mixed"
	case b.lf:
		return "lf"
	case b.crlf:
		return "crlf"
	default:
		return "none"
	}
}

func (r *Record) prefixes() []string {
	var chain []string
	for topic := strings.TrimSpace(r.Subject); ; {
		kind, rest := subjectPrefix(topic)
		if kind != "reply" && kind != "forward" {
			return list(chain)
		}
		chain = append(chain, kind)
		topic = rest
	}
}

func (r *Record) label() (string, string) {
	topic := r.topic()
	if after, ok := strings.CutPrefix(topic, "["); ok {
		if name, rest, found := strings.Cut(after, "]"); found && strings.TrimSpace(name) != "" {
			return strings.TrimSpace(name), strings.TrimSpace(rest)
		}
	}
	return "", topic
}

func (r *Record) distinctTags() []string {
	return slices.DeleteFunc(unique(r.Tags), func(s string) bool { return s == "" })
}

func (r *Record) plusLabels() []string {
	labels := []string{}
	for _, local := range r.locals {
		if _, suffix, ok := strings.Cut(local, "+"); ok && suffix != "" {
			labels = append(labels, suffix)
		}
	}
	return unique(labels)
}

func (r *Record) audience() string {
	switch {
	case r.ToUnparsed:
		return "unparsed"
	case len(r.To) == 0:
		return "none"
	case len(r.domains) != len(r.To):
		return "unparsed"
	case len(unique(r.domains)) > 1:
		return "multiple-domains"
	default:
		return "one-domain"
	}
}

func tagSegments(tag string) []string {
	return strings.FieldsFunc(tag, func(c rune) bool { return c == '/' })
}

func hasTagPath(tag string) bool { return len(tagSegments(tag)) >= 2 }

func nonASCII(s string) bool {
	return strings.IndexFunc(s, func(r rune) bool { return r > unicode.MaxASCII }) >= 0
}

var layoutTests = map[string]predicate{
	"no-topic":          func(r *Record) bool { return r.topic() == "" },
	"stacked-subject":   func(r *Record) bool { return len(r.prefixes()) >= 2 },
	"topic-question":    func(r *Record) bool { return strings.HasSuffix(r.topic(), "?") },
	"topic-exclamation": func(r *Record) bool { return strings.HasSuffix(r.topic(), "!") },
	"topic-caps": func(r *Record) bool {
		t := r.topic()
		return strings.IndexFunc(t, unicode.IsUpper) >= 0 && strings.IndexFunc(t, unicode.IsLower) < 0
	},
	"topic-label":      func(r *Record) bool { label, _ := r.label(); return label != "" },
	"subject-padding":  func(r *Record) bool { return strings.TrimSpace(r.Subject) != r.Subject },
	"placeholder":      func(r *Record) bool { return strings.Contains(r.Body, "{{") },
	"todo-line":        func(r *Record) bool { return r.layout().todo },
	"numbered-list":    func(r *Record) bool { return r.layout().numbered },
	"nested-quote":     func(r *Record) bool { return r.layout().depth >= 2 },
	"quote-only":       func(r *Record) bool { return r.layout().depth > 0 && r.layout().unquoted == 0 },
	"tab-indent":       func(r *Record) bool { return r.layout().tab },
	"trailing-space":   func(r *Record) bool { return r.layout().trailing },
	"mixed-endings":    func(r *Record) bool { return r.layout().endings() == "mixed" },
	"no-to":            func(r *Record) bool { return len(r.To) == 0 && !r.ToUnparsed },
	"same-domain-list": func(r *Record) bool { return r.audience() == "one-domain" && len(unique(r.recipients)) >= 2 },
	"repeated-tag": func(r *Record) bool {
		n := 0
		for _, tag := range r.Tags {
			if tag != "" {
				n++
			}
		}
		return n > r.tagCount
	},
	"hierarchical-tag": func(r *Record) bool { return slices.ContainsFunc(r.Tags, hasTagPath) },
	"month-end":        func(r *Record) bool { return !r.Date.IsZero() && r.Date.UTC().AddDate(0, 0, 1).Day() == 1 },
}
