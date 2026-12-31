package mailview

import (
	"cmp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

func (s Scope) orders() []string {
	keys := strings.Fields("date subject to recipients bytes tags topic subject-length words lines characters longest-line blank-lines quoted-lines distinct-to domain-count weekday hour first-line cluster")
	if s.sender() {
		keys = append(keys, "from", "sender-name", "sender-domain")
	}
	if s.Local && s.Drafts {
		keys = append(keys, "updated")
	}
	return append(keys, calendarNames(calendarOrders)...)
}

func first(list []string) string {
	if len(list) == 0 {
		return ""
	}
	return list[0]
}

// Cache computed keys before sorting to avoid rescanning long bodies.
func (r *Record) prepareOrder(key string) {
	r.sortText, r.sortNumber = "", 0
	if isCalendar(key) {
		if !r.Date.IsZero() {
			c := r.civilTime
			switch key {
			case "cal-offset":
				r.sortNumber = c.offset()
			case "cal-date":
				r.sortNumber = c.Year()*10000 + int(c.Month())*100 + c.Day()
			case "cal-clock":
				r.sortNumber = c.minute()*60 + c.Second()
			default:
				r.sortNumber = c.field(strings.TrimPrefix(key, "cal-")).(int)
			}
		}
		return
	}
	switch key {
	case "", "cluster", "date", "updated", "subject", "from", "to", "recipients", "bytes", "tags":
		return
	case "weekday":
		r.sortNumber = (int(r.Date.UTC().Weekday()) + 6) % 7
	case "hour":
		r.sortNumber = r.Date.UTC().Hour()
	default:
		switch v := r.derived(key).(type) {
		case int:
			r.sortNumber = v
		case string:
			r.sortText = Fold(v)
		}
	}
}

func (p *Plan) compare(a, b *Record) int {
	order := 0
	switch p.order {
	case "cluster":
		order = cmp.Or(p.tie(a.cluster.anchor, b.cluster.anchor), cmp.Compare(a.cluster.ordinal, b.cluster.ordinal))
	case "date", "updated":
		x, y := a.Date, b.Date
		if p.order == "updated" {
			x, y = a.Updated, b.Updated
		}
		if x.IsZero() != y.IsZero() {
			if x.IsZero() {
				return 1
			}
			return -1
		}
		order = x.Compare(y)
	case "subject":
		order = strings.Compare(Fold(a.Subject), Fold(b.Subject))
	case "from":
		order = strings.Compare(Fold(a.sender), Fold(b.sender))
	case "to":
		order = strings.Compare(Fold(first(a.recipients)), Fold(first(b.recipients)))
	case "recipients":
		order = cmp.Compare(len(a.To), len(b.To))
	case "bytes":
		order = cmp.Compare(len(a.Body), len(b.Body))
	case "tags":
		order = cmp.Compare(a.tagCount, b.tagCount)
	default:
		if (p.order == "weekday" || p.order == "hour" || isCalendar(p.order)) && a.Date.IsZero() != b.Date.IsZero() {
			if a.Date.IsZero() {
				return 1
			}
			return -1
		}
		order = cmp.Or(cmp.Compare(a.sortNumber, b.sortNumber), strings.Compare(a.sortText, b.sortText))
	}
	if order != 0 {
		if p.reverse {
			return -order
		}
		return order
	}
	return p.tie(a, b)
}

func (p *Plan) tie(a, b *Record) int {
	if p.scope.Local {
		return strings.Compare(a.ID, b.ID)
	}
	x, _ := strconv.ParseUint(a.UID, 10, 32)
	y, _ := strconv.ParseUint(b.UID, 10, 32)
	return cmp.Compare(y, x)
}

// Run consumes a private slice of decoded records. It never changes the
// underlying message, tag or address slices owned by the caller.
func (p *Plan) Run(records []Record, mailbox string) map[string]any {
	source := "imap"
	if p.scope.Local {
		source = "local"
	}
	selected := make([]*Record, 0, len(records))
	for i := range records {
		r := &records[i]
		r.prepare(p.scope.Local)
		if p.zone != nil {
			r.civilTime = civil{r.Date.In(p.zone)}
			r.dateSource = "Date"
			if p.scope.Local {
				r.dateSource = "sentAt"
				if p.scope.Drafts {
					r.dateSource = "createdAt"
				}
			}
		}
		matched := p.matches(r)
		r.matchLines = nil // Release the filter index before scanning the next body.
		if matched {
			r.prepareOrder(p.order)
			selected = append(selected, r)
		}
	}
	data := map[string]any{"source": source}
	if p.zone != nil {
		data["calendarZone"] = p.zone.String()
	}
	if p.clusters != nil {
		selected = p.clusterRows(selected, data)
	}
	total := len(selected)
	data["total"] = total
	if mailbox != "" {
		data["mailbox"] = mailbox
	}
	if p.report != "" {
		p.summarize(data, selected)
		return data
	}
	slices.SortStableFunc(selected, p.compare)
	start := min(p.offset, total)
	end := total
	if p.limit > 0 && p.limit < total-start {
		end = start + p.limit
		data["nextCursor"] = strconv.Itoa(end)
	}
	page := selected[start:end]
	data["count"] = len(page)
	data["view"] = p.view
	if p.view == "ids" {
		ids := make([]string, len(page))
		for i, m := range page {
			ids[i] = m.ID
		}
		data["ids"] = ids
	} else {
		rows := make([]map[string]any, len(page))
		for i, m := range page {
			rows[i] = p.project(m)
		}
		data["rows"] = rows
	}
	return data
}

func (s Scope) views() []string {
	keys := strings.Fields("ids envelope full domains addresses lines snippet flags metrics body excerpts links calendar")
	if !s.Local {
		keys = append(keys, "thread")
	}
	return keys
}

func (s Scope) fields() []string {
	fields := append(s.baseFields(), s.columns()...)
	fields = append(fields, calendarFieldNames...)
	if !s.Single {
		fields = append(fields, s.clusterColumns()...)
	}
	return fields
}
func (s Scope) baseFields() []string {
	fields := strings.Fields("id date to subject tags body")
	if s.sender() {
		fields = append(fields, "from")
	}
	if !s.Local {
		fields = append(fields, "uid", "flags", "message-id", "in-reply-to", "references")
	} else if s.Drafts {
		fields = append(fields, "updated", "sent")
	} else {
		fields = append(fields, "draft-id")
	}
	return fields
}

func snippet(body string) string {
	var out strings.Builder
	space := false
	n := 0
	for _, c := range body {
		if unicode.IsSpace(c) {
			space = n > 0
			continue
		}
		if n >= 120 || space && n == 119 {
			out.WriteRune('…')
			break
		}
		if space {
			out.WriteByte(' ')
			n++
			space = false
		}
		out.WriteRune(c)
		n++
	}
	return out.String()
}

func (p *Plan) project(r *Record) map[string]any {
	row := map[string]any{"id": r.ID}
	switch p.view {
	case "calendar":
		for _, key := range calendarFieldNames {
			row[key] = r.calendarField(key)
		}
	case "links":
		return p.links.project(r)
	case "excerpts":
		return p.excerpts.project(r)
	case "domains":
		row["toDomains"] = unique(r.domains)
		if p.scope.sender() {
			row["fromDomain"] = r.domain
		}
	case "addresses":
		row["to"] = unique(r.recipients)
		if p.scope.sender() {
			row["from"], row["fromName"] = r.sender, r.name
		}
	case "metrics":
		row["bytes"], row["characters"], row["recipients"], row["lines"] = len(r.Body), utf8.RuneCountInString(r.Body), len(r.To), len(lines(r.Body))
	case "lines":
		row["lines"] = lines(r.Body)
	case "body":
		row["body"] = r.Body
	case "snippet":
		row["snippet"], row["subject"] = snippet(r.Body), r.Subject
	case "flags":
		row["tags"] = list(r.Tags)
		if !p.scope.Local {
			row["flags"] = list(r.Flags)
		}
	case "thread":
		row["message-id"], row["in-reply-to"], row["references"] = r.MessageID, r.InReplyTo, r.References
	case "envelope":
		row["date"], row["subject"], row["to"] = stamp(r.Date), r.Subject, list(r.To)
		if p.scope.sender() {
			row["from"] = r.From
		}
	case "fields", "full":
		fields := p.fields
		if p.view == "full" {
			fields = p.scope.baseFields()
		}
		row = map[string]any{}
		for _, key := range fields {
			row[key] = r.field(key)
		}
	}
	return row
}

func list(v []string) []string {
	if v == nil {
		return []string{}
	}
	return v
}

func (r *Record) field(key string) any {
	if isCalendar(key) {
		return r.calendarField(key)
	}
	switch key {
	case "id":
		return r.ID
	case "uid":
		return r.UID
	case "to":
		return list(r.To)
	case "from":
		return r.From
	case "subject":
		return r.Subject
	case "tags":
		return list(r.Tags)
	case "body":
		return r.Body
	case "date":
		return stamp(r.Date)
	case "updated":
		return stamp(r.Updated)
	case "sent":
		return stamp(r.Sent)
	case "flags":
		return list(r.Flags)
	case "draft-id":
		return r.DraftID
	case "message-id":
		return r.MessageID
	case "in-reply-to":
		return r.InReplyTo
	case "references":
		return r.References
	}
	if field := clusterColumns[key]; field != nil {
		return field(r.cluster)
	}
	return r.derived(key)
}
