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
	"unicode/utf8"
)

const headerSelections = "blank folded decoded non-ascii trace addressing mime list"

func headerSelected(selection, key, value, original string, folded bool) bool {
	switch selection {
	case "blank":
		return strings.TrimSpace(value) == ""
	case "folded":
		return folded
	case "decoded":
		return decode(original) != original
	case "non-ascii":
		return strings.IndexFunc(value, func(r rune) bool { return r > 127 }) >= 0
	case "trace":
		return key == "Received" || key == "Return-Path"
	case "addressing":
		return choice(strings.ToLower(key), fields)
	case "mime":
		return key == "Mime-Version" || strings.HasPrefix(key, "Content-")
	case "list":
		return strings.HasPrefix(key, "List-")
	}
	return true
}

type headerRow struct {
	Name   string `json:"name"`
	Value  string `json:"value"`
	Number int    `json:"number,omitempty"`
}

func headers(fs *flag.FlagSet) (action, func() error) {
	name := fs.String("name", "", "exact field name")
	nameRE := bindPattern(fs, "name-regex", "canonical field name")
	text := bindText(fs, "value-regex", "value")
	suffix := fs.String("suffix", "", "field name suffix")
	equal := fs.String("equals", "", "exact field value ignoring case")
	selection := fs.String("select", "", headerSelections)
	unique := fs.Bool("unique", false, "keep first exact field and value pair")
	order := fs.String("sort", "", "length (longest first) or name")
	names := fs.Bool("names", false, "field names only")
	valuesOnly := fs.Bool("values", false, "field values only")
	number := fs.Bool("number", false, "include original one-based field positions")
	omit := fs.String("omit", "", "exclude field name")
	prefix := fs.String("prefix", "", "field name prefix")
	search := fs.String("contains", "", "value substring")
	raw := fs.Bool("raw", false, "keep encoded words after unfolding")
	repeat := fs.Bool("repeated", false, "only repeated fields")
	first := fs.Bool("first", false, "first matching header")
	last := fs.Bool("last", false, "last matching header")
	counts := fs.Bool("counts", false, "show field frequencies only")
	return func(m *message) (report, error) {
			matches := substring(*search)
			textMatches := text.matcher()
			foldedSuffix := foldKey(*suffix)
			rows := []headerRow{}
			pairs := map[[2]string]bool{}
			seen := map[string]int{}
			freq := map[string]int{}
			for index, key := range m.order {
				i := seen[key]
				seen[key]++
				values := m.h[key]
				if i >= len(values) || (*repeat && len(values) < 2) || (*name != "" && !strings.EqualFold(key, *name)) || strings.EqualFold(key, *omit) || !strings.HasPrefix(strings.ToLower(key), strings.ToLower(*prefix)) {
					continue
				}
				v := values[i]
				if *raw {
					v = m.unfolded[index]
				} else {
					v = decode(v)
				}
				if !matches(v) || !nameRE.matches(key) || !textMatches(v) || foldedSuffix != "" && !strings.HasSuffix(foldKey(key), foldedSuffix) || *equal != "" && !strings.EqualFold(v, *equal) || !headerSelected(*selection, key, v, values[i], m.folded[index]) {
					continue
				}
				if *unique {
					pair := [2]string{key, v}
					if pairs[pair] {
						continue
					}
					pairs[pair] = true
				}
				freq[key]++
				row := headerRow{Name: key, Value: v}
				if *number {
					row.Number = index + 1
				}
				rows = append(rows, row)
			}
			if *order == "length" {
				slices.SortStableFunc(rows, func(a, b headerRow) int {
					return cmp.Compare(utf8.RuneCountInString(b.Value), utf8.RuneCountInString(a.Value))
				})
			} else if *order == "name" {
				slices.SortStableFunc(rows, func(a, b headerRow) int { return cmp.Compare(a.Name, b.Name) })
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
			if *names || *valuesOnly {
				list := make([]string, len(rows))
				key := "names"
				if *valuesOnly {
					key = "values"
				}
				for i, r := range rows {
					list[i] = r.Name
					if *valuesOnly {
						list[i] = r.Value
					}
				}
				return report{key: list, "total": len(rows)}, nil
			}
			return report{"headers": rows, "total": len(rows)}, nil
		}, func() error {
			if !choice(*selection, headerSelections) || !choice(*order, "name length") || conflict(*names, *valuesOnly, *number, *counts) || *counts && *order != "" {
				return fmt.Errorf("invalid header selection, ordering or output combination")
			}
			if err := validatePatterns(nameRE, text.pattern); err != nil {
				return err
			}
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
	local   string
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
	case "originators":
		return []string{"from", "sender", "reply-to"}
	case "copies":
		return []string{"cc", "bcc"}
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

// Keep valid occurrences for check. Contact exports reject any parse error.
func parseContacts(h mail.Header, role string) ([]contact, error) {
	if role == "sender" && len(h["Sender"]) > 1 {
		return nil, fmt.Errorf("multiple Sender fields")
	}
	out := []contact{}
	var invalid error
	parser := mail.AddressParser{WordDecoder: &decoder}
	for _, v := range h[textproto.CanonicalMIMEHeaderKey(role)] {
		if role == "bcc" && emptyBlindField(v) {
			continue
		}
		{
			cleaned, ok := mailboxComments(v)
			if !ok || cleaned == "" {
				invalid = fmt.Errorf("invalid %s address list", role)
				continue
			}
			v = cleaned
		}
		if role == "sender" {
			if _, err := parser.Parse(v); err != nil || strings.HasSuffix(strings.TrimSpace(withoutComments(v)), ";") {
				invalid = fmt.Errorf("invalid sender mailbox")
				continue
			}
		}
		list, err := parser.ParseList(v)
		if err != nil {
			invalid = fmt.Errorf("invalid %s address list", role)
			continue
		}
		for _, a := range list {
			domain := a.Address[strings.LastIndex(a.Address, "@")+1:]
			out = append(out, contact{role, a.Name, mailbox(a.Address), domain, strings.TrimSuffix(a.Address, "@"+domain)})
		}
	}
	return out, invalid
}

const contactSelections = "named unnamed plus cross-role singletons repeated-role"
const contactRoles = fields + " all reply reply-all visible recipients originators copies"

type mailboxRole struct{ address, role string }

func contacts(fs *flag.FlagSet) (action, func() error) {
	role := fs.String("role", "all", contactRoles)
	domain := fs.String("domain", "", "exact domain")
	exclude := fs.String("exclude", "", "omit one mailbox")
	search := fs.String("contains", "", "name or mailbox substring")
	unique := fs.Bool("unique", false, "keep first occurrence per mailbox")
	duplicates := fs.Bool("duplicates", false, "only repeated mailboxes")
	addresses := fs.Bool("addresses", false, "bare addresses only")
	domains := fs.Bool("domains", false, "counts by domain only")
	order := fs.String("sort", "", "address, name, domain or frequency (most first)")
	selectBy := fs.String("select", "", contactSelections)
	nameContains := fs.String("name-contains", "", "display name substring")
	addressIs := fs.String("address-is", "", "exact mailbox")
	local := fs.String("local", "", "exact unquoted local part")
	addressRE := bindPattern(fs, "address-regex", "exported address")
	nameRE := bindPattern(fs, "name-regex", "display name")
	tree := fs.String("domain-tree", "", "domain or subdomain")
	omitDomain := fs.String("exclude-domain", "", "omit one exact domain")
	roleCounts := fs.Bool("roles", false, "counts by role")
	namesOnly := fs.Bool("names", false, "display names only")
	totalOnly := fs.Bool("total-only", false, "count only")
	return func(m *message) (report, error) {
			matches := substring(*search)
			treeSuffix := "." + foldKey(*tree)
			rows := []contact{}
			nameMatches := substring(*nameContains)
			roleFreq := map[mailboxRole]int{}
			distinctRoles := map[string]int{}
			counts := map[string]int{}
			for _, r := range roles(m.h, *role) {
				cs, err := parseContacts(m.h, r)
				if err != nil {
					return nil, err
				}
				for _, c := range cs {
					if strings.EqualFold(c.Address, *exclude) || (*domain != "" && !strings.EqualFold(c.Domain, *domain)) || (!matches(c.Name) && !matches(c.Address)) {
						continue
					}
					if !nameMatches(c.Name) || !nameRE.matches(c.Name) || !addressRE.matches(c.Address) || *addressIs != "" && !strings.EqualFold(c.Address, *addressIs) {
						continue
					}
					if strings.EqualFold(c.Domain, *omitDomain) && *omitDomain != "" || *tree != "" && !strings.EqualFold(c.Domain, *tree) && !strings.HasSuffix(foldKey(c.Domain), treeSuffix) {
						continue
					}
					named := strings.TrimSpace(c.Name) != ""
					if *selectBy == "named" && !named || *selectBy == "unnamed" && named {
						continue
					}
					if *local != "" || *selectBy == "plus" {
						part := c.local
						if *local != "" && !strings.EqualFold(part, *local) || *selectBy == "plus" && !strings.Contains(part, "+") {
							continue
						}
					}
					key := foldKey(c.Address)
					counts[key]++
					if *selectBy == "cross-role" || *selectBy == "repeated-role" {
						pair := mailboxRole{key, c.Role}
						roleFreq[pair]++
						if roleFreq[pair] == 1 {
							distinctRoles[key]++
						}
					}
					rows = append(rows, c)
				}
			}
			seen := map[string]bool{}
			rows = slices.DeleteFunc(rows, func(c contact) bool {
				key := foldKey(c.Address)
				if *duplicates && counts[key] < 2 || *selectBy == "singletons" && counts[key] != 1 || *selectBy == "cross-role" && distinctRoles[key] < 2 || *selectBy == "repeated-role" && roleFreq[mailboxRole{key, c.Role}] < 2 {
					return true
				}
				if *unique && seen[key] {
					return true
				}
				if *unique {
					seen[key] = true
				}
				return false
			})
			if *order != "" && !*domains {
				slices.SortStableFunc(rows, func(a, b contact) int {
					if *order == "domain" {
						return cmp.Compare(foldKey(a.Domain), foldKey(b.Domain))
					}
					if *order == "frequency" {
						return cmp.Compare(counts[foldKey(b.Address)], counts[foldKey(a.Address)])
					}
					if *order == "name" {
						return cmp.Compare(a.Name, b.Name)
					}
					return cmp.Compare(a.Address, b.Address)
				})
			}
			result := report{"total": len(rows)}
			switch {
			case *totalOnly:
				return result, nil
			case *namesOnly:
				list := make([]string, len(rows))
				for i, c := range rows {
					list[i] = c.Name
				}
				result["names"] = list
			case *roleCounts:
				freq := map[string]int{}
				for _, c := range rows {
					freq[c.Role]++
				}
				result["roles"] = freq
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
			if err := validatePatterns(nameRE, addressRE); err != nil {
				return err
			}
			if *tree != "" && (strings.HasPrefix(*tree, ".") || strings.HasSuffix(*tree, ".") || strings.Contains(*tree, "..") || strings.Contains(*tree, "@") || strings.IndexFunc(*tree, unicode.IsSpace) >= 0) {
				return fmt.Errorf("invalid domain tree")
			}
			for _, arg := range []struct {
				name  string
				value *string
			}{{"address-is", addressIs}, {"exclude", exclude}} {
				if *arg.value == "" {
					continue
				}
				clean, ok := mailboxComments(*arg.value)
				addr, err := mail.ParseAddress(clean)
				if !ok || err != nil || strings.HasSuffix(strings.TrimSpace(clean), ";") {
					return fmt.Errorf("--%s requires a mailbox", arg.name)
				}
				*arg.value = mailbox(addr.Address)
			}
			if !choice(*role, contactRoles) || !choice(*order, "name address domain frequency") || !choice(*selectBy, contactSelections) {
				return fmt.Errorf("invalid contact role, order or selection")
			}
			if conflict(*domains, *addresses, *namesOnly, *roleCounts, *totalOnly) || (*roleCounts || *totalOnly) && *order != "" || *duplicates && *selectBy == "singletons" {
				return fmt.Errorf("invalid contact role, order or output combination")
			}
			return nil
		}
}
