package app

import "flag"

func filterCreateFlags() *flag.FlagSet {
	fs := newLeafFlagSet("filter create")
	fs.String("name", "", "name")
	fs.String("contains", "", "subject/body contains")
	fs.String("add-tag", "", "tag to add")
	return fs
}

func filterIDFlags(path string) *flag.FlagSet {
	fs := newLeafFlagSet(path)
	fs.String("filter-id", "", "filter id")
	return fs
}
