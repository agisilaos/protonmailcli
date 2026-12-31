package mailview

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

func subjectPrefix(s string) (string, string) {
	if s == "" {
		return "blank", s
	}
	key, rest, found := strings.Cut(s, ":")
	if found {
		switch {
		case strings.EqualFold(key, "re"):
			return "reply", strings.TrimSpace(rest)
		case strings.EqualFold(key, "fw"), strings.EqualFold(key, "fwd"):
			return "forward", strings.TrimSpace(rest)
		}
	}
	return "original", s
}

func (r *Record) subjectKind() string {
	kind, _ := subjectPrefix(strings.TrimSpace(r.Subject))
	return kind
}

func (r *Record) topic() string {
	topic := strings.TrimSpace(r.Subject)
	for {
		kind, rest := subjectPrefix(topic)
		if kind != "reply" && kind != "forward" {
			return topic
		}
		topic = rest
	}
}

type bodyStats struct {
	words, lines, characters, longest, blank, quoted int
	first, last                                      string
	signature, list, code                            bool
}

// Compute text metrics at most once per record, including during sorting.
func (r *Record) stats() *bodyStats {
	if r.statsCache != nil {
		return r.statsCache
	}
	b := &bodyStats{characters: utf8.RuneCountInString(r.Body)}
	r.statsCache = b
	for range strings.FieldsSeq(r.Body) {
		b.words++
	}
	for rest := r.Body; rest != ""; {
		line, next, lf := strings.Cut(rest, "\n")
		rest = next
		if lf {
			line = strings.TrimSuffix(line, "\r")
		}
		b.lines++
		b.longest = max(b.longest, utf8.RuneCountInString(line))
		if strings.HasPrefix(line, ">") {
			b.quoted++
		}
		if line == "-- " {
			b.signature = true
		}
		line = strings.TrimSpace(line)
		if line == "" {
			b.blank++
			continue
		}
		if b.first == "" {
			b.first = line
		}
		b.last = line
		// Look through nested quotation prefixes for structural markers
		// without changing line counts or returning stripped body text.
		line = strings.TrimLeftFunc(line, func(c rune) bool { return c == '>' || unicode.IsSpace(c) })
		if strings.HasPrefix(line, "- ") || strings.HasPrefix(line, "* ") || strings.HasPrefix(line, "+ ") {
			b.list = true
		}
		if strings.HasPrefix(line, "```") || strings.HasPrefix(line, "~~~") {
			b.code = true
		}
	}
	return b
}

func localPart(address string) string {
	if i := strings.LastIndexByte(address, '@'); i > 0 {
		return address[:i]
	}
	return ""
}

func (s Scope) columns() []string {
	names := strings.Fields("topic subject-length snippet first-line last-line words lines bytes characters longest-line blank-lines quoted-lines distinct-to to-domains domain-count tag-count date-day date-hour weekday iso-week quarter unix")
	if s.sender() {
		names = append(names, "sender-local", "sender-name", "sender-domain")
	}
	return append(names, slices.Sorted(maps.Keys(insightColumns))...)
}

func (r *Record) derived(key string) any {
	if f := insightColumns[key]; f != nil {
		return f(r)
	}
	switch key {
	case "topic":
		return r.topic()
	case "subject-length":
		return utf8.RuneCountInString(r.Subject)
	case "snippet":
		return snippet(r.Body)
	case "first-line":
		return r.stats().first
	case "last-line":
		return r.stats().last
	case "words":
		return r.stats().words
	case "lines":
		return r.stats().lines
	case "bytes":
		return len(r.Body)
	case "characters":
		return r.stats().characters
	case "longest-line":
		return r.stats().longest
	case "blank-lines":
		return r.stats().blank
	case "quoted-lines":
		return r.stats().quoted
	case "distinct-to":
		return len(unique(r.recipients))
	case "to-domains":
		return unique(r.domains)
	case "domain-count":
		return len(unique(r.domains))
	case "tag-count":
		return r.tagCount
	case "sender-local":
		return localPart(r.sender)
	case "sender-name":
		return r.name
	case "sender-domain":
		return r.domain
	case "unix":
		if r.Date.IsZero() {
			return nil
		}
		return r.Date.Unix()
	}
	return r.calendar(key)
}

