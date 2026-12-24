package app

import "protonmailcli/internal/model"

func runFilter(f model.Filter, mode string, messages map[string]model.Message) filterApplyResponse {
	result := filterApplyResponse{FilterID: f.ID, Mode: mode}
	pattern := compilePattern(f.Contains)
	for id, m := range messages {
		if !pattern.matches(m.Subject, m.Body) {
			continue
		}
		result.Matched++
		if mode == "apply" && !contains(m.Tags, f.AddTag) {
			m.Tags = append(m.Tags, f.AddTag)
			messages[id] = m
			result.Changed++
		}
	}
	return result
}
