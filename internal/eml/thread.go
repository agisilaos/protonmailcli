package eml

import (
	"flag"
	"fmt"
	"net/mail"
	"net/url"
	"regexp"
	"strings"
	"time"
)

var bracketed = regexp.MustCompile("\"(?:[^\"\\\\]|\\\\.)*\"|<([^<>[:space:]]+)>")

func angleValues(s string) []string {
	values := []string{}
	for _, m := range bracketed.FindAllStringSubmatch(withoutComments(s), -1) {
		if m[1] != "" {
			values = append(values, m[1])
		}
	}
	return values
}

var replyPrefix = regexp.MustCompile("(?i)^(?:(?:re|fw|fwd):[[:space:]]*)+")
var messageID = regexp.MustCompile("^[^<>@[:space:]]+@[^<>@[:space:]]+$")

func ids(value string) []string {
	out := []string{}
	for _, m := range angleValues(value) {
		if messageID.MatchString(m) {
			out = append(out, m)
		}
	}
	return out
}
func thread(fs *flag.FlagSet) action {
	id := fs.String("id", "", "test for a message ID in this chain")
	return func(m *message) (report, error) {
		topic := replyPrefix.ReplaceAllString(strings.TrimSpace(decode(m.h.Get("Subject"))), "")
		current := ""
		if list := ids(m.h.Get("Message-ID")); len(list) > 0 {
			current = list[0]
		}
		refs := ids(m.h.Get("References"))
		parent := ""
		if replies := ids(m.h.Get("In-Reply-To")); len(replies) > 0 {
			parent = replies[len(replies)-1]
			refs = append(refs, replies...)
		} else if len(refs) > 0 {
			parent = refs[len(refs)-1]
		}
		seen := map[string]bool{}
		chain := []string{}
		for _, v := range refs {
			if !seen[v] && v != current {
				chain = append(chain, v)
			}
			seen[v] = true
		}
		ancestors := len(chain)
		if current != "" {
			chain = append(chain, current)
		}
		root := ""
		if len(chain) > 0 {
			root = chain[0]
		}
		out := report{"topic": topic, "replySubject": strings.TrimSpace("Re: " + topic), "id": current, "parent": parent, "root": root, "selfReference": seen[current], "ancestors": ancestors, "replyReferences": chain}
		if *id != "" {
			key := strings.Trim(*id, "<>")
			out["matches"] = key != "" && (current == key || seen[key])
		}
		if date, err := mail.ParseDate(m.h.Get("Date")); err == nil {
			out["sentUTC"] = date.UTC().Format(time.RFC3339)
			out["unix"] = date.Unix()
		}
		return out, nil
	}
}

const listActions = "unsubscribe subscribe help archive post owner"

func mailtoSubject(query string) string {
	for pair := range strings.SplitSeq(query, "&") {
		name, value, ok := strings.Cut(pair, "=")
		key, err := url.PathUnescape(name)
		if ok && err == nil && strings.EqualFold(key, "subject") {
			if subject, err := url.PathUnescape(value); err == nil {
				return subject
			}
		}
	}
	return ""
}
func lists(fs *flag.FlagSet) (action, func() error) {
	act := fs.String("action", "", listActions)
	scheme := fs.String("scheme", "", "https, http or mailto")
	return func(m *message) (report, error) {
			value := withoutComments(m.h.Get("List-Id"))
			name, id := "", ""
			for _, loc := range bracketed.FindAllStringSubmatchIndex(value, -1) {
				if loc[2] < 0 {
					continue
				}
				name = decode(strings.TrimSpace(value[:loc[0]]))
				id = value[loc[2]:loc[3]]
				break
			}
			links := []report{}
			secure := false
			for _, a := range strings.Fields(listActions) {
				for _, v := range m.h["List-"+strings.ToUpper(a[:1])+a[1:]] {
					for _, match := range angleValues(v) {
						u, err := url.Parse(match)
						if err != nil || u.Scheme == "" || !choice(u.Scheme, "https http mailto") {
							continue
						}
						if u.Scheme != "mailto" && u.Hostname() == "" {
							continue
						}
						if a == "unsubscribe" && u.Scheme == "https" {
							secure = true
						}
						if (*act != "" && *act != a) || (*scheme != "" && *scheme != u.Scheme) {
							continue
						}
						link := report{"action": a, "scheme": u.Scheme, "target": match}
						if u.Scheme == "mailto" {
							link["mailbox"], _ = url.PathUnescape(u.Opaque)
							link["subject"] = mailtoSubject(u.RawQuery)
						}
						links = append(links, link)
					}
				}
			}
			return report{"name": name, "id": id, "links": links, "total": len(links), "postingDisabled": strings.EqualFold(withoutComments(m.h.Get("List-Post")), "NO"), "oneClick": secure && strings.EqualFold(m.h.Get("List-Unsubscribe-Post"), "List-Unsubscribe=One-Click")}, nil
		}, func() error {
			if !choice(*act, listActions) || !choice(*scheme, "https http mailto") {
				return fmt.Errorf("invalid list action or scheme")
			}
			return nil
		}
}
