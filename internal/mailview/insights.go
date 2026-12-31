package mailview

import (
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

func wordCount(s string) int {
	n := 0
	for range strings.FieldsSeq(s) {
		n++
	}
	return n
}

func (r *Record) weekStart() string {
	if r.Date.IsZero() {
		return ""
	}
	t := r.Date.UTC()
	return t.AddDate(0, 0, -((int(t.Weekday()) + 6) % 7)).Format(time.DateOnly)
}

var insightColumns = map[string]func(*Record) any{
	"subject-words":  func(r *Record) any { return wordCount(r.Subject) },
	"topic-length":   func(r *Record) any { return utf8.RuneCountInString(r.topic()) },
	"prefix-chain":   func(r *Record) any { return r.prefixes() },
	"topic-label":    func(r *Record) any { label, _ := r.label(); return label },
	"topic-rest":     func(r *Record) any { _, rest := r.label(); return rest },
	"first-token":    func(r *Record) any { return r.layout().firstToken },
	"last-token":     func(r *Record) any { return r.layout().lastToken },
	"first-unquoted": func(r *Record) any { return r.layout().firstUnquoted },
	"last-unquoted":  func(r *Record) any { return r.layout().lastUnquoted },
	"quote-depth":    func(r *Record) any { return r.layout().depth },
	"paragraphs":     func(r *Record) any { return r.layout().paragraphs },
	"question-lines": func(r *Record) any { return r.layout().questions },
	"bullet-lines":   func(r *Record) any { return r.layout().bullets },
	"signature-line": func(r *Record) any { return r.layout().signature },
	"longest-word":   func(r *Record) any { return r.layout().longestWord },
	"to-locals":      func(r *Record) any { return unique(r.locals) },
	"plus-labels":    func(r *Record) any { return r.plusLabels() },
	"unique-tags":    func(r *Record) any { return r.distinctTags() },
	"week-start":     func(r *Record) any { return r.weekStart() },
	"minute-of-day": func(r *Record) any {
		if r.Date.IsZero() {
			return nil
		}
		t := r.Date.UTC()
		return t.Hour()*60 + t.Minute()
	},
}

func (r *Record) timeBucket(key string) string {
	if r.Date.IsZero() {
		return ""
	}
	t := r.Date.UTC()
	switch key {
	case "half-year":
		return fmt.Sprintf("%04d-H%d", t.Year(), (t.Month()-1)/6+1)
	case "month-of-year":
		return t.Format("01")
	case "month-week":
		return strconv.Itoa((t.Day()-1)/7 + 1)
	case "hour-block":
		start := t.Hour() / 6 * 6
		return fmt.Sprintf("%02d-%02d", start, start+5)
	}
	return ""
}

func (r *Record) tagParts(leaf bool) []string {
	var keys []string
	for _, tag := range r.Tags {
		parts := tagSegments(tag)
		if len(parts) == 0 {
			continue
		}
		part := parts[0]
		if leaf {
			part = parts[len(parts)-1]
		}
		keys = append(keys, Fold(part))
	}
	return keys
}

func (r *Record) quoteLayout() string {
	b := r.layout()
	switch {
	case b.paragraphs == 0:
		return "empty"
	case b.depth == 0:
		return "unquoted"
	case b.unquoted == 0:
		return "quote-only"
	default:
		return "mixed"
	}
}

func (r *Record) questionSource() string {
	subject, body := strings.Contains(r.Subject, "?"), strings.Contains(r.Body, "?")
	switch {
	case subject && body:
		return "both"
	case subject:
		return "subject"
	case body:
		return "body"
	default:
		return "neither"
	}
}

const insightReports = "topic-label topic-rest prefix-path topic-words tag-root tag-leaf plus-label first-to-domain audience duplicate-status line-endings quote-layout signature-status question-source body-charset week-start half-year month-of-year month-week hour-block"

func (r *Record) insightGroup(key string) string {
	switch key {
	case "topic-label":
		label, _ := r.label()
		return Fold(label)
	case "topic-rest":
		_, rest := r.label()
		return Fold(rest)
	case "prefix-path":
		if chain := r.prefixes(); len(chain) > 0 {
			return strings.Join(chain, "/")
		}
		return "none"
	case "topic-words":
		return strconv.Itoa(wordCount(r.topic()))
	case "first-to-domain":
		return r.firstDomain
	case "audience":
		return r.audience()
	case "duplicate-status":
		if switches["duplicate-to"](r) {
			return "repeated"
		}
		return "unique"
	case "line-endings":
		return r.layout().endings()
	case "quote-layout":
		return r.quoteLayout()
	case "signature-status":
		if r.layout().signature != 0 {
			return "separator"
		}
		return "none"
	case "question-source":
		return r.questionSource()
	case "body-charset":
		if nonASCII(r.Body) {
			return "non-ascii"
		}
		return "ascii"
	case "week-start":
		return r.weekStart()
	}
	return r.timeBucket(key)
}
