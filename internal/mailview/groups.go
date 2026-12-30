package mailview

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

const groupColumns = "bytes words recipients first last max-bytes quoted-lines missing-subject"

func (p *Plan) configureGroups(o *Options, set map[string]bool) error {
	if !set["max-count"] && !set["group-order"] && !set["group-fields"] {
		return nil
	}
	if p.report == "" || p.report == "summary" || p.report == "count" {
		return fmt.Errorf("group options require a grouped --report")
	}
	if set["max-count"] && o.maximum < p.minimum {
		return fmt.Errorf("--max-count must be at least --min-count")
	}
	p.maximum = o.maximum
	if o.groupOrder != "key" && o.groupOrder != "count" {
		return fmt.Errorf("--group-order needs count or key")
	}
	p.byKey = o.groupOrder == "key"
	if set["group-fields"] {
		valid := strings.Fields(groupColumns)
		for key := range strings.SplitSeq(o.groupFields, ",") {
			key = strings.TrimSpace(key)
			if !slices.Contains(valid, key) || slices.Contains(p.groupFields, key) {
				return fmt.Errorf("unknown or repeated group field %q", key)
			}
			p.groupFields = append(p.groupFields, key)
		}
	}
	return nil
}

func band(n int, limits ...int) string {
	if n == 0 {
		return "0"
	}
	start := 1
	for _, end := range limits {
		if n <= end {
			return fmt.Sprintf("%d-%d", start, end)
		}
		start = end + 1
	}
	return strconv.Itoa(start) + "+"
}

func (r *Record) analysisGroup(key string) string {
	switch key {
	case "topic":
		return Fold(r.topic())
	case "subject-kind":
		return r.subjectKind()
	case "subject-length-band":
		return band(utf8.RuneCountInString(r.Subject), 40, 80, 120)
	case "word-band":
		return band(r.stats().words, 50, 200, 500)
	case "size-band":
		return band(len(r.Body), 1024, 10240, 102400)
	case "line-band":
		return band(r.stats().lines, 5, 20, 100)
	case "quote-status":
		if r.stats().quoted > 0 {
			return "quoted"
		}
		return "unquoted"
	case "recipient-count":
		return strconv.Itoa(len(r.To))
	case "domain-count":
		return strconv.Itoa(len(unique(r.domains)))
	case "tag-count":
		return strconv.Itoa(r.tagCount)
	case "tag-status":
		if r.tagCount > 0 {
			return "tagged"
		}
		return "untagged"
	case "sender-name":
		return Fold(r.name)
	case "sender-local":
		return Fold(localPart(r.sender))
	}
	return r.calendar(key)
}

type aggregate struct {
	bytes, words, recipients, largest, quoted, blank int64
	first, last                                      time.Time
}

func (a *aggregate) add(r *Record, fields []string) {
	for _, key := range fields {
		switch key {
		case "bytes":
			a.bytes += int64(len(r.Body))
		case "words":
			a.words += int64(r.stats().words)
		case "recipients":
			a.recipients += int64(len(r.To))
		case "first":
			if !r.Date.IsZero() && (a.first.IsZero() || r.Date.Before(a.first)) {
				a.first = r.Date
			}
		case "last":
			if !r.Date.IsZero() && (a.last.IsZero() || r.Date.After(a.last)) {
				a.last = r.Date
			}
		case "max-bytes":
			a.largest = max(a.largest, int64(len(r.Body)))
		case "quoted-lines":
			a.quoted += int64(r.stats().quoted)
		case "missing-subject":
			if strings.TrimSpace(r.Subject) == "" {
				a.blank++
			}
		}
	}
}

func (a *aggregate) row(g group, fields []string) map[string]any {
	result := map[string]any{"key": g.Key, "count": g.Count}
	for _, key := range fields {
		switch key {
		case "bytes":
			result[key] = a.bytes
		case "words":
			result[key] = a.words
		case "recipients":
			result[key] = a.recipients
		case "first":
			result[key] = stamp(a.first)
		case "last":
			result[key] = stamp(a.last)
		case "max-bytes":
			result[key] = a.largest
		case "quoted-lines":
			result[key] = a.quoted
		case "missing-subject":
			result[key] = a.blank
		}
	}
	return result
}
