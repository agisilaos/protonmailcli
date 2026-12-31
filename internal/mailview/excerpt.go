package mailview

import (
	"cmp"
	"flag"
	"fmt"
	"slices"
	"strconv"
	"strings"
)

type excerptOptions map[string][]string

func bindExcerpts(fs *flag.FlagSet) excerptOptions {
	opts := excerptOptions{}
	bind := func(key, help string, toggle bool) {
		add := func(v string) error { opts[key] = append(opts[key], v); return nil }
		if toggle {
			fs.BoolFunc("line-"+key, help, add)
		} else {
			fs.Func("line-"+key, help, add)
		}
	}
	bind("match", "require each line test in --view excerpts (repeat)\nMarkers: "+strings.Join(namesOf(lineMarkers), ", ")+"\nUse name=value: "+strings.Join(strings.Fields(lineValues), ", "), false)
	bind("any", "require at least one of these line tests (repeat)", false)
	bind("exclude", "remove lines, including context, matching any of these tests (repeat)", false)
	bind("before", "include up to 100 lines before each hit", false)
	bind("after", "include up to 100 lines after each hit", false)
	bind("fields", "comma-separated excerpt fields (default number,text): "+strings.Join(namesOf(excerptFields), ", "), false)
	bind("limit", "excerpt lines per record, 1 to 500 (default 50)", false)
	bind("offset", "skip this many selected lines per record", false)
	bind("sort", "order excerpts by number, text, characters, words or depth, prefix - for descending", false)
	bind("count", "only return the ID and line counts", true)
	bind("unique", "retain the first selected occurrence of each exact line", true)
	return opts
}

type excerptPlan struct {
	all, anyOf, exclude          []lineTest
	before, after, limit, offset int
	unique, count, reverse       bool
	sort                         string
	fields                       []string
}

func (opts excerptOptions) compile(view string) (*excerptPlan, error) {
	if view != "excerpts" {
		if len(opts) > 0 {
			return nil, fmt.Errorf("line options require --view excerpts")
		}
		return nil, nil
	}
	p := &excerptPlan{limit: 50, sort: "number", fields: []string{"number", "text"}}
	for _, k := range namesOf(opts) {
		values := opts[k]
		v := values[0]
		if len(values) > 1 && k != "match" && k != "any" && k != "exclude" {
			return nil, fmt.Errorf("--line-%s cannot be repeated", k)
		}
		switch k {
		case "match", "any", "exclude":
			for _, s := range values {
				test, err := compileLine(s)
				if err != nil {
					return nil, fmt.Errorf("--line-%s: %w", k, err)
				}
				switch k {
				case "match":
					p.all = append(p.all, test)
				case "any":
					p.anyOf = append(p.anyOf, test)
				case "exclude":
					p.exclude = append(p.exclude, test)
				}
			}
		case "fields":
			p.fields = nil
			for f := range strings.SplitSeq(v, ",") {
				f = strings.TrimSpace(f)
				if excerptFields[f] == nil || slices.Contains(p.fields, f) {
					return nil, fmt.Errorf("unknown or repeated line field %q", f)
				}
				p.fields = append(p.fields, f)
			}
		case "count", "unique":
			b, err := strconv.ParseBool(v)
			if err != nil {
				return nil, fmt.Errorf("--line-%s needs true or false", k)
			}
			if k == "unique" {
				p.unique = b
			} else {
				p.count = b
			}
		case "sort":
			p.sort, p.reverse = strings.TrimPrefix(v, "-"), strings.HasPrefix(v, "-")
			switch p.sort {
			case "number", "text", "characters", "words", "depth":
			default:
				return nil, fmt.Errorf("unknown --line-sort %q", v)
			}
		default:
			n, err := decimalLine(v)
			if err != nil {
				return nil, fmt.Errorf("--line-%s: %w", k, err)
			}
			switch k {
			case "before", "after":
				if n > 100 {
					return nil, fmt.Errorf("--line-%s must be at most 100", k)
				}
				if k == "before" {
					p.before = n
				} else {
					p.after = n
				}
			case "offset":
				p.offset = n
			case "limit":
				if n == 0 || n > 500 {
					return nil, fmt.Errorf("--line-limit must be 1 to 500")
				}
				p.limit = n
			}
		}
	}
	if p.count && (opts["fields"] != nil || opts["sort"] != nil || opts["offset"] != nil || opts["limit"] != nil) {
		return nil, fmt.Errorf("--line-count cannot be combined with line fields, sorting or paging")
	}
	return p, nil
}

