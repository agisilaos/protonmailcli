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

func newDraftIDFlags(path string) (*flag.FlagSet, *string) {
	fs := newLeafFlagSet(path)
	return fs, fs.String("draft-id", "", "draft id")
}

type imapDraftUpdateFlags struct {
	id      string
	subject string
	bodyFlags
}

func newIMAPDraftUpdateFlags() (*flag.FlagSet, *imapDraftUpdateFlags) {
	opts := &imapDraftUpdateFlags{}
	fs := newLeafFlagSet("draft update")
	fs.StringVar(&opts.id, "draft-id", "", "draft id")
	fs.StringVar(&opts.subject, "subject", "", "subject")
	opts.bodyFlags.register(fs)
	return fs, opts
}

type imapDraftCreateFlags struct {
	to      sliceFlag
	subject string
	bodyFlags
	idempotencyKey string
}

func newIMAPDraftCreateFlags() (*flag.FlagSet, *imapDraftCreateFlags) {
	opts := &imapDraftCreateFlags{}
	fs := newLeafFlagSet("draft create")
	fs.StringVar(&opts.subject, "subject", "", "subject")
	opts.bodyFlags.register(fs)
	registerIdempotencyKey(fs, &opts.idempotencyKey)
	registerRecipients(fs, &opts.to)
	return fs, opts
}

type localDraftCreateFlags struct {
	to      sliceFlag
	tags    sliceFlag
	subject string
	bodyFlags
}

func newLocalDraftCreateFlags() (*flag.FlagSet, *localDraftCreateFlags) {
	opts := &localDraftCreateFlags{}
	fs := newLeafFlagSet("draft create")
	fs.StringVar(&opts.subject, "subject", "", "subject")
	opts.bodyFlags.register(fs)
	registerRecipients(fs, &opts.to)
	fs.Var(&opts.tags, "tag", "tag (repeat)")
	return fs, opts
}

type imapDraftCreateManyFlags struct {
	manifestFlags
	idempotencyKey string
}

func newIMAPDraftCreateManyFlags() (*flag.FlagSet, *imapDraftCreateManyFlags) {
	opts := &imapDraftCreateManyFlags{}
	fs := newLeafFlagSet("draft create-many")
	opts.manifestFlags.register(fs)
	registerIdempotencyKey(fs, &opts.idempotencyKey)
	return fs, opts
}

func newLocalDraftCreateManyFlags() (*flag.FlagSet, *manifestFlags) {
	opts := &manifestFlags{}
	fs := newLeafFlagSet("draft create-many")
	opts.register(fs)
	return fs, opts
}
