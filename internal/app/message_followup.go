package app

import (
	"net/mail"
	"slices"
	"strings"

	"protonmailcli/internal/model"
)

func followUpSubject(override, original string) string {
	if trimmed := strings.TrimSpace(override); trimmed != "" {
		return trimmed
	}
	subject := strings.TrimSpace(original)
	if len(subject) >= 3 && strings.EqualFold(subject[:3], "Re:") {
		return subject
	}
	if subject == "" {
		return "Re:"
	}
	return "Re: " + subject
}

func localFollowUpRecipients(msg model.Message, self string) []string {
	if strings.EqualFold(strings.TrimSpace(msg.From), strings.TrimSpace(self)) {
		return append([]string{}, msg.To...)
	}
	if strings.TrimSpace(msg.From) == "" {
		return nil
	}
	return []string{strings.TrimSpace(msg.From)}
}

func normalizeMessageID(v string) string {
	return bracketMessageID(strings.TrimSpace(v))
}

func bracketMessageID(id string) string {
	if id == "" {
		return ""
	}
	if strings.HasPrefix(id, "<") && strings.HasSuffix(id, ">") {
		return id
	}
	return "<" + strings.Trim(id, "<>") + ">"
}

func threadHeaders(messageID, references string) (string, []string) {
	parent := normalizeMessageID(messageID)
	if parent == "" {
		return "", nil
	}

	const linearLimit = 24
	// Estimate capacity from opening brackets, allowing at least three
	// bytes per bracketed ID. Bare IDs can grow the slice as needed.
	hint := min(strings.Count(references, "<"), len(references)/3)
	refs := make([]string, 0, hint+1)
	var seen map[string]struct{}
	scanned := 0
	for field := range strings.FieldsSeq(references) {
		id := bracketMessageID(field)
		if seen == nil {
			scanned++
			if scanned <= linearLimit {
				if !slices.Contains(refs, id) {
					refs = append(refs, id)
				}
				continue
			}
			// A repeated prefix needs only a small index, even on a long thread.
			if len(refs) < linearLimit {
				hint = len(refs)
			}
			seen = make(map[string]struct{}, hint)
			for _, prev := range refs {
				seen[prev] = struct{}{}
			}
		}
		if _, ok := seen[id]; !ok {
			seen[id] = struct{}{}
			refs = append(refs, id)
		}
	}
	if !slices.Contains(refs, parent) {
		refs = append(refs, parent)
	}
	return parent, refs
}

func imapFollowUpRecipients(originalFrom string, originalTo []string, self string) []string {
	if len(originalTo) > 0 {
		if addrs, err := mail.ParseAddressList(originalFrom); err == nil {
			for _, a := range addrs {
				if strings.EqualFold(strings.TrimSpace(a.Address), strings.TrimSpace(self)) {
					return append([]string{}, originalTo...)
				}
			}
		}
	}
	if addrs, err := mail.ParseAddressList(originalFrom); err == nil {
		out := make([]string, 0, len(addrs))
		for _, a := range addrs {
			if strings.TrimSpace(a.Address) != "" {
				out = append(out, strings.TrimSpace(a.Address))
			}
		}
		if len(out) > 0 {
			return out
		}
	}
	if strings.TrimSpace(originalFrom) == "" {
		return nil
	}
	return []string{strings.TrimSpace(originalFrom)}
}
