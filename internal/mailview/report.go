package mailview

import (
	"cmp"
	"slices"
	"strings"
	"time"
)

func (s Scope) reports() []string {
	names := strings.Fields("count summary to to-domain tag subject day month weekday hour topic subject-kind subject-length-band word-band size-band line-band quote-status recipient-count domain-count tag-count tag-status recipient-local year quarter iso-week month-day day-kind weekday-hour")
	if s.sender() {
		names = append(names, "contacts", "from", "from-domain", "route", "sender-name", "sender-local")
	}
	if !s.Local {
		names = append(names, "flag", "thread")
	}
	return names
}

type group struct {
	Key   string `json:"key"`
	Count int    `json:"count"`
}

func (p *Plan) summarize(data map[string]any, records []*Record) {
	data["report"] = p.report
	if p.report == "count" {
		return
	}
	if p.report == "summary" {
		var first, last time.Time
		var size, to, blank, undated int
		for _, m := range records {
			size += len(m.Body)
			to += len(m.To)
			if strings.TrimSpace(m.Subject) == "" {
				blank++
			}
			if m.Date.IsZero() {
				undated++
				continue
			}
			if first.IsZero() || m.Date.Before(first) {
				first = m.Date
			}
			if last.IsZero() || m.Date.After(last) {
				last = m.Date
			}
		}
		data["summary"] = map[string]any{"bytes": size, "recipients": to, "missingSubject": blank, "undated": undated, "earliest": stamp(first), "latest": stamp(last)}
		return
	}
	counts := map[string]int{}
	extras := map[string]*aggregate{}
	for _, m := range records {
		seen := map[string]bool{}
		for _, key := range m.groupKeys(p.report) {
			if key != "" && !seen[key] {
				counts[key]++
				if len(p.groupFields) > 0 {
					if extras[key] == nil {
						extras[key] = &aggregate{}
					}
					extras[key].add(m, p.groupFields)
				}
				seen[key] = true
			}
		}
	}
	groups := make([]group, 0, len(counts))
	for k, n := range counts {
		if n >= p.minimum && (p.maximum == 0 || n <= p.maximum) {
			groups = append(groups, group{k, n})
		}
	}
	slices.SortFunc(groups, func(a, b group) int {
		if !p.byKey && a.Count != b.Count {
			return cmp.Compare(b.Count, a.Count)
		}
		return strings.Compare(a.Key, b.Key)
	})
	if p.top > 0 && len(groups) > p.top {
		groups = groups[:p.top]
	}
	if len(p.groupFields) > 0 {
		rows := make([]map[string]any, len(groups))
		for i, g := range groups {
			rows[i] = extras[g.Key].row(g, p.groupFields)
		}
		data["groups"] = rows
		return
	}
	data["groups"] = groups
}

func (r *Record) groupKeys(report string) []string {
	var keys []string
	switch report {
	case "recipient-local":
		for _, local := range r.locals {
			keys = append(keys, Fold(local))
		}
	case "from":
		return []string{Fold(r.sender)}
	case "to", "contacts":
		if report == "contacts" {
			keys = append(keys, Fold(r.sender))
		}
		for _, a := range r.recipients {
			keys = append(keys, Fold(a))
		}
	case "from-domain":
		return []string{r.domain}
	case "to-domain":
		return r.domains
	case "route":
		if r.domain != "" {
			for _, d := range r.domains {
				keys = append(keys, r.domain+" → "+d)
			}
		}
	case "tag":
		for _, tag := range r.Tags {
			keys = append(keys, Fold(tag))
		}
	case "flag":
		for _, flag := range r.Flags {
			if strings.HasPrefix(flag, "\\") {
				keys = append(keys, Fold(flag))
			}
		}
	case "subject":
		return []string{r.Subject}
	case "thread":
		for _, raw := range []string{r.References, r.InReplyTo, r.MessageID} {
			if id := first(strings.Fields(raw)); id != "" {
				return []string{id}
			}
		}
	case "day", "month", "weekday", "hour":
		if !r.Date.IsZero() {
			layout := map[string]string{"day": time.DateOnly, "month": "2006-01", "weekday": "Monday", "hour": "15"}
			return []string{r.Date.UTC().Format(layout[report])}
		}
	default:
		return []string{r.analysisGroup(report)}
	}
	return keys
}
