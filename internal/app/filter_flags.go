package app

import "flag"

type localFilterCreateFlags struct {
	name      string
	containsQ string
	addTag    string
}

func newLocalFilterCreateFlags() (*flag.FlagSet, *localFilterCreateFlags) {
	opts := &localFilterCreateFlags{}
	fs := newLeafFlagSet("filter create")
	fs.StringVar(&opts.name, "name", "", "name")
	fs.StringVar(&opts.containsQ, "contains", "", "subject/body contains")
	fs.StringVar(&opts.addTag, "add-tag", "", "tag to add")
	return fs, opts
}

func newFilterIDFlags(path string) (*flag.FlagSet, *string) {
	fs := newLeafFlagSet(path)
	return fs, fs.String("filter-id", "", "filter id")
}
