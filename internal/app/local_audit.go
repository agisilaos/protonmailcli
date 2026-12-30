package app

import (
	"errors"
	"maps"
	"slices"
	"time"

	"strings"

	"protonmailcli/internal/model"
)

func auditNames(path string) []string {
	switch path {
	case "filter list":
		return slices.Sorted(maps.Keys(ruleAudits))
	case "tag list":
		return slices.Sorted(maps.Keys(tagAudits))
	case "filter test":
		names := slices.AppendSeq(slices.Collect(maps.Keys(hitAudits)), maps.Keys(hitGroups))
		slices.Sort(names)
		return names
	}
	return nil
}

type auditResult[T any] struct {
	Source string   `json:"source"`
	Audit  string   `json:"audit"`
	Count  int      `json:"count"`
	IDs    []string `json:"ids"`
	Rows   []T      `json:"rows"`
}

func newAudit[T any](name string) auditResult[T] {
	return auditResult[T]{Source: "local", Audit: name, IDs: []string{}, Rows: []T{}}
}

func (a *auditResult[T]) add(id string, row T) {
	a.IDs = append(a.IDs, id)
	a.Rows = append(a.Rows, row)
	a.Count++
}

type hitAudit struct {
	ID           string `json:"id"`
	Matched      bool   `json:"matched"`
	Field        string `json:"field"`
	Tagged       bool   `json:"tagged"`
	TargetCopies int    `json:"targetCopies"`
	CaseGap      bool   `json:"caseGap"`
	Tags         int    `json:"tags"`
	Recipients   int    `json:"recipients"`
	Draft        string `json:"draft"`
	Timing       string `json:"timing"`
}

// Test the same joined text as apply. A boundary hit needs the separator
// because neither field alone contains the pattern.
func matchField(p textPattern, m model.Message) string {
	if !p.matches(m.Subject, m.Body) {
		return "none"
	}
	subject := p.scan(0, m.Subject) == len(p.query)
	body := p.scan(0, m.Body) == len(p.query)
	switch {
	case subject && body:
		return "both"
	case subject:
		return "subject"
	case body:
		return "body"
	default:
		return "boundary"
	}
}

func inspectHit(st *model.State, id string, m model.Message, f model.Filter, p textPattern) hitAudit {
	field := matchField(p, m)
	h := hitAudit{ID: id, Matched: field != "none", Field: field, Tags: len(m.Tags), Recipients: len(m.To), Draft: "none", Timing: "unknown"}
	if m.DraftID != "" {
		d, ok := st.Drafts[m.DraftID]
		switch {
		case !ok:
			h.Draft = "missing"
		case d.SentAt != nil:
			h.Draft = "sent"
		default:
			h.Draft = "open"
		}
	}
	if !m.SentAt.IsZero() && !f.CreatedAt.IsZero() {
		h.Timing = "since"
		if m.SentAt.Before(f.CreatedAt) {
			h.Timing = "before"
		}
	}
	for _, tag := range m.Tags {
		if tag == f.AddTag {
			h.TargetCopies++
		} else if strings.EqualFold(tag, f.AddTag) {
			h.CaseGap = true
		}
	}
	h.Tagged = h.TargetCopies > 0
	h.CaseGap = !h.Tagged && h.CaseGap
	return h
}

func timeKeys(layout string) func(model.Message, hitAudit) []string {
	return func(m model.Message, _ hitAudit) []string {
		if m.SentAt.IsZero() {
			return nil
		}
		return []string{m.SentAt.UTC().Format(layout)}
	}
}

var hitGroups = map[string]func(model.Message, hitAudit) []string{
	"by-day":       timeKeys(time.DateOnly),
	"by-month":     timeKeys("2006-01"),
	"by-hour":      timeKeys("15"),
	"by-weekday":   timeKeys("Monday"),
	"by-sender":    func(m model.Message, _ hitAudit) []string { return []string{m.From} },
	"by-recipient": func(m model.Message, _ hitAudit) []string { return m.To },
	"by-tag":       func(m model.Message, _ hitAudit) []string { return m.Tags },
	"by-field":     func(_ model.Message, h hitAudit) []string { return []string{h.Field} },
	"by-draft":     func(_ model.Message, h hitAudit) []string { return []string{h.Draft} },
	"by-action": func(_ model.Message, h hitAudit) []string {
		if h.Tagged {
			return []string{"covered"}
		}
		return []string{"pending"}
	},
}

type hitGroup struct {
	Key   string   `json:"key"`
	Count int      `json:"count"`
	IDs   []string `json:"ids"`
}

func auditHits(st *model.State, f model.Filter, name string) any {
	result := newAudit[hitAudit](name)
	group := hitGroups[name]
	buckets := map[string][]string{}
	p := compilePattern(f.Contains)
	matched := 0
	for _, id := range slices.Sorted(maps.Keys(st.Messages)) {
		m := st.Messages[id]
		h := inspectHit(st, id, m, f, p)
		if group == nil {
			if hitAudits[name](h) {
				result.add(id, h)
			}
			continue
		}
		if !h.Matched {
			continue
		}
		matched++
		for _, key := range group(m, h) {
			if key == "" {
				continue
			}
			// Sorted input keeps duplicate keys for this message adjacent within a bucket.
			ids := buckets[key]
			if len(ids) == 0 || ids[len(ids)-1] != id {
				buckets[key] = append(ids, id)
			}
		}
	}
	if group == nil {
		return result
	}
	groups := []hitGroup{}
	for _, key := range slices.Sorted(maps.Keys(buckets)) {
		groups = append(groups, hitGroup{Key: key, Count: len(buckets[key]), IDs: buckets[key]})
	}
	return map[string]any{"source": "local", "audit": name, "matched": matched, "count": len(groups), "groups": groups}
}

// Keep an explicit empty first value distinct from an omitted selector.
type auditFlag struct {
	value string
	set   bool
}

func (a *auditFlag) String() string { return a.value }

func (a *auditFlag) Set(value string) error {
	if a.set {
		return errors.New("--audit may only be specified once")
	}
	a.value, a.set = value, true
	return nil
}
