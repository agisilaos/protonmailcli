package app

import (
	"cmp"
	"flag"
	"fmt"
	"slices"
	"strings"

	"protonmailcli/internal/mailview"
	"protonmailcli/internal/model"
)

type inventoryFlags struct {
	query, prefix, kind, order, tag, pattern string
	active                                   bool
}

func inventoryOptions(path string, fs *flag.FlagSet) *inventoryFlags {
	opts := &inventoryFlags{}
	fs.StringVar(&opts.query, "query", "", "case-insensitive substring in name, username or mailbox ID")
	switch path {
	case "bridge account list":
		fs.BoolVar(&opts.active, "active", false, "only the selected username")
	case "filter list":
		fs.StringVar(&opts.tag, "add-tag", "", "exact target tag")
		fs.StringVar(&opts.pattern, "contains", "", "case-insensitive substring in the rule's match text")
		fs.StringVar(&opts.order, "sort", "", "order rules by name or created (oldest first)")
	case "mailbox list":
		fs.StringVar(&opts.kind, "kind", "", "system or custom")
		fs.StringVar(&opts.order, "sort", "", "order mailboxes by name")
		fallthrough
	case "tag list":
		fs.StringVar(&opts.prefix, "prefix", "", "case-insensitive name prefix")
	}
	return opts
}

func (o *inventoryFlags) validate(path string, fs *flag.FlagSet) error {
	if flagWasSet(fs, "kind") && o.kind != "system" && o.kind != "custom" {
		return fmt.Errorf("--kind must be system or custom")
	}
	if flagWasSet(fs, "sort") && o.order != "name" && !(path == "filter list" && o.order == "created") {
		return fmt.Errorf("invalid --sort for %s", path)
	}
	for _, name := range []string{"prefix", "query", "add-tag", "contains"} {
		if flagWasSet(fs, name) && fs.Lookup(name).Value.String() == "" {
			return fmt.Errorf("--%s cannot be empty", name)
		}
	}
	return nil
}

func (o *inventoryFlags) includes(name string) bool {
	return strings.Contains(mailview.Fold(name), mailview.Fold(o.query))
}

func (o *inventoryFlags) starts(name string) bool {
	return strings.HasPrefix(mailview.Fold(name), mailview.Fold(o.prefix))
}

// Filter only fresh result slices. The underlying state and mailbox resolution
// inventory must remain unchanged.
func (o *inventoryFlags) mailboxes(boxes []mailboxInfo) []mailboxInfo {
	if o == nil {
		return boxes
	}
	boxes = slices.DeleteFunc(boxes, func(b mailboxInfo) bool {
		return o.kind != "" && b.Kind != o.kind || !o.starts(b.Name) || !(o.includes(b.Name) || o.includes(b.ID))
	})
	if o.order == "name" {
		slices.SortStableFunc(boxes, func(a, b mailboxInfo) int { return strings.Compare(a.Name, b.Name) })
	}
	return boxes
}

func (o *inventoryFlags) tags(names []string) []string {
	if o == nil {
		return names
	}
	return slices.DeleteFunc(names, func(s string) bool { return !o.starts(s) || !o.includes(s) })
}

func (o *inventoryFlags) rules(rules []model.Filter) []model.Filter {
	if o == nil {
		return rules
	}
	rules = slices.DeleteFunc(rules, func(f model.Filter) bool {
		return !o.includes(f.Name) || o.tag != "" && o.tag != f.AddTag || !strings.Contains(mailview.Fold(f.Contains), mailview.Fold(o.pattern))
	})
	slices.SortFunc(rules, func(a, b model.Filter) int {
		if o.order == "created" {
			return cmp.Or(a.CreatedAt.Compare(b.CreatedAt), strings.Compare(a.ID, b.ID))
		}
		return cmp.Or(strings.Compare(a.Name, b.Name), strings.Compare(a.ID, b.ID))
	})
	return rules
}
