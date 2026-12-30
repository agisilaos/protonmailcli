package app

import (
	"strings"

	"protonmailcli/internal/mailview"
	"protonmailcli/internal/model"
)

type ruleAudit struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Target       string `json:"target"`
	Pattern      string `json:"pattern"`
	Registered   bool   `json:"registered"`
	NamePeers    int    `json:"namePeers"`
	PatternPeers int    `json:"patternPeers"`
	ActionPeers  int    `json:"actionPeers"`
	TargetPeers  int    `json:"targetPeers"`
	TargetUses   int    `json:"targetUses"`
	Outside      int    `json:"outside"`
	Matched      int    `json:"matched"`
	Pending      int    `json:"pending"`
	SubjectOnly  int    `json:"subjectOnly"`
	BodyOnly     int    `json:"bodyOnly"`
	Both         int    `json:"both"`
	Boundary     int    `json:"boundary"`
	Older        int    `json:"older"`
	Undated      int    `json:"undated"`
	CaseGap      int    `json:"caseGap"`
	Untagged     int    `json:"untagged"`
	Linked       int    `json:"linked"`
	MissingDraft int    `json:"missingDraft"`
	Total        int    `json:"total"`
}

func (r *ruleAudit) observe(h hitAudit) {
	if h.Tagged {
		r.TargetUses++
	}
	if !h.Matched {
		if h.Tagged {
			r.Outside++
		}
		return
	}
	r.Matched++
	if !h.Tagged {
		r.Pending++
	}
	if h.CaseGap {
		r.CaseGap++
	}
	if h.Tags == 0 {
		r.Untagged++
	}
	if h.Draft != "none" {
		r.Linked++
	}
	if h.Draft == "missing" {
		r.MissingDraft++
	}
	switch h.Timing {
	case "before":
		r.Older++
	case "unknown":
		r.Undated++
	}
	switch h.Field {
	case "subject":
		r.SubjectOnly++
	case "body":
		r.BodyOnly++
	case "both":
		r.Both++
	case "boundary":
		r.Boundary++
	}
}

func auditRules(st *model.State, filters []model.Filter, name string) auditResult[ruleAudit] {
	// Count peers across the entire catalog, even when --query narrows the rows.
	names, patterns, targets := map[string]int{}, map[string]int{}, map[string]int{}
	type action struct{ pattern, target string }
	actions := map[action]int{}
	for _, f := range st.Filters {
		pattern := strings.ToLower(f.Contains)
		names[mailview.Fold(f.Name)]++
		patterns[pattern]++
		targets[f.AddTag]++
		actions[action{pattern, f.AddTag}]++
	}
	result := newAudit[ruleAudit](name)
	for _, f := range filters {
		pattern := strings.ToLower(f.Contains)
		_, registered := st.Tags[f.AddTag]
		r := ruleAudit{
			ID: f.ID, Name: f.Name, Pattern: f.Contains, Target: f.AddTag,
			Registered: registered, Total: len(st.Messages),
			NamePeers:    names[mailview.Fold(f.Name)] - 1,
			PatternPeers: patterns[pattern] - 1,
			TargetPeers:  targets[f.AddTag] - 1,
			ActionPeers:  actions[action{pattern, f.AddTag}] - 1,
		}
		p := compilePattern(f.Contains)
		for id, m := range st.Messages {
			r.observe(inspectHit(st, id, m, f, p))
		}
		if ruleAudits[name](r) {
			result.add(f.ID, r)
		}
	}
	return result
}
