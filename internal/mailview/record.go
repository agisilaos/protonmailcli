package mailview

import (
	"net/mail"
	"strings"
	"time"
	"unicode"
)

// Record contains only the fields available on read commands. Date is the
// decoded Date header, local send time or local draft creation time.
type Record struct {
	civilTime                        civil
	dateSource                       string
	cluster                          *cluster
	ToUnparsed                       bool `json:"-"`
	tagCount                         int
	matchLines                       *lineIndex
	statsCache                       *bodyStats
	layoutCache                      *layoutStats
	firstDomain                      string
	locals                           []string
	sortText                         string
	sortNumber                       int
	ID, UID, DraftID                 string
	From, Subject, Body              string
	To, Tags, Flags                  []string
	Date, Updated, Sent              time.Time
	MessageID, InReplyTo, References string
	sender, name, domain             string
	recipients, domains              []string
}

func (r *Record) prepare(local bool) {
	// Group reports skip empty keys. Match that convention for counts
	// without removing any raw tag from a projected record.
	r.cluster = nil
	r.tagCount = 0
	r.statsCache = nil
	r.layoutCache = nil
	r.firstDomain = ""
	r.locals = nil
	for _, tag := range unique(r.Tags) {
		if tag != "" {
			r.tagCount++
		}
	}
	r.sender, r.name, r.domain = "", "", ""
	r.recipients, r.domains = nil, nil
	if a, err := mail.ParseAddress(r.From); err == nil {
		r.sender, r.name = a.Address, a.Name
		r.domain = addressDomain(a.Address)
	}
	// Bridge already parsed To. Re-parsing its unquoted local parts
	// would lose addresses such as "Crew A"@example.invalid.
	for i, addr := range r.To {
		if local {
			parsed, err := mail.ParseAddress(addr)
			if err != nil {
				r.recipients = append(r.recipients, addr)
				continue
			}
			addr = parsed.Address
		}
		r.recipients = append(r.recipients, addr)
		if d := addressDomain(addr); d != "" {
			if i == 0 {
				r.firstDomain = d
			}
			r.domains = append(r.domains, d)
			r.locals = append(r.locals, localPart(addr))
		}
	}
}

func addressDomain(addr string) string {
	if i := strings.LastIndexByte(addr, '@'); i >= 0 {
		return Fold(addr[i+1:])
	}
	return ""
}

func unique(values []string) []string {
	out := make([]string, 0, len(values))
	seen := make(map[string]bool, len(values))
	for _, v := range values {
		key := Fold(v)
		if !seen[key] {
			seen[key] = true
			out = append(out, v)
		}
	}
	return out
}

func lines(text string) []string {
	if text == "" {
		return []string{}
	}
	return strings.Split(strings.TrimSuffix(strings.ReplaceAll(text, "\r\n", "\n"), "\n"), "\n")
}

func stamp(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.UTC().Format(time.RFC3339Nano)
}

// Fold gives all members of one unicode.SimpleFold cycle the same key,
// preserving the equivalence classes of strings.EqualFold for lookups.
// Prefer lowercase so ASCII report keys stay familiar.
func Fold(s string) string {
	return strings.Map(func(r rune) rune {
		if r < 128 {
			return unicode.ToLower(r)
		}
		next := unicode.SimpleFold(r)
		if next == r {
			return r
		}
		smallest := r
		for ; next != r; next = unicode.SimpleFold(next) {
			smallest = min(smallest, next)
		}
		return unicode.ToLower(smallest)
	}, s)
}
