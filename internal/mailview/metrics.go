package mailview

import (
	"maps"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

// Compute each contribution once per message, even when grouping a message
// under several tags or recipients. Only distinct metrics allocate sets.
type measure func(*Record) int

func countWhere(test predicate) measure {
	return func(r *Record) int {
		if test(r) {
			return 1
		}
		return 0
	}
}

var measures = map[string]measure{
	"bytes":              func(r *Record) int { return len(r.Body) },
	"words":              func(r *Record) int { return r.stats().words },
	"recipients":         func(r *Record) int { return len(r.To) },
	"max-bytes":          func(r *Record) int { return len(r.Body) },
	"quoted-lines":       func(r *Record) int { return r.stats().quoted },
	"missing-subject":    countWhere(switches["no-subject"]),
	"lines":              func(r *Record) int { return r.stats().lines },
	"characters":         func(r *Record) int { return r.stats().characters },
	"blank-lines":        func(r *Record) int { return r.stats().blank },
	"subject-words":      func(r *Record) int { return wordCount(r.Subject) },
	"subject-characters": func(r *Record) int { return utf8.RuneCountInString(r.Subject) },
	"tag-uses":           func(r *Record) int { return r.tagCount },
	"recipient-domains":  func(r *Record) int { return len(unique(r.domains)) },
	"recipient-repeats":  func(r *Record) int { return len(r.recipients) - len(unique(r.recipients)) },
	"max-words":          func(r *Record) int { return r.stats().words },
	"max-lines":          func(r *Record) int { return r.stats().lines },
	"max-line-length":    func(r *Record) int { return r.stats().longest },
	"max-subject-length": func(r *Record) int { return utf8.RuneCountInString(r.Subject) },
	"max-recipients":     func(r *Record) int { return len(r.To) },
	"max-tags":           func(r *Record) int { return r.tagCount },
	"max-quote-depth":    func(r *Record) int { return r.layout().depth },
	"min-bytes":          func(r *Record) int { return len(r.Body) },
	"undated":            countWhere(switches["undated"]),
	"weekend":            countWhere(switches["weekend"]),
	"missing-body":       countWhere(switches["no-body"]),
	"missing-to":         countWhere(layoutTests["no-to"]),
	"untagged":           countWhere(func(r *Record) bool { return r.tagCount == 0 }),
	"replies":            countWhere(switches["reply-subject"]),
	"forwards":           countWhere(switches["forward-subject"]),
	"multi-domain":       countWhere(switches["multi-domain"]),
	"plus-addressed":     countWhere(func(r *Record) bool { return len(r.plusLabels()) > 0 }),
	"with-links":         countWhere(switches["has-link"]),
	"with-questions":     countWhere(switches["has-question"]),
	"with-lists":         countWhere(switches["has-list"]),
	"with-code":          countWhere(switches["has-code"]),
	"with-signatures":    countWhere(switches["has-signature"]),
	"with-quotes":        countWhere(switches["quoted"]),
	"new-text-lines":     func(r *Record) int { return r.layout().unquoted },
	"max-domains":        func(r *Record) int { return len(unique(r.domains)) },
	"question-lines":     func(r *Record) int { return r.layout().questions },
	"bullet-lines":       func(r *Record) int { return r.layout().bullets },
	"paragraphs":         func(r *Record) int { return r.layout().paragraphs },
	"non-ascii-subjects": countWhere(func(r *Record) bool { return nonASCII(r.Subject) }),
}

var distinctKeys = map[string]func(*Record) string{
	"active-days": func(r *Record) string { return r.calendar("date-day") },
	"active-months": func(r *Record) string {
		if r.Date.IsZero() {
			return ""
		}
		return r.Date.UTC().Format("2006-01")
	},
	"topics": func(r *Record) string { return Fold(r.topic()) },
}

func groupColumns() []string {
	names := slices.Collect(maps.Keys(measures))
	names = slices.AppendSeq(names, maps.Keys(distinctKeys))
	names = append(names, bodyColumns()...)
	names = append(names, "first", "last")
	slices.Sort(names)
	return names
}

type contribution struct {
	number int64
	key    string
}

func (r *Record) measure(fields []string, values []contribution) {
	for i, name := range fields {
		if f := measures[name]; f != nil {
			values[i].number = int64(f(r))
		}
		if f := distinctKeys[name]; f != nil {
			values[i].key = f(r)
		}
	}
}

type aggregate struct {
	number int64
	date   time.Time
	seen   map[string]bool
}

func (a *aggregate) add(name string, v contribution, date time.Time, first bool) {
	switch {
	case name == "first":
		if !date.IsZero() && (a.date.IsZero() || date.Before(a.date)) {
			a.date = date
		}
	case name == "last":
		if !date.IsZero() && (a.date.IsZero() || date.After(a.date)) {
			a.date = date
		}
	case distinctKeys[name] != nil:
		if v.key != "" {
			if a.seen == nil {
				a.seen = map[string]bool{}
			}
			a.seen[v.key] = true
			a.number = int64(len(a.seen))
		}
	case strings.HasPrefix(name, "max-"):
		a.number = max(a.number, v.number)
	case name == "min-bytes":
		if first || v.number < a.number {
			a.number = v.number
		}
	default:
		a.number += v.number
	}
}

type groupTotals []aggregate

func (a groupTotals) row(g group, fields []string) map[string]any {
	result := map[string]any{"key": g.Key, "count": g.Count}
	for i, key := range fields {
		if key == "first" || key == "last" {
			result[key] = stamp(a[i].date)
		} else {
			result[key] = a[i].number
		}
	}
	return result
}
