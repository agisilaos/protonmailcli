package app

import (
	"fmt"
	"sort"
	"time"

	"protonmailcli/internal/model"
)

func (r commandRoute) localTag(g globalOptions, st *model.State) (any, bool, error) {
	switch r.action {
	case "list":
		if name := r.stringFlag("audit"); name != "" {
			return auditTags(st, r.inventory, name), false, nil
		}
		list := make([]string, 0, len(st.Tags))
		for name := range st.Tags {
			list = append(list, name)
		}
		sort.Strings(list)
		list = r.inventory.tags(list)
		return tagListResponse{Tags: list, Count: len(list)}, false, nil
	case "create":
		name := r.stringFlag("name")
		if name == "" {
			return nil, false, cliError{exit: 2, code: "validation_error", msg: "--name required"}
		}
		id := st.Tags[name]
		changed := false
		if id == "" {
			if g.dryRun {
				return map[string]any{
					"action": "tag.create", "wouldCreate": true, "source": "local",
					"tag": tagInfo{Name: name}, "changed": true,
				}, false, nil
			}
			id = fmt.Sprintf("t_%d", time.Now().UnixNano())
			st.Tags[name] = id
			changed = true
		}
		return tagCreateResponse{Tag: tagInfo{ID: id, Name: name}, Changed: changed}, changed, nil
	case "add", "remove":
		return updateLocalTag(st, r.stringFlag("message-id"), r.stringFlag("tag"), r.action == "add")
	default:
		return nil, false, cliError{exit: 2, code: "usage_error", msg: "unknown tag action: " + r.action}
	}
}

func updateLocalTag(st *model.State, messageID, tag string, add bool) (any, bool, error) {
	uid, err := parseRequiredUID(messageID, "--message-id")
	if err != nil {
		return nil, false, cliError{exit: 2, code: "validation_error", msg: err.Error()}
	}
	m, ok := st.Messages[uid]
	if !ok {
		return nil, false, cliError{exit: 5, code: "not_found", msg: "message not found"}
	}
	if tag == "" {
		return nil, false, cliError{exit: 2, code: "validation_error", msg: "--tag required"}
	}
	changed := false
	if add {
		if !contains(m.Tags, tag) {
			m.Tags = append(m.Tags, tag)
			changed = true
		}
	} else {
		next := make([]string, 0, len(m.Tags))
		for _, t := range m.Tags {
			if t != tag {
				next = append(next, t)
			} else {
				changed = true
			}
		}
		m.Tags = next
	}
	st.Messages[uid] = m
	return tagUpdateResponse{MessageID: uid, Tag: tag, Changed: changed}, changed, nil
}
