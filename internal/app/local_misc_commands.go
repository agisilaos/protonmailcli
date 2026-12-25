package app

import (
	"fmt"
	"time"

	"protonmailcli/internal/model"
)

func (a App) cmdSearch(action string, args []string, g globalOptions, st *model.State) (any, bool, error) {
	if action != "messages" && action != "drafts" {
		return nil, false, cliError{exit: 2, code: "usage_error", msg: "search supports messages|drafts"}
	}
	fs, opts := newLocalSearchFlags()
	if helpData, handled, err := parseFlagSetWithHelp(fs, args, g, "search "+action, a.Stdout); err != nil {
		return nil, false, err
	} else if handled {
		return helpData, false, nil
	}
	pattern := compilePattern(opts.query)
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

func (a App) cmdFilter(action string, args []string, g globalOptions, st *model.State) (any, bool, error) {
	switch action {
	case "list":
		filters := make([]model.Filter, 0, len(st.Filters))
		for _, f := range st.Filters {
			filters = append(filters, f)
		}
		return filterListResponse{Filters: filters, Count: len(filters)}, false, nil
	case "create":
		fs, opts := newLocalFilterCreateFlags()
		if helpData, handled, err := parseFlagSetWithHelp(fs, args, g, "filter create", a.Stdout); err != nil {
			return nil, false, err
		} else if handled {
			return helpData, false, nil
		}
		if opts.name == "" || opts.containsQ == "" || opts.addTag == "" {
			return nil, false, cliError{exit: 2, code: "validation_error", msg: "--name, --contains and --add-tag are required"}
		}
		if g.dryRun {
			return map[string]any{
				"action": "filter.create", "wouldCreate": true, "source": "local",
				"filter": map[string]any{"name": opts.name, "contains": opts.containsQ, "addTag": opts.addTag},
			}, false, nil
		}
		id := fmt.Sprintf("f_%d", time.Now().UnixNano())
		f := model.Filter{ID: id, Name: opts.name, Contains: opts.containsQ, AddTag: opts.addTag, CreatedAt: time.Now().UTC()}
		st.Filters[id] = f
		return filterCreateResponse{Filter: f}, true, nil
	case "delete":
		fs, opts := newLocalFilterDeleteFlags()
		if helpData, handled, err := parseFlagSetWithHelp(fs, args, g, "filter delete", a.Stdout); err != nil {
			return nil, false, err
		} else if handled {
			return helpData, false, nil
		}
		if _, ok := st.Filters[opts.id]; !ok {
			return nil, false, cliError{exit: 5, code: "not_found", msg: "filter not found"}
		}
		if !g.dryRun {
			delete(st.Filters, opts.id)
		}
		return filterDeleteResponse{Deleted: true, FilterID: opts.id}, true, nil
	case "test", "apply":
		fs, opts := newLocalFilterTestApplyFlags()
		if helpData, handled, err := parseFlagSetWithHelp(fs, args, g, "filter "+action, a.Stdout); err != nil {
			return nil, false, err
		} else if handled {
			return helpData, false, nil
		}
		f, ok := st.Filters[opts.id]
		if !ok {
			return nil, false, cliError{exit: 5, code: "not_found", msg: "filter not found"}
		}
		result := runFilter(f, action, st.Messages)
		return result, result.Changed > 0, nil
	default:
		return nil, false, cliError{exit: 2, code: "usage_error", msg: "unknown filter action: " + action}
	}
}
