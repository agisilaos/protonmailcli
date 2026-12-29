package eml

import (
	"cmp"
	"flag"
	"fmt"
	"net/mail"
	"net/textproto"
	"slices"
	"strings"
	"unicode"
)

func headers(fs *flag.FlagSet) (action, func() error) {
	name := fs.String("name", "", "exact field name")
	omit := fs.String("omit", "", "exclude field name")
	prefix := fs.String("prefix", "", "field name prefix")
	search := fs.String("contains", "", "value substring")
	raw := fs.Bool("raw", false, "keep encoded words after unfolding")
	repeat := fs.Bool("repeated", false, "only repeated fields")
	first := fs.Bool("first", false, "first matching header")
	last := fs.Bool("last", false, "last matching header")
	counts := fs.Bool("counts", false, "show field frequencies only")
	return func(m *message) (report, error) {
			rows := []report{}
			seen := map[string]int{}
			freq := map[string]int{}
			totals := map[string]int{}
			canonical := map[string]string{}
			for _, key := range m.order {
				folded := strings.ToLower(key)
				if totals[folded] == 0 {
					canonical[folded] = key
				}
				totals[folded]++
			}
			for _, key := range m.order {
				folded := strings.ToLower(key)
				i := seen[key]
				seen[key]++
				values := m.h[key]
				if i >= len(values) || (*repeat && totals[folded] < 2) || (*name != "" && !strings.EqualFold(key, *name)) || strings.EqualFold(key, *omit) || !strings.HasPrefix(strings.ToLower(key), strings.ToLower(*prefix)) {
					continue
				}
				v := values[i]
				if !*raw {
					v = decode(v)
				}
				if !contains(v, *search) {
					continue
				}
				freq[canonical[folded]]++
				rows = append(rows, report{"name": canonical[folded], "value": v})
			}
			if *counts {
				return report{"counts": freq, "total": len(rows)}, nil
			}
			if len(rows) > 0 {
				if *first {
					rows = rows[:1]
				} else if *last {
					rows = rows[len(rows)-1:]
				}
			}
			return report{"headers": rows, "total": len(rows)}, nil
		}, func() error {
			if *first && *last || *counts && (*first || *last) {
				return fmt.Errorf("choose only one of --counts, --first and --last")
			}
			return nil
		}
}

type contact struct {
	Role    string `json:"role"`
	Name    string `json:"name"`
	Address string `json:"address"`
	Domain  string `json:"domain"`
}

const fields = "from sender reply-to to cc bcc"

func roles(h mail.Header, role string) []string {
	reply := "from"
	if len(h["Reply-To"]) != 0 {
		reply = "reply-to"
	}
	switch role {
	case "", "all":
		return strings.Fields(fields)
	case "reply":
		return []string{reply}
	case "reply-all":
		return []string{reply, "to", "cc"}
	case "visible":
		return []string{"to", "cc"}
	case "recipients":
		return []string{"to", "cc", "bcc"}
	default:
		return []string{role}
	}
}

// String emits a bare mailbox in angle brackets when there is no display name.
func mailbox(address string) string {
	wrapped := (&mail.Address{Address: address}).String()
	return wrapped[1 : len(wrapped)-1]
}

