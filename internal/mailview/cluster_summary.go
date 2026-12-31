package mailview

// The common singleton case needs no per-field maps.
type distinct struct {
	first string
	many  map[string]bool
}

func (d *distinct) add(value string) bool {
	if value == "" {
		return false
	}
	if d.first == "" {
		d.first = value
		return false
	}
	if d.first == value || d.many[value] {
		return true
	}
	if d.many == nil {
		d.many = map[string]bool{}
	}
	d.many[value] = true
	return false
}

func (d distinct) size() int {
	if d.first == "" {
		return 0
	}
	return 1 + len(d.many)
}

type cluster struct {
	anchor, chosen, first, last *Record
	score, count, ordinal       int
	include                     bool

	days, months                            distinct
	senders, senderDomains                  distinct
	recipients, recipientDomains, audiences distinct
	tagSets, tags, subjects, topics, bodies distinct
	content                                 map[pair]bool
	firstContent                            pair
	duplicateBody, duplicateContent         bool

	dated, withSender, withAudience    int
	bytes, words                       int64
	replies, forwards, originals       int
	questions, links, untagged, quoted int
}

func (g *cluster) observe(p *Plan, r *Record) {
	if p.preferDate(r, g.first, true) {
		g.first = r
	}
	if p.preferDate(r, g.last, false) {
		g.last = r
	}
	if !r.Date.IsZero() {
		g.dated++
	}
	g.days.add(dayKey(r))
	g.months.add(monthKey(r))
	if r.sender != "" {
		g.withSender++
	}
	g.senders.add(senderKey(r))
	g.senderDomains.add(r.domain)
	if audience := audienceKey(r); audience != "" {
		g.withAudience++
		g.audiences.add(audience)
		for _, v := range r.recipients {
			g.recipients.add(Fold(v))
		}
		for _, v := range r.domains {
			g.recipientDomains.add(v)
		}
	}
	if r.tagCount == 0 {
		g.untagged++
	}
	g.tagSets.add(setKey(r.Tags))
	for _, tag := range r.Tags {
		g.tags.add(Fold(tag))
	}
	g.subjects.add(r.Subject)
	g.topics.add(foldedTopic(r))
	if g.bodies.add(r.Body) {
		g.duplicateBody = true
	}
	if r.Subject != "" && r.Body != "" {
		key := pair{r.Subject, r.Body}
		switch {
		case g.firstContent.left == "":
			g.firstContent = key
		case key == g.firstContent || g.content[key]:
			g.duplicateContent = true
		default:
			if g.content == nil {
				g.content = map[pair]bool{}
			}
			g.content[key] = true
		}
	}
	g.bytes += int64(len(r.Body))
	g.words += int64(r.stats().words)
	switch r.subjectKind() {
	case "reply":
		g.replies++
	case "forward":
		g.forwards++
	case "original":
		g.originals++
	}
	if switches["has-question"](r) {
		g.questions++
	}
	if switches["has-link"](r) {
		g.links++
	}
	if switches["quoted"](r) {
		g.quoted++
	}
}

var commonTests = map[string]func(*cluster) bool{
	"repeated":          func(g *cluster) bool { return g.count > 1 },
	"singleton":         func(g *cluster) bool { return g.count == 1 },
	"multi-day":         func(g *cluster) bool { return g.days.size() > 1 },
	"multi-month":       func(g *cluster) bool { return g.months.size() > 1 },
	"same-day":          func(g *cluster) bool { return g.count > 1 && g.dated == g.count && g.days.size() == 1 },
	"changed-audience":  func(g *cluster) bool { return g.audiences.size() > 1 },
	"shared-audience":   func(g *cluster) bool { return g.count > 1 && g.withAudience == g.count && g.audiences.size() == 1 },
	"mixed-tags":        func(g *cluster) bool { return g.untagged > 0 && g.untagged < g.count },
	"tag-changes":       func(g *cluster) bool { return g.tagSets.size() > 1 || g.untagged > 0 && g.untagged < g.count },
	"duplicate-body":    func(g *cluster) bool { return g.duplicateBody },
	"duplicate-content": func(g *cluster) bool { return g.duplicateContent },
	"varied-bodies":     func(g *cluster) bool { return g.bodies.size() > 1 },
	"varied-subjects":   func(g *cluster) bool { return g.subjects.size() > 1 },
	"has-reply":         func(g *cluster) bool { return g.replies > 0 },
	"has-forward":       func(g *cluster) bool { return g.forwards > 0 },
	"has-original":      func(g *cluster) bool { return g.originals > 0 },
	"has-question":      func(g *cluster) bool { return g.questions > 0 },
	"has-link":          func(g *cluster) bool { return g.links > 0 },
	"has-quote":         func(g *cluster) bool { return g.quoted > 0 },
	"latest-question":   func(g *cluster) bool { return g.last != nil && switches["has-question"](g.last) },
	"latest-untagged":   func(g *cluster) bool { return g.last != nil && g.last.tagCount == 0 },
	"latest-reply":      func(g *cluster) bool { return g.last != nil && switches["reply-subject"](g.last) },
}

var senderTests = map[string]func(*cluster) bool{
	"multiple-senders": func(g *cluster) bool { return g.senders.size() > 1 },
	"multiple-domains": func(g *cluster) bool { return g.senderDomains.size() > 1 },
	"shared-sender":    func(g *cluster) bool { return g.count > 1 && g.withSender == g.count && g.senders.size() == 1 },
}

func memberID(r *Record) string {
	if r == nil {
		return ""
	}
	return r.ID
}
func memberDate(r *Record) string {
	if r == nil {
		return ""
	}
	return stamp(r.Date)
}

var clusterColumns = map[string]func(*cluster) any{
	"cluster-id":                func(g *cluster) any { return g.anchor.ID },
	"cluster-count":             func(g *cluster) any { return g.count },
	"cluster-first-id":          func(g *cluster) any { return memberID(g.first) },
	"cluster-last-id":           func(g *cluster) any { return memberID(g.last) },
	"cluster-first":             func(g *cluster) any { return memberDate(g.first) },
	"cluster-last":              func(g *cluster) any { return memberDate(g.last) },
	"cluster-days":              func(g *cluster) any { return g.days.size() },
	"cluster-months":            func(g *cluster) any { return g.months.size() },
	"cluster-senders":           func(g *cluster) any { return g.senders.size() },
	"cluster-sender-domains":    func(g *cluster) any { return g.senderDomains.size() },
	"cluster-recipients":        func(g *cluster) any { return g.recipients.size() },
	"cluster-recipient-domains": func(g *cluster) any { return g.recipientDomains.size() },
	"cluster-audiences":         func(g *cluster) any { return g.audiences.size() },
	"cluster-tags":              func(g *cluster) any { return g.tags.size() },
	"cluster-subjects":          func(g *cluster) any { return g.subjects.size() },
	"cluster-topics":            func(g *cluster) any { return g.topics.size() },
	"cluster-bodies":            func(g *cluster) any { return g.bodies.size() },
	"cluster-bytes":             func(g *cluster) any { return g.bytes },
	"cluster-words":             func(g *cluster) any { return g.words },
	"cluster-replies":           func(g *cluster) any { return g.replies },
	"cluster-forwards":          func(g *cluster) any { return g.forwards },
	"cluster-questions":         func(g *cluster) any { return g.questions },
	"cluster-links":             func(g *cluster) any { return g.links },
	"cluster-untagged":          func(g *cluster) any { return g.untagged },
	"cluster-quoted":            func(g *cluster) any { return g.quoted },
}
