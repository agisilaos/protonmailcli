package mailview

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

type predicate func(*Record) bool

func (p *Plan) matches(r *Record) bool {
	for _, fn := range p.all {
		if !fn(r) {
			return false
		}
	}
	for _, fn := range p.excluded {
		if fn(r) {
			return false
		}
	}
	for _, fn := range p.anyOf {
		if fn(r) {
			return true
		}
	}
	return len(p.anyOf) == 0
}

func (s Scope) keys() []string {
	names := strings.Fields("has-url has-line to-is to-domain subject plus-to body subject-regex body-regex to-regex tag tag-regex has-link no-subject no-body max-line-over duplicate-to multi-domain min-tags undated min-to max-to min-bytes max-bytes weekday date-since date-before min-lines quoted")
	if s.sender() {
		names = append(names, strings.Fields("from-is participant from-domain from-name from-regex self-copy no-from external")...)
	}
	if !s.Local {
		names = append(names, strings.Fields("message-id in-reply-to references flagged answered seen deleted draft reply missing-message-id uid-max")...)
	} else if s.Drafts {
		names = append(names, strings.Fields("changed-after-send updated-since edited updated-before sent-since")...)
	} else {
		names = append(names, "draft-id")
	}
	names = append(names, s.analysisKeys()...)
	names = append(names, calendarNames(calendarFlags+" "+calendarValues)...)
	for key := range layoutTests {
		names = append(names, key)
	}
	slices.Sort(names)
	return names
}

func has(values []string, value string) bool {
	return slices.ContainsFunc(values, func(v string) bool { return strings.EqualFold(v, value) })
}

var switches = map[string]predicate{
	"reply-subject":   func(r *Record) bool { return r.subjectKind() == "reply" },
	"forward-subject": func(r *Record) bool { return r.subjectKind() == "forward" },
	"subject-number":  func(r *Record) bool { return strings.IndexFunc(r.Subject, unicode.IsDigit) >= 0 },
	"has-signature":   func(r *Record) bool { return r.stats().signature },
	"has-question":    func(r *Record) bool { return strings.Contains(r.Body, "?") },
	"has-list":        func(r *Record) bool { return r.stats().list },
	"has-code":        func(r *Record) bool { return r.stats().code },
	"named-sender":    func(r *Record) bool { return strings.TrimSpace(r.name) != "" },
	"weekend":         func(r *Record) bool { return r.calendar("day-kind") == "weekend" },
	"plus-to": func(r *Record) bool {
		return slices.ContainsFunc(r.recipients, func(a string) bool {
			i := strings.LastIndexByte(a, '@')
			return i > 0 && strings.Contains(a[:i], "+")
		})
	},
	"self-copy": func(r *Record) bool { return r.sender != "" && has(r.recipients, r.sender) },
	"has-link": func(r *Record) bool {
		body := Fold(r.Body)
		return strings.Contains(body, "http://") || strings.Contains(body, "https://")
	},
	"flagged":  flagged("Flagged"),
	"answered": flagged("Answered"),
	"seen":     flagged("Seen"),
	"deleted":  flagged("Deleted"),
	"draft":    flagged("Draft"),
	"reply": func(r *Record) bool {
		return strings.TrimSpace(r.InReplyTo) != "" || strings.TrimSpace(r.References) != ""
	},
	"missing-message-id": func(r *Record) bool { return strings.TrimSpace(r.MessageID) == "" },
	"no-subject":         func(r *Record) bool { return strings.TrimSpace(r.Subject) == "" },
	"no-body":            func(r *Record) bool { return strings.TrimSpace(r.Body) == "" },
	"no-from":            func(r *Record) bool { return strings.TrimSpace(r.From) == "" },
	"duplicate-to":       func(r *Record) bool { return len(unique(r.recipients)) < len(r.recipients) },
	"multi-domain":       func(r *Record) bool { return len(unique(r.domains)) > 1 },
	"changed-after-send": func(r *Record) bool { return !r.Sent.IsZero() && r.Updated.After(r.Sent) },
	"edited":             func(r *Record) bool { return !r.Date.IsZero() && r.Updated.After(r.Date) },
	"undated":            func(r *Record) bool { return r.Date.IsZero() },
	"external": func(r *Record) bool {
		return r.domain != "" && slices.ContainsFunc(r.domains, func(d string) bool { return d != r.domain })
	},
	"quoted": func(r *Record) bool { return strings.HasPrefix(r.Body, ">") || strings.Contains(r.Body, "\n>") },
}

func flagged(name string) predicate { return func(r *Record) bool { return has(r.Flags, "\\"+name) } }