// Pick a stable representative from each EqualFold equivalence class.
func foldKey(value string) string {
	return strings.Map(func(r rune) rune {
		minRune := r
		for next := unicode.SimpleFold(r); next != r; next = unicode.SimpleFold(next) {
			minRune = min(minRune, next)
		}
		return minRune
	}, value)
}
func parseContacts(h mail.Header, role string) ([]contact, error) {
	if role == "sender" && len(h["Sender"]) > 1 {
		return nil, fmt.Errorf("multiple Sender fields")
	}
	out := []contact{}
	parser := mail.AddressParser{WordDecoder: &decoder}
	for _, v := range h[textproto.CanonicalMIMEHeaderKey(role)] {
		if role == "bcc" && emptyBlindField(v) {
			continue
		}
		if strings.HasPrefix(strings.TrimSpace(v), "(") {
			cleaned, ok := mailboxComments(v)
			if !ok || cleaned == "" {
				return nil, fmt.Errorf("invalid %s address list", role)
			}
			v = cleaned
		}
		if role == "sender" {
			if _, err := parser.Parse(v); err != nil || strings.HasSuffix(strings.TrimSpace(withoutComments(v)), ";") {
				return nil, fmt.Errorf("invalid sender mailbox")
			}
		}
		list, err := parser.ParseList(v)
		if err != nil && strings.Contains(v, "(") {
			if clean, ok := mailboxComments(v); ok && clean != "" {
				list, err = parser.ParseList(clean)
			}
		}
		if err != nil {
			return nil, fmt.Errorf("invalid %s address list", role)
		}
		for _, a := range list {
			domain := a.Address[strings.LastIndex(a.Address, "@")+1:]
			out = append(out, contact{role, a.Name, mailbox(a.Address), domain})
		}
	}
	return out, nil
}
func contacts(fs *flag.FlagSet) (action, func() error) {
	role := fs.String("role", "all", fields+" all reply reply-all visible recipients")
	domain := fs.String("domain", "", "exact domain")
	exclude := fs.String("exclude", "", "omit one mailbox")
	search := fs.String("contains", "", "name or mailbox substring")
	unique := fs.Bool("unique", false, "keep first occurrence per mailbox")
	duplicates := fs.Bool("duplicates", false, "only repeated mailboxes")
	addresses := fs.Bool("addresses", false, "bare addresses only")
	domains := fs.Bool("domains", false, "counts by domain only")
	order := fs.String("sort", "", "address or name")
	return func(m *message) (report, error) {
			rows := []contact{}
			counts := map[string]int{}
			for _, r := range roles(m.h, *role) {
				cs, err := parseContacts(m.h, r)
				if err != nil {
					return nil, err
				}
				for _, c := range cs {
					if strings.EqualFold(c.Address, *exclude) || (*domain != "" && !strings.EqualFold(c.Domain, *domain)) || (!contains(c.Name, *search) && !contains(c.Address, *search)) {
						continue
					}
					key := foldKey(c.Address)
					counts[key]++
					if !*unique || counts[key] == 1 {
						rows = append(rows, c)
					}
				}
			}
			if *duplicates {
				rows = slices.DeleteFunc(rows, func(c contact) bool { return counts[foldKey(c.Address)] < 2 })
			}
			if *order != "" && !*domains {
				slices.SortStableFunc(rows, func(a, b contact) int {
					if *order == "name" {
						return cmp.Compare(a.Name, b.Name)
					}
					return cmp.Compare(a.Address, b.Address)
				})
			}
			result := report{"total": len(rows)}
			switch {
			case *domains:
				freq := map[string]int{}
				display := map[string]string{}
				keys := []string{}
				for _, c := range rows {
					key := foldKey(c.Domain)
					if freq[key] == 0 {
						display[key] = c.Domain
						keys = append(keys, key)
					}
					freq[key]++
				}
				slices.Sort(keys)
				groups := []report{}
				for _, k := range keys {
					groups = append(groups, report{"domain": display[k], "count": freq[k]})
				}
				result["domains"] = groups
			case *addresses:
				list := []string{}
				for _, c := range rows {
					list = append(list, c.Address)
				}
				result["addresses"] = list
			default:
				result["contacts"] = rows
			}
			return result, nil
		}, func() error {
			if *exclude != "" {
				addr, err := mail.ParseAddress(*exclude)
				if err != nil || strings.HasSuffix(strings.TrimSpace(withoutComments(*exclude)), ";") {
					return fmt.Errorf("--exclude requires a mailbox")
				}
				*exclude = mailbox(addr.Address)
			}
			if !choice(*role, fields+" all reply reply-all visible recipients") || !choice(*order, "name address") || *domains && *addresses {
				return fmt.Errorf("invalid contact role, order or output combination")
			}
			return nil
		}
}
