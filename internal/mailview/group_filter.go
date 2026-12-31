package mailview

import (
	"cmp"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

type groupTest func(group, groupTotals) bool
type groupFilters struct{ all, anyOf, exclude []groupTest }

func (f groupFilters) accept(g group, t groupTotals) bool {
	pass := func(test groupTest) bool { return test(g, t) }
	for _, test := range f.all {
		if !pass(test) {
			return false
		}
	}
	return (len(f.anyOf) == 0 || slices.ContainsFunc(f.anyOf, pass)) && !slices.ContainsFunc(f.exclude, pass)
}

func (p *Plan) numericColumn(k string) (func(group, groupTotals) int64, error) {
	if k == "count" {
		return func(g group, _ groupTotals) int64 { return int64(g.Count) }, nil
	}
	i := slices.Index(p.groupFields, k)
	if i < 0 || k == "first" || k == "last" {
		return nil, fmt.Errorf("expected count or a selected numeric group field, got %q", k)
	}
	return func(_ group, t groupTotals) int64 { return t[i].number }, nil
}

func (p *Plan) groupTest(spec string) (groupTest, error) {
	k, v, _ := strings.Cut(spec, "=")
	if v == "" {
		return nil, fmt.Errorf("group test needs name=value")
	}
	switch k {
	case "key":
		return func(g group, _ groupTotals) bool { return g.Key == v }, nil
	case "prefix":
		return func(g group, _ groupTotals) bool { return strings.HasPrefix(g.Key, v) }, nil
	case "suffix":
		return func(g group, _ groupTotals) bool { return strings.HasSuffix(g.Key, v) }, nil
	case "contains":
		return func(g group, _ groupTotals) bool { return strings.Contains(g.Key, v) }, nil
	case "regex":
		re, err := regexp.Compile(v)
		if err != nil {
			return nil, fmt.Errorf("invalid group regex: %w", err)
		}
		return func(g group, _ groupTotals) bool { return re.MatchString(g.Key) }, nil
	case "min", "max", "eq", "above", "below", "same":
		name, rhs, ok := strings.Cut(v, ":")
		if !ok {
			return nil, fmt.Errorf("%s requires FIELD:VALUE", k)
		}
		left, err := p.numericColumn(name)
		if err != nil {
			return nil, err
		}
		if k == "min" || k == "max" || k == "eq" {
			n, err := strconv.ParseUint(rhs, 10, 63)
			if err != nil {
				return nil, fmt.Errorf("expected a nonnegative decimal integer up to 9223372036854775807")
			}
			return func(g group, t groupTotals) bool {
				x := left(g, t)
				switch k {
				case "min":
					return x >= int64(n)
				case "max":
					return x <= int64(n)
				default:
					return x == int64(n)
				}
			}, nil
		}
		right, err := p.numericColumn(rhs)
		if err != nil {
			return nil, err
		}
		return func(g group, t groupTotals) bool {
			a, b := left(g, t), right(g, t)
			switch k {
			case "above":
				return a > b
			case "below":
				return a < b
			default:
				return a == b
			}
		}, nil
	}
	return nil, fmt.Errorf("unknown group test %q", k)
}

func (p *Plan) configureGroupOrder(order string) error {
	direction, key, explicit := strings.Cut(order, ":")
	if !explicit {
		key = order
	} else if direction != "asc" && direction != "desc" {
		return fmt.Errorf("unknown --group-order direction")
	}
	p.groupAscending = direction == "asc" || (!explicit && key == "key")
	p.byKey = key == "key"
	if p.byKey || key == "count" {
		return nil
	}
	p.groupRank = slices.Index(p.groupFields, key)
	p.groupDate = key == "first" || key == "last"
	if p.groupRank < 0 || p.groupDate && !explicit {
		return fmt.Errorf("--group-order needs count, key or a selected group field with an explicit direction for dates")
	}
	return nil
}

func (p *Plan) compareGroups(a, b group, extras map[string]groupTotals) int {
	var diff int
	switch {
	case p.byKey:
		diff = strings.Compare(a.Key, b.Key)
	case p.groupRank < 0:
		diff = cmp.Compare(a.Count, b.Count)
	default:
		x, y := extras[a.Key][p.groupRank], extras[b.Key][p.groupRank]
		if p.groupDate {
			if x.date.IsZero() != y.date.IsZero() {
				if x.date.IsZero() {
					return 1
				}
				return -1
			}
			diff = x.date.Compare(y.date)
		} else {
			diff = cmp.Compare(x.number, y.number)
		}
	}
	if diff == 0 {
		return strings.Compare(a.Key, b.Key)
	}
	if !p.groupAscending {
		return -diff
	}
	return diff
}
