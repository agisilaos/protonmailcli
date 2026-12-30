package app

import (
	"maps"
	"slices"
	"strings"

	"protonmailcli/internal/mailview"
	"protonmailcli/internal/model"
)

type tagAudit struct {
	Name           string `json:"name"`
	Registered     bool   `json:"registered"`
	Messages       int    `json:"messages"`
	Drafts         int    `json:"drafts"`
	SentDrafts     int    `json:"sentDrafts"`
	Rules          int    `json:"rules"`
	Solo           int    `json:"solo"`
	DuplicateMail  int    `json:"duplicateMail"`
	DuplicateDraft int    `json:"duplicateDraft"`
	CasePeers      int    `json:"casePeers"`
	CatalogVariant bool   `json:"catalogVariant"`
	SpacePeers     int    `json:"spacePeers"`
	Shared         int    `json:"shared"`
	MailSide       int    `json:"mailSide"`
	DraftSide      int    `json:"draftSide"`
	MissingDraft   int    `json:"missingDraft"`
	Unlinked       int    `json:"unlinked"`
}

type tagIndex map[string]*tagAudit

func (idx tagIndex) entry(tag string) *tagAudit {
	if idx[tag] == nil {
		idx[tag] = &tagAudit{Name: tag}
	}
	return idx[tag]
}

func tagCopies(tags []string) map[string]int {
	counts := map[string]int{}
	for _, tag := range tags {
		counts[tag]++
	}
	return counts
}

func (idx tagIndex) observe(m model.Message, drafts map[string]map[string]int) {
	tags := tagCopies(m.Tags)
	draft, found := drafts[m.DraftID]
	linked := found && m.DraftID != ""
	for tag, n := range tags {
		r := idx.entry(tag)
		r.Messages++
		if n > 1 {
			r.DuplicateMail++
		}
		if len(tags) == 1 {
			r.Solo++
		}
		switch {
		case m.DraftID == "":
			r.Unlinked++
		case !linked:
			r.MissingDraft++
		case draft[tag] > 0:
			r.Shared++
		default:
			r.MailSide++
		}
	}
	if linked {
		for tag := range draft {
			if tags[tag] == 0 {
				idx.entry(tag).DraftSide++
			}
		}
	}
}

func auditTags(st *model.State, opts *inventoryFlags, name string) auditResult[tagAudit] {
	idx := tagIndex{}
	catalog := map[string]int{}
	for tag := range st.Tags {
		idx.entry(tag).Registered = true
		catalog[mailview.Fold(tag)]++
	}
	for _, f := range st.Filters {
		idx.entry(f.AddTag).Rules++
	}
	drafts := map[string]map[string]int{}
	for id, d := range st.Drafts {
		drafts[id] = tagCopies(d.Tags)
		for tag, n := range drafts[id] {
			r := idx.entry(tag)
			r.Drafts++
			if d.SentAt != nil {
				r.SentDrafts++
			}
			if n > 1 {
				r.DuplicateDraft++
			}
		}
	}
	for _, m := range st.Messages {
		idx.observe(m, drafts)
	}
	cases, spaces := map[string]int{}, map[string]int{}
	for tag := range idx {
		cases[mailview.Fold(tag)]++
		spaces[strings.TrimSpace(tag)]++
	}
	result := newAudit[tagAudit](name)
	for _, tag := range opts.tags(slices.Sorted(maps.Keys(idx))) {
		r := idx[tag]
		key := mailview.Fold(tag)
		r.CasePeers = cases[key] - 1
		r.SpacePeers = spaces[strings.TrimSpace(tag)] - 1
		r.CatalogVariant = catalog[key] > 1 || (!r.Registered && catalog[key] > 0)
		if tagAudits[name](*r) {
			result.add(tag, *r)
		}
	}
	return result
}
