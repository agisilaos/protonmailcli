package mailview

import (
	"cmp"
	"flag"
	"fmt"
	"slices"
	"strconv"
	"strings"
)

type linkOptions map[string][]string

func bindLinks(fs *flag.FlagSet) linkOptions {
	opts := linkOptions{}
	bind := func(k, help string) {
		add := func(v string) error { opts[k] = append(opts[k], v); return nil }
		if k == "count" {
			fs.BoolFunc("link-"+k, help, add)
		} else {
			fs.Func("link-"+k, help, add)
		}
	}
	bind("match", "require each URL test in --view links (repeat, no links opened)\nMarkers: "+strings.Join(namesOf(linkMarkers), ", ")+"\nUse name=value: "+strings.Join(strings.Fields(linkValues), ", "))
	bind("any", "require at least one of these URL tests (repeat)")
	bind("exclude", "remove links matching any of these URL tests (repeat)")
	bind("fields", "comma-separated link fields (default line,host, full URLs can expose private data): "+strings.Join(namesOf(linkFields), ", "))
	bind("unique", "retain the first match per url, host, origin or base")
	bind("sort", "sort links by position, host, path, length, depth, port or params, prefix - for descending")
	bind("limit", "maximum links per record, 1 to 500 (default 50)")
	bind("offset", "skip selected links per record")
	bind("count", "only return IDs and link counts")
	return opts
}

type linkPlan struct {
	all, anyOf, exclude []linkTest
	fields              []string
	unique, order       string
	reverse, count      bool
	limit, offset       int
}

func (opts linkOptions) compile(view string) (*linkPlan, error) {
	if view != "links" {
		if len(opts) > 0 {
			return nil, fmt.Errorf("link options require --view links")
		}
		return nil, nil
	}
	p := &linkPlan{limit: 50, order: "position", fields: []string{"line", "host"}}
	tests := map[string]*[]linkTest{"match": &p.all, "any": &p.anyOf, "exclude": &p.exclude}
	for _, k := range namesOf(opts) {
		values := opts[k]
		if dest := tests[k]; dest != nil {
			for _, v := range values {
				f, err := compileLink(v)
				if err != nil {
					return nil, fmt.Errorf("--link-%s: %w", k, err)
				}
				*dest = append(*dest, f)
			}
			continue
		}
		if len(values) != 1 {
			return nil, fmt.Errorf("--link-%s cannot be repeated", k)
		}
		v := values[0]
		switch k {
		case "count":
			b, err := strconv.ParseBool(v)
			if err != nil {
				return nil, fmt.Errorf("--link-count needs true or false")
			}
			p.count = b
		case "unique":
			switch v {
			case "url", "host", "origin", "base":
				p.unique = v
			default:
				return nil, fmt.Errorf("unknown --link-unique %q", v)
			}
		case "fields":
			p.fields = nil
			for f := range strings.SplitSeq(v, ",") {
				f = strings.TrimSpace(f)
				if linkFields[f] == nil || slices.Contains(p.fields, f) {
					return nil, fmt.Errorf("unknown or repeated link field %q", f)
				}
				p.fields = append(p.fields, f)
			}
		case "sort":
			p.order, p.reverse = strings.CutPrefix(v, "-")
			switch p.order {
			case "position", "host", "path", "length", "depth", "port", "params":
			default:
				return nil, fmt.Errorf("unknown --link-sort %q", v)
			}
		case "limit", "offset":
			n, err := decimalLine(v)
			if err != nil {
				return nil, fmt.Errorf("--link-%s: %w", k, err)
			}
			if k == "offset" {
				p.offset = n
			} else if n < 1 || n > 500 {
				return nil, fmt.Errorf("--link-limit must be 1 to 500")
			} else {
				p.limit = n
			}
		}
	}
	if p.count && (opts["fields"] != nil || opts["sort"] != nil || opts["limit"] != nil || opts["offset"] != nil) {
		return nil, fmt.Errorf("--link-count cannot be combined with link fields, sorting or paging")
	}
	return p, nil
}

func hasURL(spec string) (predicate, error) {
	f, err := compileLink(spec)
	if err != nil {
		return nil, err
	}
	return func(r *Record) bool {
		found := false
		scanLinks(r.Body, func(l *webLink) bool { found = f(l); return found })
		return found
	}, nil
}

func (p *linkPlan) match(l *webLink) bool {
	for _, f := range p.all {
		if !f(l) {
			return false
		}
	}
	test := func(f linkTest) bool { return f(l) }
	return (len(p.anyOf) == 0 || slices.ContainsFunc(p.anyOf, test)) && !slices.ContainsFunc(p.exclude, test)
}

func (p *linkPlan) compare(a, b *webLink) int {
	if p.reverse {
		a, b = b, a
	}
	switch p.order {
	case "host":
		return strings.Compare(a.host, b.host)
	case "path":
		return strings.Compare(a.path, b.path)
	case "length":
		return cmp.Compare(len(a.raw), len(b.raw))
	case "depth":
		return cmp.Compare(len(a.segments), len(b.segments))
	case "port":
		return cmp.Compare(a.effective, b.effective)
	case "params":
		return cmp.Compare(len(a.pairs), len(b.pairs))
	default:
		return cmp.Compare(a.position, b.position)
	}
}

func (p *linkPlan) project(r *Record) map[string]any {
	var links []*webLink
	seen := map[string]bool{}
	matches, selected := 0, 0
	reorder := p.reverse || p.order != "position"
	// Merge bounded batches in source order. Stable ties always prefer
	// earlier links. Subtraction avoids overflowing offset + limit on 32-bit.
	retainPagePrefix := func() {
		slices.SortStableFunc(links, p.compare)
		if len(links) > p.offset && len(links)-p.offset > p.limit {
			links = slices.Delete(links, p.offset+p.limit, len(links))
		}
	}
	scanLinks(r.Body, func(l *webLink) bool {
		if !p.match(l) {
			return false
		}
		matches++
		if p.unique != "" {
			key := linkFields[p.unique](l).(string)
			if seen[key] {
				return false
			}
			seen[key] = true
		}
		if !p.count && (reorder || (selected >= p.offset && len(links) < p.limit)) {
			links = append(links, l)
			if reorder && len(links)/2 >= p.offset && len(links)/2-p.offset >= p.limit {
				retainPagePrefix()
			}
		}
		selected++
		return false
	})
	row := map[string]any{"id": r.ID, "matches": matches, "selected": selected}
	if p.count {
		return row
	}
	if reorder {
		retainPagePrefix()
		start := min(len(links), p.offset)
		links = links[start : start+min(len(links)-start, p.limit)]
	}
	if p.offset < selected && len(links) < selected-p.offset {
		row["nextLinkOffset"] = p.offset + len(links)
	}
	out := make([]map[string]any, len(links))
	for i, l := range links {
		fields := map[string]any{}
		for _, f := range p.fields {
			fields[f] = linkFields[f](l)
		}
		out[i] = fields
	}
	row["links"] = out
	return row
}