func (r *Record) calendar(key string) string {
	if r.Date.IsZero() {
		return ""
	}
	t := r.Date.UTC()
	switch key {
	case "year":
		return t.Format("2006")
	case "date-day":
		return t.Format(time.DateOnly)
	case "date-hour":
		return t.Format("15")
	case "weekday":
		return t.Weekday().String()
	case "iso-week":
		y, w := t.ISOWeek()
		return fmt.Sprintf("%04d-W%02d", y, w)
	case "quarter":
		return fmt.Sprintf("%04d-Q%d", t.Year(), (t.Month()-1)/3+1)
	case "month-day":
		return t.Format("02")
	case "weekday-hour":
		return t.Format("Monday 15")
	case "day-kind":
		if t.Weekday() == time.Sunday || t.Weekday() == time.Saturday {
			return "weekend"
		}
		return "weekday"
	}
	return ""
}

func (s Scope) analysisKeys() []string {
	keys := strings.Fields("subject-is subject-prefix subject-suffix topic-is reply-subject forward-subject subject-over body-prefix body-suffix word min-words max-words max-lines has-signature has-question has-list has-code all-to-domain to-local to-domain-tree min-domains max-tags tag-prefix date-on weekend hour-range subject-number")
	if s.sender() {
		keys = append(keys, "from-local", "from-domain-tree", "named-sender")
	}
	return keys
}

func analysisCondition(key, value string) (predicate, error) {
	lower := Fold(value)
	switch key {
	case "subject-is":
		return func(r *Record) bool { return strings.EqualFold(r.Subject, value) }, nil
	case "subject-prefix":
		return func(r *Record) bool { return strings.HasPrefix(Fold(r.Subject), lower) }, nil
	case "subject-suffix":
		return func(r *Record) bool { return strings.HasSuffix(Fold(r.Subject), lower) }, nil
	case "topic-is":
		return func(r *Record) bool { return strings.EqualFold(r.topic(), value) }, nil
	case "body-prefix":
		return func(r *Record) bool { return strings.HasPrefix(Fold(r.Body), lower) }, nil
	case "body-suffix":
		return func(r *Record) bool { return strings.HasSuffix(Fold(r.Body), lower) }, nil
	case "word":
		if strings.IndexFunc(value, unicode.IsSpace) >= 0 {
			return nil, fmt.Errorf("word requires one token")
		}
		return func(r *Record) bool {
			for word := range strings.FieldsSeq(r.Body) {
				if strings.EqualFold(word, value) {
					return true
				}
			}
			return false
		}, nil
	case "tag-prefix":
		return func(r *Record) bool {
			return slices.ContainsFunc(r.Tags, func(v string) bool { return strings.HasPrefix(Fold(v), lower) })
		}, nil
	case "from-local":
		return func(r *Record) bool { return strings.EqualFold(localPart(r.sender), value) }, nil
	case "to-local":
		return func(r *Record) bool { return has(r.locals, value) }, nil
	case "all-to-domain", "to-domain-tree", "from-domain-tree":
		if strings.ContainsAny(lower, "@/") || strings.IndexFunc(lower, unicode.IsSpace) >= 0 || strings.HasPrefix(lower, ".") || strings.HasSuffix(lower, ".") || strings.Contains(lower, "..") {
			return nil, fmt.Errorf("%s needs a domain without empty labels", key)
		}
		matches := func(d string) bool { return d == lower || strings.HasSuffix(d, "."+lower) }
		if key == "from-domain-tree" {
			return func(r *Record) bool { return matches(r.domain) }, nil
		}
		if key == "to-domain-tree" {
			return func(r *Record) bool { return slices.ContainsFunc(r.domains, matches) }, nil
		}
		return func(r *Record) bool {
			return len(r.To) > 0 && len(r.domains) == len(r.To) && !slices.ContainsFunc(r.domains, func(d string) bool { return d != lower })
		}, nil
	case "date-on":
		if _, err := time.Parse(time.DateOnly, value); err != nil {
			return nil, fmt.Errorf("date-on needs YYYY-MM-DD")
		}
		return func(r *Record) bool { return r.calendar("date-day") == value }, nil
	case "hour-range":
		lo, hi, _ := strings.Cut(value, "-")
		a, e := strconv.ParseUint(lo, 10, 8)
		b, f := strconv.ParseUint(hi, 10, 8)
		if e != nil || f != nil || len(lo) > 2 || len(hi) > 2 || a >= b || b > 24 {
			return nil, fmt.Errorf("hour-range needs increasing UTC hours, e.g. 09-17")
		}
		return func(r *Record) bool { h := uint64(r.Date.UTC().Hour()); return !r.Date.IsZero() && a <= h && h < b }, nil
	}
	return numberCondition(key, value)
}
