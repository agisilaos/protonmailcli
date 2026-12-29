package mailview

import (
	"net/mail"
	"strings"
	"time"
)

// Record contains only the fields available on read commands. Date is the
// decoded Date header, local send time or local draft creation time.
type Record struct {
	ID, UID, DraftID                 string
	From, Subject, Body              string
	To, Tags, Flags                  []string
	Date, Updated, Sent              time.Time
	MessageID, InReplyTo, References string
	sender, name, domain             string
	recipients, domains              []string
}

func (r *Record) prepare() {
	r.sender, r.name, r.domain = "", "", ""
	r.recipients, r.domains = nil, nil
	if a, err := mail.ParseAddress(r.From); err == nil {
		r.sender, r.name = a.Address, a.Name
		r.domain = addressDomain(a.Address)
	}
	for _, raw := range r.To {
		if a, err := mail.ParseAddress(raw); err == nil {
			r.recipients = append(r.recipients, a.Address)
			if d := addressDomain(a.Address); d != "" {
				r.domains = append(r.domains, d)
			}
		} else {
			// Preserve nonstandard To entries in the local simulator.
			r.recipients = append(r.recipients, raw)
		}
	}
}

func addressDomain(addr string) string {
	if i := strings.LastIndexByte(addr, '@'); i >= 0 {
		return strings.ToLower(addr[i+1:])
	}
	return ""
}

func unique(values []string) []string {
	out := make([]string, 0, len(values))
	seen := make(map[string]bool, len(values))
	for _, v := range values {
		key := strings.ToLower(v)
		if !seen[key] {
			seen[key] = true
			out = append(out, v)
		}
	}
	return out
}

func lines(text string) []string {
	if text == "" {
		return []string{}
	}
	return strings.Split(strings.TrimSuffix(strings.ReplaceAll(text, "\r\n", "\n"), "\n"), "\n")
}

func stamp(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.UTC().Format(time.RFC3339Nano)
}