func (s Scope) compile(input string) (predicate, error) {
	key, value, provided := strings.Cut(input, "=")
	if !slices.Contains(s.keys(), key) {
		return nil, fmt.Errorf("unknown or unavailable condition %q", key)
	}
	if isCalendar(key) {
		return calendarPredicate(key, value, provided)
	}
	test := switches[key]
	if test == nil {
		test = layoutTests[key]
	}
	if test != nil {
		if provided {
			return nil, fmt.Errorf("%s takes no value", key)
		}
		return test, nil
	}
	if value == "" {
		return nil, fmt.Errorf("use %s=value with a nonempty value", key)
	}
	if key == "has-url" {
		return hasURL(value)
	}
	if key == "has-line" {
		return hasLine(value)
	}
	if strings.HasSuffix(key, "-regex") {
		re, err := regexp.Compile(value)
		if err != nil {
			return nil, fmt.Errorf("invalid %s: %w", key, err)
		}
		switch key {
		case "from-regex":
			return func(r *Record) bool { return r.sender != "" && re.MatchString(r.sender) }, nil
		case "to-regex":
			return func(r *Record) bool { return slices.ContainsFunc(r.recipients, re.MatchString) }, nil
		case "subject-regex":
			return func(r *Record) bool { return re.MatchString(r.Subject) }, nil
		case "tag-regex":
			return func(r *Record) bool { return slices.ContainsFunc(r.Tags, re.MatchString) }, nil
		case "body-regex":
			return func(r *Record) bool { return re.MatchString(r.Body) }, nil
		}
	}
	lower := Fold(value)
	switch key {
	case "from-is":
		return func(r *Record) bool { return strings.EqualFold(r.sender, value) }, nil
	case "to-is":
		return func(r *Record) bool { return has(r.recipients, value) }, nil
	case "participant":
		return func(r *Record) bool { return strings.EqualFold(r.sender, value) || has(r.recipients, value) }, nil
	case "from-domain":
		return func(r *Record) bool { return r.domain == lower }, nil
	case "to-domain":
		return func(r *Record) bool { return slices.Contains(r.domains, lower) }, nil
	case "subject":
		return func(r *Record) bool { return strings.Contains(Fold(r.Subject), lower) }, nil
	case "from-name":
		return func(r *Record) bool { return strings.Contains(Fold(r.name), lower) }, nil
	case "body":
		return func(r *Record) bool { return strings.Contains(Fold(r.Body), lower) }, nil
	case "tag":
		return func(r *Record) bool { return has(r.Tags, value) }, nil
	case "draft-id":
		return func(r *Record) bool { return r.DraftID == value }, nil
	case "message-id":
		return func(r *Record) bool { return r.MessageID == value }, nil
	case "in-reply-to":
		return func(r *Record) bool { return slices.Contains(strings.Fields(r.InReplyTo), value) }, nil
	case "references":
		return func(r *Record) bool { return slices.Contains(strings.Fields(r.References), value) }, nil
	case "weekday":
		for d := time.Sunday; d <= time.Saturday; d++ {
			if strings.EqualFold(d.String(), value) {
				return func(r *Record) bool { return !r.Date.IsZero() && r.Date.UTC().Weekday() == d }, nil
			}
		}
		return nil, fmt.Errorf("weekday needs a full English day name")
	case "date-since", "date-before", "updated-since", "updated-before", "sent-since":
		return timeCondition(key, value)
	default:
		return analysisCondition(key, value)
	}
}

// time.Parse alone also accepts single-digit hours, comma fractions and
// offsets such as +00:60. Check the timestamp shape before parsing dates.
var timestampShape = regexp.MustCompile(`^\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d(\.\d{1,9})?(Z|[+-]([01]\d|2[0-3]):[0-5]\d)$`)

func timeCondition(key, value string) (predicate, error) {
	bound, err := time.Parse(time.DateOnly, value)
	if err != nil && timestampShape.MatchString(value) {
		bound, err = time.Parse(time.RFC3339, value)
	}
	if err != nil {
		return nil, fmt.Errorf("%s needs YYYY-MM-DD or RFC3339", key)
	}
	return func(r *Record) bool {
		t := r.Date
		if strings.HasPrefix(key, "updated-") {
			t = r.Updated
		}
		if key == "sent-since" {
			t = r.Sent
		}
		return !t.IsZero() && t.Before(bound) == strings.HasSuffix(key, "-before")
	}, nil
}

func numberCondition(key, value string) (predicate, error) {
	n, err := strconv.ParseUint(value, 10, 32)
	if err != nil || key == "uid-max" && n == 0 {
		return nil, fmt.Errorf("%s needs a nonnegative integer (UIDs start at 1)", key)
	}
	switch key {
	case "subject-over":
		return func(r *Record) bool { return uint64(utf8.RuneCountInString(r.Subject)) > n }, nil
	case "min-words":
		return func(r *Record) bool { return uint64(r.stats().words) >= n }, nil
	case "max-words":
		return func(r *Record) bool { return uint64(r.stats().words) <= n }, nil
	case "max-lines":
		return func(r *Record) bool { return uint64(r.stats().lines) <= n }, nil
	case "min-domains":
		return func(r *Record) bool { return uint64(len(unique(r.domains))) >= n }, nil
	case "max-tags":
		return func(r *Record) bool { return uint64(r.tagCount) <= n }, nil
	case "min-to":
		return func(r *Record) bool { return uint64(len(r.To)) >= n }, nil
	case "max-to":
		return func(r *Record) bool { return uint64(len(r.To)) <= n }, nil
	case "min-bytes":
		return func(r *Record) bool { return uint64(len(r.Body)) >= n }, nil
	case "max-bytes":
		return func(r *Record) bool { return uint64(len(r.Body)) <= n }, nil
	case "min-tags":
		return func(r *Record) bool { return uint64(r.tagCount) >= n }, nil
	case "min-lines":
		return func(r *Record) bool { return uint64(len(lines(r.Body))) >= n }, nil
	case "max-line-over":
		return func(r *Record) bool {
			return slices.ContainsFunc(lines(r.Body), func(l string) bool { return uint64(utf8.RuneCountInString(l)) > n })
		}, nil
	case "uid-max":
		return func(r *Record) bool {
			uid, err := strconv.ParseUint(r.UID, 10, 32)
			return err == nil && uid > 0 && uid <= n
		}, nil
	}
	return nil, fmt.Errorf("invalid condition %q", key)
}