func passesAny(l bodyLine, tests []lineTest) bool {
	for _, fn := range tests {
		if fn(l) {
			return true
		}
	}
	return false
}

func (p *excerptPlan) hit(l bodyLine) bool {
	for _, fn := range p.all {
		if !fn(l) {
			return false
		}
	}
	return len(p.anyOf) == 0 || passesAny(l, p.anyOf)
}

func (p *excerptPlan) selectLines(d *lineIndex) (indices []int, matches, selected int) {
	// Emit the union of context windows in source order. Default paging
	// retains only the requested page, and count mode stores no positions.
	seen := map[string]bool{}
	end := 0
	for i := range d.offsets {
		l := d.at(i)
		if !p.hit(l) || passesAny(l, p.exclude) {
			continue
		}
		matches++
		start := max(end, i-p.before)
		end = min(len(d.offsets), i+1+p.after)
		for j := start; j < end; j++ {
			line := d.at(j)
			if passesAny(line, p.exclude) {
				continue
			}
			if p.unique {
				if seen[line.raw] {
					continue
				}
				seen[line.raw] = true
			}
			if !p.count && (p.sort != "number" || p.reverse || (selected >= p.offset && len(indices) < p.limit)) {
				indices = append(indices, j)
			}
			selected++
		}
	}
	return indices, matches, selected
}

func (p *excerptPlan) order(d *lineIndex, ids []int) {
	if p.sort == "number" {
		if p.reverse {
			slices.Reverse(ids)
		}
		return
	}
	// Cache expensive Unicode and token operations once per selected line.
	type ranked struct {
		index, n int
		text     string
	}
	rows := make([]ranked, len(ids))
	for i, id := range ids {
		l := d.at(id)
		rows[i].index = id
		switch p.sort {
		case "characters":
			rows[i].n = l.chars()
		case "words":
			rows[i].n = l.words()
		case "depth":
			rows[i].n = l.depth()
		case "text":
			rows[i].text = Fold(l.raw)
		}
	}
	slices.SortStableFunc(rows, func(a, b ranked) int {
		diff := cmp.Or(cmp.Compare(a.n, b.n), strings.Compare(a.text, b.text))
		if p.reverse {
			return -diff
		}
		return diff
	})
	for i, r := range rows {
		ids[i] = r.index
	}
}

func (p *excerptPlan) project(r *Record) map[string]any {
	d := indexBody(r.Body)
	ids, matches, selected := p.selectLines(d)
	row := map[string]any{"id": r.ID, "matches": matches, "selected": selected}
	if p.count {
		return row
	}
	if p.sort != "number" || p.reverse {
		p.order(d, ids)
		start := min(p.offset, len(ids))
		ids = ids[start : start+min(p.limit, len(ids)-start)]
	}
	if p.offset < selected && len(ids) < selected-p.offset {
		row["nextLineOffset"] = p.offset + len(ids)
	}
	excerpts := make([]map[string]any, 0, len(ids))
	for _, i := range ids {
		l := d.at(i)
		values := make(map[string]any, len(p.fields))
		for _, k := range p.fields {
			values[k] = excerptFields[k](l)
		}
		excerpts = append(excerpts, values)
	}
	row["excerpts"] = excerpts
	return row
}

func hasLine(value string) (predicate, error) {
	test, err := compileLine(value)
	if err != nil {
		return nil, err
	}
	return func(r *Record) bool {
		if r.matchLines == nil {
			r.matchLines = indexBody(r.Body)
		}
		d := r.matchLines
		for i := range d.offsets {
			if test(d.at(i)) {
				return true
			}
		}
		return false
	}, nil
}
