package mailview

import (
	"slices"
	"strconv"
	"strings"
)

// Pair keys never concatenate user text. Empty components disqualify a row.
type pair struct{ left, right string }
type clusterKey func(*Record) pair
type component func(*Record) string

func singleKey(f component) clusterKey {
	return func(r *Record) pair { return pair{left: f(r)} }
}

func compoundKey(a, b component) clusterKey {
	return func(r *Record) pair {
		x, y := a(r), b(r)
		if x == "" || y == "" {
			return pair{}
		}
		return pair{x, y}
	}
}

// Length prefixes distinguish sets even when values contain separators.
func setKey(values []string) string {
	parts := make([]string, 0, len(values))
	for _, v := range values {
		if v != "" {
			parts = append(parts, Fold(v))
		}
	}
	slices.Sort(parts)
	var key strings.Builder
	for _, part := range slices.Compact(parts) {
		key.WriteString(strconv.Itoa(len(part)))
		key.WriteByte(':')
		key.WriteString(part)
	}
	return key.String()
}

func audienceKey(r *Record) string {
	if len(r.domains) != len(r.To) || r.ToUnparsed {
		return ""
	}
	return setKey(r.recipients)
}
func domainSet(r *Record) string {
	if len(r.domains) != len(r.To) || r.ToUnparsed {
		return ""
	}
	return setKey(r.domains)
}

func exactSubject(r *Record) string { return r.Subject }
func exactBody(r *Record) string    { return r.Body }
func foldedTopic(r *Record) string  { return Fold(r.topic()) }
func senderKey(r *Record) string    { return Fold(r.sender) }
func senderDomain(r *Record) string { return r.domain }
func dayKey(r *Record) string       { return r.calendar("date-day") }
func weekKey(r *Record) string      { return r.calendar("iso-week") }
func monthKey(r *Record) string {
	if r.Date.IsZero() {
		return ""
	}
	return r.Date.UTC().Format("2006-01")
}

var commonKeys = map[string]clusterKey{
	"subject":          singleKey(exactSubject),
	"folded-subject":   singleKey(func(r *Record) string { return Fold(r.Subject) }),
	"topic":            singleKey(foldedTopic),
	"topic-rest":       singleKey(func(r *Record) string { return r.insightGroup("topic-rest") }),
	"topic-label":      singleKey(func(r *Record) string { return r.insightGroup("topic-label") }),
	"body":             singleKey(exactBody),
	"trimmed-body":     singleKey(func(r *Record) string { return strings.TrimSpace(r.Body) }),
	"content":          compoundKey(exactSubject, exactBody),
	"audience":         singleKey(audienceKey),
	"domains":          singleKey(domainSet),
	"tags":             singleKey(func(r *Record) string { return setKey(r.Tags) }),
	"day":              singleKey(dayKey),
	"week":             singleKey(weekKey),
	"month":            singleKey(monthKey),
	"quarter":          singleKey(func(r *Record) string { return r.calendar("quarter") }),
	"year":             singleKey(func(r *Record) string { return r.calendar("year") }),
	"weekday":          singleKey(func(r *Record) string { return r.calendar("weekday") }),
	"hour":             singleKey(func(r *Record) string { return r.calendar("date-hour") }),
	"topic-day":        compoundKey(foldedTopic, dayKey),
	"topic-week":       compoundKey(foldedTopic, weekKey),
	"topic-month":      compoundKey(foldedTopic, monthKey),
	"topic-audience":   compoundKey(foldedTopic, audienceKey),
	"subject-audience": compoundKey(exactSubject, audienceKey),
	"audience-day":     compoundKey(audienceKey, dayKey),
}
var senderKeys = map[string]clusterKey{
	"sender":        singleKey(senderKey),
	"sender-domain": singleKey(senderDomain),
	"sender-topic":  compoundKey(senderKey, foldedTopic),
	"sender-day":    compoundKey(senderKey, dayKey),
	"sender-body":   compoundKey(senderKey, exactBody),
	"domain-topic":  compoundKey(senderDomain, foldedTopic),
}
