package app

import "flag"

type imapDraftListFlags struct {
	query string
	listFlags
}

func newIMAPDraftListFlags() (*flag.FlagSet, *imapDraftListFlags) {
	opts := &imapDraftListFlags{}
	fs := newLeafFlagSet("draft list")
	fs.StringVar(&opts.query, "query", "", "text query")
	opts.listFlags.register(fs)
	return fs, opts
}

func draftIDFlags(path string) *flag.FlagSet {
	fs := newLeafFlagSet(path)
	fs.String("draft-id", "", "draft id")
	return fs
}

type draftUpdateFlags struct {
	subject string
	bodyFlags
}

func newDraftUpdateFlags() (*flag.FlagSet, *draftUpdateFlags) {
	opts := &draftUpdateFlags{}
	fs := newLeafFlagSet("draft update")
	fs.String("draft-id", "", "draft id")
	fs.StringVar(&opts.subject, "subject", "", "subject")
	opts.bodyFlags.register(fs)
	return fs, opts
}

type draftCreateFlags struct {
	to, tags sliceFlag
	subject  string
	bodyFlags
	idempotencyKey string
}

func newDraftCreateFlags(local bool) (*flag.FlagSet, *draftCreateFlags) {
	opts := &draftCreateFlags{}
	fs := newLeafFlagSet("draft create")
	fs.StringVar(&opts.subject, "subject", "", "subject")
	opts.bodyFlags.register(fs)
	registerRecipients(fs, &opts.to)
	if local {
		fs.Var(&opts.tags, "tag", "tag (repeat)")
	} else {
		registerIdempotencyKey(fs, &opts.idempotencyKey)
	}
	return fs, opts
}

type draftBatchFlags struct {
	manifestFlags
	idempotencyKey string
}

func newDraftBatchFlags(local bool) (*flag.FlagSet, *draftBatchFlags) {
	opts := &draftBatchFlags{}
	fs := newLeafFlagSet("draft create-many")
	opts.manifestFlags.register(fs)
	if !local {
		registerIdempotencyKey(fs, &opts.idempotencyKey)
	}
	return fs, opts
}
