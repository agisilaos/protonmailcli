package eml

import (
	"flag"
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"
)

const issueCodes = "missing_from missing_date invalid_date missing_id invalid_id empty_subject duplicate_header invalid_address missing_sender bcc_present repeated_recipient duplicate_name unsafe_name empty_attachment large_attachment duplicate_cid no_plain required_header forbidden_header too_many_headers long_header long_subject missing_to too_many_recipients too_many_domains too_many_parts too_many_attachments large_message large_body large_inline missing_type forbidden_type missing_attachment unnamed_attachment duplicate_digest"

type checklist struct {
	require, forbid, requireType, forbidType, only string
	to, attachment, names, digest, counts          bool
	bounds                                         map[string]*string
	limits                                         map[string]int
}

func bindChecklist(fs *flag.FlagSet) *checklist {
	o := &checklist{bounds: map[string]*string{}}
	fs.StringVar(&o.require, "require-header", "", "require a top-level field")
	fs.StringVar(&o.forbid, "forbid-header", "", "flag a top-level field")
	fs.StringVar(&o.requireType, "require-type", "", "require an exact leaf media type")
	fs.StringVar(&o.forbidType, "forbid-type", "", "flag an exact leaf media type")
	fs.BoolVar(&o.to, "require-to", false, "require a parsed To recipient")
	fs.BoolVar(&o.attachment, "require-attachment", false, "require at least one attachment")
	fs.BoolVar(&o.names, "require-names", false, "flag unnamed attachments")
	fs.BoolVar(&o.digest, "duplicate-digest", false, "flag repeated decoded attachment content")
	fs.BoolVar(&o.counts, "counts", false, "issue counts by code only")
	fs.StringVar(&o.only, "only", "", "show only one issue code")
	for key, description := range map[string]string{
		"headers": "top-level fields", "header-chars": "decoded characters per field value", "subject": "decoded subject characters",
		"recipients": "distinct To, Cc and Bcc mailboxes", "domains": "distinct recipient domains", "parts": "MIME leaves",
		"attachment-count": "attachment count", "total-bytes": "combined decoded leaf bytes", "body-bytes": "combined body bytes", "inline-bytes": "combined inline bytes",
	} {
		o.bounds[key] = fs.String("max-"+key, "", "maximum "+description+" (decimal, inclusive)")
	}
	return o
}

func (o *checklist) validate() error {
	if !choice(o.only, issueCodes) {
		return fmt.Errorf("unknown issue code")
	}
	if o.require != "" && !validField(o.require) || o.forbid != "" && !validField(o.forbid) || o.require != "" && strings.EqualFold(o.require, o.forbid) {
		return fmt.Errorf("invalid or conflicting header requirements")
	}
	for _, typ := range []string{o.requireType, o.forbidType} {
		if typ == "" {
			continue
		}
		family, sub, _ := strings.Cut(typ, "/")
		if family == "" || sub == "" || strings.IndexFunc(typ, func(r rune) bool { return r < 33 || r > 126 || strings.ContainsRune("()<>@,;:\\\"[]?=*", r) }) >= 0 || strings.Contains(sub, "/") {
			return fmt.Errorf("use an exact media type without parameters")
		}
	}
	if o.requireType != "" && strings.EqualFold(o.requireType, o.forbidType) {
		return fmt.Errorf("conflicting media type requirements")
	}
	o.limits = map[string]int{}
	for name, v := range o.bounds {
		if *v == "" {
			continue
		}
		n, err := strconv.ParseUint(*v, 10, 31)
		if err != nil {
			return fmt.Errorf("--max-%s needs a nonnegative decimal integer up to 2147483647", name)
		}
		o.limits[name] = int(n)
	}
	return nil
}

func (o *checklist) over(key string, n int) bool {
	limit, set := o.limits[key]
	return set && n > limit
}

func (o *checklist) inspect(m *message, to bool, recipients, domains int, add func(string, string)) {
	if o.require != "" && len(m.h[canonicalField(o.require)]) == 0 {
		add("required_header", canonicalField(o.require))
	}
	if o.forbid != "" && len(m.h[canonicalField(o.forbid)]) != 0 {
		add("forbidden_header", canonicalField(o.forbid))
	}
	if o.over("headers", len(m.order)) {
		add("too_many_headers", "headers")
	}
	_, headerLimit := o.limits["header-chars"]
	_, subjectLimit := o.limits["subject"]
	if headerLimit || subjectLimit {
		seen := map[string]int{}
		for _, key := range m.order {
			if !headerLimit && key != "Subject" {
				continue
			}
			if seen[key] >= len(m.h[key]) {
				continue
			}
			n := utf8.RuneCountInString(decode(m.h[key][seen[key]]))
			seen[key]++
			if o.over("header-chars", n) {
				add("long_header", key)
			}
			if key == "Subject" && o.over("subject", n) {
				add("long_subject", key)
			}
		}
	}
	if o.to && !to {
		add("missing_to", "To")
	}
	if o.over("recipients", recipients) {
		add("too_many_recipients", "To/Cc/Bcc")
	}
	if o.over("domains", domains) {
		add("too_many_domains", "To/Cc/Bcc")
	}
	if o.over("parts", len(m.parts)) {
		add("too_many_parts", "parts")
	}
	seen := map[string]bool{}
	found := false
	var count, total, inline, body int
	for _, p := range m.parts {
		total += p.Bytes
		if strings.EqualFold(p.Type, o.requireType) {
			found = true
		}
		if strings.EqualFold(p.Type, o.forbidType) {
			add("forbidden_type", p.ID)
		}
		switch p.Kind {
		case "body":
			body += p.Bytes
		case "inline":
			inline += p.Bytes
		case "attachment":
			count++
			if o.names && p.Name == "" {
				add("unnamed_attachment", p.ID)
			}
			if o.digest {
				key := digestOf(p)
				if seen[key] {
					add("duplicate_digest", p.ID)
				}
				seen[key] = true
			}
		}
	}
	if o.requireType != "" && !found {
		add("missing_type", o.requireType)
	}
	if o.attachment && count == 0 {
		add("missing_attachment", "attachments")
	}
	if o.over("attachment-count", count) {
		add("too_many_attachments", "attachments")
	}
	if o.over("total-bytes", total) {
		add("large_message", "parts")
	}
	if o.over("body-bytes", body) {
		add("large_body", "body")
	}
	if o.over("inline-bytes", inline) {
		add("large_inline", "inline")
	}
}
