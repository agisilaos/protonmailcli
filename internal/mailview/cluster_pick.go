package mailview

type selection struct {
	dated    bool
	oldest   bool
	eligible predicate
	score    func(*Record) int
}

func latestWhen(test predicate) selection { return selection{dated: true, eligible: test} }

var selections = map[string]selection{
	"newest":            {dated: true},
	"oldest":            {dated: true, oldest: true},
	"largest":           {score: func(r *Record) int { return len(r.Body) }},
	"smallest":          {score: func(r *Record) int { return -len(r.Body) }},
	"most-words":        {score: func(r *Record) int { return r.stats().words }},
	"fewest-words":      {score: func(r *Record) int { return -r.stats().words }},
	"most-lines":        {score: func(r *Record) int { return r.stats().lines }},
	"most-recipients":   {score: func(r *Record) int { return len(unique(r.recipients)) }},
	"fewest-recipients": {score: func(r *Record) int { return -len(unique(r.recipients)) }},
	"most-tags":         {score: func(r *Record) int { return r.tagCount }},
	"most-domains":      {score: func(r *Record) int { return len(unique(r.domains)) }},
	"most-questions":    {score: func(r *Record) int { return r.layout().questions }},
	"least-quoted":      {score: func(r *Record) int { return -r.stats().quoted }},
	"latest-reply":      latestWhen(switches["reply-subject"]),
	"first-original":    {dated: true, oldest: true, eligible: func(r *Record) bool { return r.subjectKind() == "original" }},
	"latest-forward":    latestWhen(switches["forward-subject"]),
	"latest-question":   latestWhen(switches["has-question"]),
	"latest-untagged":   latestWhen(func(r *Record) bool { return r.tagCount == 0 }),
	"latest-link":       latestWhen(switches["has-link"]),
	"latest-text":       latestWhen(func(r *Record) bool { return !switches["no-body"](r) }),
}

func (p *Plan) preferDate(r, prior *Record, oldest bool) bool {
	if r.Date.IsZero() {
		return false
	}
	if prior == nil {
		return true
	}
	if r.Date.Equal(prior.Date) {
		return p.tie(r, prior) < 0
	}
	return r.Date.Before(prior.Date) == oldest
}

func (g *cluster) choose(p *Plan, pick *selection, r *Record) {
	if pick.eligible != nil && !pick.eligible(r) {
		return
	}
	if pick.dated {
		if p.preferDate(r, g.chosen, pick.oldest) {
			g.chosen = r
		}
		return
	}
	score := pick.score(r)
	if g.chosen == nil || score > g.score || score == g.score && p.tie(r, g.chosen) < 0 {
		g.chosen = r
		g.score = score
	}
}
