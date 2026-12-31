// Package mailview filters and projects already decoded, read-only mail records.
package mailview

import (
	"flag"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Scope determines which data actually exists on this backend and command.
type Scope struct {
	Local, Drafts, Single, DraftList bool
}

func (s Scope) sender() bool { return !s.Local || !s.Drafts }

type Options struct {
	zones                            []string
	groupAll, groupAny, groupExclude []string
	links                            linkOptions
	excerpts                         excerptOptions
	clusters                         clusterOptions
	scope                            Scope
	all, anyOf, excluded             []string
	sort, view, fields, report       string
	top, minimum, maximum            int
	groupOrder, groupFields          string
}

func (s Scope) conditionHelp() string {
	var names, values []string
	for _, key := range s.keys() {
		if switches[key] != nil || layoutTests[key] != nil || calendarFlag(key) {
			names = append(names, key)
		} else {
			values = append(values, key)
		}
	}
	return "require all repeated conditions on decoded mail before paging (To only, UTC dates except cal- tests)" +
		"\nUse a name alone: " + strings.Join(names, ", ") +
		"\nUse name=value: " + strings.Join(values, ", ") +
		"\nTry --match 'subject=invoice' --sort=-date --view snippet"
}

func Bind(fs *flag.FlagSet, s Scope) *Options {
	o := &Options{scope: s, excerpts: bindExcerpts(fs), links: bindLinks(fs)}
	fs.Func("calendar-zone", "time zone for cal- options or --view calendar (default UTC, e.g. Europe/Athens)", func(v string) error { o.zones = append(o.zones, v); return nil })
	fs.StringVar(&o.view, "view", "", "return a named view: "+strings.Join(s.views(), ", "))
	fs.StringVar(&o.fields, "fields", "", "return only comma-separated fields: "+strings.Join(s.fields(), ", "))
	if s.Single {
		return o
	}
	o.bindClusters(fs)
	if s.Local {
		fs.Int("limit", 0, "page size (1–500, omit for all local matches)")
		fs.String("cursor", "", "result offset with the same filters and order")
	}
	add := func(key, usage string, dest *[]string) {
		fs.Func(key, usage, func(v string) error { *dest = append(*dest, v); return nil })
	}
	add("group-match", "require all group tests before --top (repeat)\nkey, prefix, suffix, contains, regex use name=text\nmin, max, eq use name=FIELD:N, above, below, same use name=FIELD:FIELD", &o.groupAll)
	add("group-any", "require at least one of these group tests (repeat)", &o.groupAny)
	add("group-exclude", "remove groups matching any of these tests (repeat)", &o.groupExclude)
	add("match", s.conditionHelp(), &o.all)
	add("any", "require at least one of these --match conditions (repeat)", &o.anyOf)
	add("exclude", "reject records matching any of these --match conditions (repeat)", &o.excluded)
	fs.StringVar(&o.sort, "sort", "", "sort before paging, prefix with - for descending: "+strings.Join(s.orders(), ", "))
	fs.StringVar(&o.report, "report", "", "summarize all matches instead of paging: "+strings.Join(s.reports(), ", "))
	fs.IntVar(&o.top, "top", 0, "return the first N groups after ordering")
	fs.IntVar(&o.maximum, "max-count", 0, "only groups with at most this many records")
	fs.StringVar(&o.groupOrder, "group-order", "count", "order by count or selected numeric field (descending), key (ascending), or asc:FIELD / desc:FIELD including selected first and last")
	fs.StringVar(&o.groupFields, "group-fields", "", "additional comma-separated group totals and dates: "+strings.Join(groupColumns(), ", "))
	fs.IntVar(&o.minimum, "min-count", 1, "only groups with at least this many records")
	return o
}

// Plan is immutable after validation. A nil plan keeps the original response.
type Plan struct {
	zone                                 *time.Location
	groupAscending, groupDate            bool
	groupFilters                         groupFilters
	links                                *linkPlan
	excerpts                             *excerptPlan
	clusters                             *clusterPlan
	scope                                Scope
	all, anyOf, excluded                 []predicate
	order, view, report                  string
	reverse                              bool
	fields                               []string
	top, minimum, offset, limit, maximum int
	byKey                                bool
	groupRank                            int
	groupFields                          []string
}

func (o *Options) Compile(fs *flag.FlagSet) (*Plan, error) {
	set := map[string]bool{}
	fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
	s := o.scope
	active := set["calendar-zone"] || o.hasGroupTests() || len(o.links) > 0 || len(o.excerpts) > 0 || set["cluster-by"] || set["cluster-match"] || set["keep"] || len(o.all)+len(o.anyOf)+len(o.excluded) > 0 || set["view"] || set["fields"] || set["sort"] || set["top"] || set["min-count"] || set["report"] || set["group-order"] || set["group-fields"] || set["max-count"]
	if !active && !(s.Local && (set["limit"] || set["cursor"] || s.DraftList && set["query"])) {
		return nil, nil
	}
	p := &Plan{
		scope: s, order: strings.TrimPrefix(o.sort, "-"), reverse: strings.HasPrefix(o.sort, "-"),
		report: o.report, top: o.top, minimum: o.minimum,
	}
	if set["sort"] && !slices.Contains(s.orders(), p.order) {
		return nil, fmt.Errorf("invalid --sort for this command")
	}
	if set["report"] {
		if !slices.Contains(s.reports(), o.report) {
			return nil, fmt.Errorf("invalid --report for this command")
		}
		if set["sort"] || set["view"] || set["fields"] || set["cursor"] || set["limit"] {
			return nil, fmt.Errorf("--report cannot be combined with row output, sorting or paging")
		}
	}
	if set["top"] || set["min-count"] {
		if p.report == "" || p.report == "summary" || p.report == "count" {
			return nil, fmt.Errorf("--top and --min-count require a grouped --report")
		}
		if set["top"] && p.top <= 0 || p.minimum <= 0 {
			return nil, fmt.Errorf("--top and --min-count must be positive")
		}
	}
	if err := p.configureGroups(o, set); err != nil {
		return nil, err
	}
	if set["view"] && set["fields"] {
		return nil, fmt.Errorf("choose --view or --fields")
	}
	p.view = "envelope"
	if set["view"] {
		if !slices.Contains(s.views(), o.view) {
			return nil, fmt.Errorf("invalid --view for this command")
		}
		p.view = o.view
	}
	excerpts, err := o.excerpts.compile(p.view)
	if err != nil {
		return nil, err
	}
	p.excerpts = excerpts
	p.links, err = o.links.compile(p.view)
	if err != nil {
		return nil, err
	}
	if set["fields"] {
		p.view = "fields"
		valid := s.fields()
		for _, key := range strings.Split(o.fields, ",") {
			key = strings.TrimSpace(key)
			if !slices.Contains(valid, key) || slices.Contains(p.fields, key) {
				return nil, fmt.Errorf("unknown, unavailable or repeated field %q", key)
			}
			p.fields = append(p.fields, key)
		}
	}
	if err := p.configureClusters(o.clusters); err != nil {
		return nil, err
	}
	if !s.Local {
		p.limit = 50
	}
	if set["limit"] {
		n, err := strconv.Atoi(fs.Lookup("limit").Value.String())
		if err != nil || n < 1 || n > 500 {
			return nil, fmt.Errorf("--limit must be 1 to 500")
		}
		p.limit = n
	}
	if set["cursor"] {
		v := fs.Lookup("cursor").Value.String()
		n, err := strconv.ParseUint(v, 10, strconv.IntSize-1)
		if err != nil {
			return nil, fmt.Errorf("--cursor must be a nonnegative decimal offset")
		}
		p.offset = int(n)
	}
	for _, group := range []struct {
		values []string
		target *[]predicate
	}{{o.all, &p.all}, {o.anyOf, &p.anyOf}, {o.excluded, &p.excluded}} {
		for _, v := range group.values {
			f, err := s.compile(v)
			if err != nil {
				return nil, err
			}
			*group.target = append(*group.target, f)
		}
	}
	if err := p.configureCalendar(o); err != nil {
		return nil, err
	}
	return p, nil
}

func (o *Options) hasGroupTests() bool {
	return len(o.groupAll)+len(o.groupAny)+len(o.groupExclude) > 0
}
