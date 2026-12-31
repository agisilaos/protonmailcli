package mailview

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

func (p *Plan) configureGroups(o *Options, set map[string]bool) error {
	p.groupRank = -1
	if !o.hasGroupTests() && !set["max-count"] && !set["group-order"] && !set["group-fields"] {
		return nil
	}
	if p.report == "" || p.report == "summary" || p.report == "count" {
		return fmt.Errorf("group options require a grouped --report")
	}
	if set["max-count"] && o.maximum < p.minimum {
		return fmt.Errorf("--max-count must be at least --min-count")
	}
	p.maximum = o.maximum

	if set["group-fields"] {
		valid := groupColumns()
		for key := range strings.SplitSeq(o.groupFields, ",") {
			key = strings.TrimSpace(key)
			if !slices.Contains(valid, key) || slices.Contains(p.groupFields, key) {
				return fmt.Errorf("unknown or repeated group field %q", key)
			}
			p.groupFields = append(p.groupFields, key)
		}
	}
	for _, set := range []struct {
		name  string
		specs []string
		dest  *[]groupTest
	}{
		{"group-match", o.groupAll, &p.groupFilters.all}, {"group-any", o.groupAny, &p.groupFilters.anyOf}, {"group-exclude", o.groupExclude, &p.groupFilters.exclude},
	} {
		for _, spec := range set.specs {
			test, err := p.groupTest(spec)
			if err != nil {
				return fmt.Errorf("--%s: %w", set.name, err)
			}
			*set.dest = append(*set.dest, test)
		}
	}
	return p.configureGroupOrder(o.groupOrder)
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
	if val := r.calendar(key); val != "" {
		return val
	}
	return r.insightGroup(key)
}
