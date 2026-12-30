package eml

import (
	"flag"
	"fmt"

	"net/textproto"
	"strings"
	"unicode"
)

func check(fs *flag.FlagSet) (action, func() error) {
	opts := bindChecklist(fs)
	maxSize := fs.Int("max-attachment", 0, "flag decoded attachments larger than N bytes, zero disables")
	return func(m *message) (report, error) {
			issues := []report{}
			counts := map[string]int{}
			total := 0
			add := func(code, field string) {
				if opts.only != "" && code != opts.only {
					return
				}
				total++
				if opts.counts {
					counts[code]++
					return
				}
				issues = append(issues, report{"code": code, "field": field})
			}
			h := m.h
			if strings.TrimSpace(h.Get("From")) == "" {
				add("missing_from", "From")
			}
			if h.Get("Date") == "" {
				add("missing_date", "Date")
			} else if _, err := mailDate(h.Get("Date")); err != nil {
				add("invalid_date", "Date")
			}
			if id := h.Get("Message-ID"); id == "" {
				add("missing_id", "Message-ID")
			} else if list := ids(id); len(list) != 1 || withoutComments(id) != "<"+list[0]+">" {
				add("invalid_id", "Message-ID")
			}
			if strings.TrimSpace(decode(h.Get("Subject"))) == "" {
				add("empty_subject", "Subject")
			}
			for _, field := range strings.Fields("From Sender Reply-To To Cc Bcc Subject Message-Id Date In-Reply-To References Content-Type") {
				if len(h[field]) > 1 {
					add("duplicate_header", field)
				}
			}
			recipients := map[string]bool{}
			repeated := false
			domains := map[string]bool{}
			hasTo := false
			for _, role := range strings.Fields(fields) {
				list, err := parseContacts(h, role)
				if err != nil {
					add("invalid_address", textproto.CanonicalMIMEHeaderKey(role))
				}
				if role == "from" && len(list) > 1 && h.Get("Sender") == "" {
					add("missing_sender", "Sender")
				}
				if role == "to" || role == "cc" || role == "bcc" {
					for _, c := range list {
						if role == "to" {
							hasTo = true
						}
						domains[foldKey(c.Domain)] = true
						key := foldKey(c.Address)
						repeated = repeated || recipients[key]
						recipients[key] = true
					}
				}
			}
			for _, v := range h["Bcc"] {
				if !emptyBlindField(v) {
					add("bcc_present", "Bcc")
					break
				}
			}
			if repeated {
				add("repeated_recipient", "To/Cc/Bcc")
			}
			names, cids := map[string]bool{}, map[string]bool{}
			plain := false
			for _, p := range m.parts {
				if p.Kind == "body" && p.Type == "text/plain" {
					plain = true
				}
				duplicate, unsafe := false, false
				for _, name := range p.names {
					key := foldKey(name)
					duplicate = duplicate || names[key]
					unsafe = unsafe || strings.ContainsAny(name, "/\\:") || name == "." || name == ".." || strings.IndexFunc(name, func(r rune) bool { return unicode.IsControl(r) || unicode.In(r, unicode.Bidi_Control) }) >= 0
				}
				for _, name := range p.names {
					names[foldKey(name)] = true
				}
				if duplicate {
					add("duplicate_name", p.ID)
				}
				if unsafe {
					add("unsafe_name", p.ID)
				}
				if p.Kind == "attachment" {
					if p.Bytes == 0 {
						add("empty_attachment", p.ID)
					}
					if *maxSize > 0 && p.Bytes > *maxSize {
						add("large_attachment", p.ID)
					}
				}
			}
			for _, ref := range m.contentIDs {
				if cids[ref.cid] {
					add("duplicate_cid", ref.id)
				}
				cids[ref.cid] = true
			}
			if !plain {
				add("no_plain", "body")
			}
			opts.inspect(m, hasTo, len(recipients), len(domains), add)
			if opts.counts {
				return report{"counts": counts, "total": total}, nil
			}
			return report{"issues": issues, "total": total}, nil
		}, func() error {
			if *maxSize < 0 {
				return fmt.Errorf("negative attachment threshold")
			}
			return opts.validate()
		}
}
