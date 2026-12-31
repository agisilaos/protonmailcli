package mailview

import (
	"flag"
	"fmt"
	"maps"
	"slices"
	"strings"
)

type clusterOptions struct {
	by, keep, match []string
}

type clusterPlan struct {
	key     clusterKey
	pick    *selection
	tests   []func(*cluster) bool
	details bool
}

func namesOf[T any](m map[string]T) []string { return slices.Sorted(maps.Keys(m)) }

func (s Scope) clusterKeys() map[string]clusterKey {
	keys := maps.Clone(commonKeys)
	if s.sender() {
		maps.Copy(keys, senderKeys)
	}
	return keys
}

func (s Scope) clusterTests() map[string]func(*cluster) bool {
	tests := maps.Clone(commonTests)
	if s.sender() {
		maps.Copy(tests, senderTests)
	}
	return tests
}

func (s Scope) clusterColumns() []string {
	names := namesOf(clusterColumns)
	if !s.sender() {
		names = slices.DeleteFunc(names, func(k string) bool { return k == "cluster-senders" || k == "cluster-sender-domains" })
	}
	return names
}

func (o *Options) bindClusters(fs *flag.FlagSet) {
	add := func(key, help string, dst *[]string) {
		fs.Func(key, help, func(v string) error { *dst = append(*dst, v); return nil })
	}
	add("cluster-by", "group matching rows before paging or reporting, skipping missing keys: "+strings.Join(namesOf(o.scope.clusterKeys()), ", "), &o.clusters.by)
	add("cluster-match", "require a property of the whole cluster (repeat for AND): "+strings.Join(namesOf(o.scope.clusterTests()), ", "), &o.clusters.match)
	add("keep", "retain one eligible row per cluster (default all rows): "+strings.Join(namesOf(selections), ", "), &o.clusters.keep)
}

func (p *Plan) configureClusters(o clusterOptions) error {
	details := slices.ContainsFunc(p.fields, func(k string) bool {
		return strings.HasPrefix(k, "cluster-") && k != "cluster-count" && k != "cluster-id"
	})
	if len(o.by) == 0 {
		if p.order == "cluster" || slices.ContainsFunc(p.fields, func(k string) bool { return clusterColumns[k] != nil }) || len(o.keep)+len(o.match) > 0 {
			return fmt.Errorf("cluster sorting, cluster fields, --keep and --cluster-match require --cluster-by")
		}
		return nil
	}
	if len(o.by) != 1 || len(o.keep) > 1 {
		return fmt.Errorf("use --cluster-by and --keep at most once")
	}
	c := &clusterPlan{key: p.scope.clusterKeys()[o.by[0]], details: details}
	if c.key == nil {
		return fmt.Errorf("unknown or unavailable --cluster-by %q", o.by[0])
	}
	if len(o.keep) > 0 {
		pick, ok := selections[o.keep[0]]
		if !ok {
			return fmt.Errorf("unknown --keep selection %q", o.keep[0])
		}
		c.pick = &pick
	}
	tests := p.scope.clusterTests()
	for _, key := range o.match {
		if tests[key] == nil {
			return fmt.Errorf("unknown, unavailable or repeated --cluster-match %q", key)
		}
		c.tests = append(c.tests, tests[key])
		delete(tests, key)
		if key != "repeated" && key != "singleton" {
			c.details = true
		}
	}
	p.clusters = c
	return nil
}

// Visit each record in input order for both selection and output. Equal
// Bridge UIDs retain their fetch order even if different keys compare equal.
func (p *Plan) clusterRows(rows []*Record, data map[string]any) []*Record {
	c := p.clusters
	groups := map[pair]*cluster{}
	missing := 0
	for _, r := range rows {
		key := c.key(r)
		if key.left == "" {
			missing++
			continue
		}
		g := groups[key]
		if g == nil {
			g = &cluster{anchor: r, ordinal: len(groups)}
			groups[key] = g
		}
		r.cluster = g
		g.count++
		if p.tie(r, g.anchor) < 0 {
			g.anchor = r
		}
		if c.details {
			g.observe(p, r)
		}
		if c.pick != nil {
			g.choose(p, c.pick, r)
		}
	}
	data["clustered"] = len(rows) - missing
	data["unclustered"] = missing
	for _, g := range groups {
		g.include = true
		for _, test := range c.tests {
			if !test(g) {
				g.include = false
				break
			}
		}
	}
	return slices.DeleteFunc(rows, func(r *Record) bool {
		g := r.cluster
		return g == nil || !g.include || c.pick != nil && g.chosen != r
	})
}
