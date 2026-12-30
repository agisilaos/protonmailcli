package app

import (
	"fmt"
	"time"

	"protonmailcli/internal/model"
)

func localSearch(action, query string, st *model.State) (any, bool, error) {
	if action != "messages" && action != "drafts" {
		return nil, false, cliError{exit: 2, code: "usage_error", msg: "search supports messages|drafts"}
	}
	pattern := compilePattern(query)
	if action == "drafts" {
		out := []model.Draft{}
		for _, d := range st.Drafts {
			if pattern.matchesSearch(d.Subject, d.Body, d.To) {
				out = append(out, d)
			}
		}
		return localSearchDraftsResponse{Drafts: out, Count: len(out)}, false, nil
	}
	out := []model.Message{}
	for _, m := range st.Messages {
		if pattern.matchesSearch(m.Subject, m.Body, m.To) {
			out = append(out, m)
		}
	}
	return localSearchMessagesResponse{Messages: out, Count: len(out)}, false, nil
}

func (r commandRoute) filter(g globalOptions, st *model.State) (any, bool, error) {
	switch r.action {
	case "list":
		filters := make([]model.Filter, 0, len(st.Filters))
		for _, f := range st.Filters {
			filters = append(filters, f)
		}
		filters = r.inventory.rules(filters)
		if name := r.stringFlag("audit"); name != "" {
			return auditRules(st, filters, name), false, nil
		}
		return filterListResponse{Filters: filters, Count: len(filters)}, false, nil
	case "create":
		name := r.stringFlag("name")
		query := r.stringFlag("contains")
		tag := r.stringFlag("add-tag")
		if name == "" || query == "" || tag == "" {
			return nil, false, cliError{exit: 2, code: "validation_error", msg: "--name, --contains and --add-tag are required"}
		}
		if g.dryRun {
			return map[string]any{
				"action": "filter.create", "wouldCreate": true, "source": "local",
				"filter": map[string]any{"name": name, "contains": query, "addTag": tag},
			}, false, nil
		}
		id := fmt.Sprintf("f_%d", time.Now().UnixNano())
		f := model.Filter{ID: id, Name: name, Contains: query, AddTag: tag, CreatedAt: time.Now().UTC()}
		st.Filters[id] = f
		return filterCreateResponse{Filter: f}, true, nil
	case "delete", "test", "apply":
		id := r.stringFlag("filter-id")
		f, ok := st.Filters[id]
		if !ok {
			return nil, false, cliError{exit: 5, code: "not_found", msg: "filter not found"}
		}
		if r.action == "delete" {
			if !g.dryRun {
				delete(st.Filters, id)
			}
			return filterDeleteResponse{Deleted: true, FilterID: id}, true, nil
		}
		if name := r.stringFlag("audit"); r.action == "test" && name != "" {
			return auditHits(st, f, name), false, nil
		}
		result := runFilter(f, r.action, st.Messages)
		return result, result.Changed > 0, nil
	default:
		return nil, false, cliError{exit: 2, code: "usage_error", msg: "unknown filter action: " + r.action}
	}
}
