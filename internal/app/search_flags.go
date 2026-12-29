package app

import "flag"

type listFlags struct {
	from   string
	to     string
	after  string
	before string
	limit  int
	cursor string
}

func (opts *listFlags) register(fs *flag.FlagSet) {
	fs.StringVar(&opts.from, "from", "", "from filter")
	fs.StringVar(&opts.to, "to", "", "to filter")
	fs.StringVar(&opts.after, "after", "", "on or after this day (YYYY-MM-DD or RFC3339)")
	fs.StringVar(&opts.before, "before", "", "before this day (exclusive, YYYY-MM-DD or RFC3339)")
	fs.IntVar(&opts.limit, "limit", 50, "page size up to 500 (Bridge still fetches all matches)")
	fs.StringVar(&opts.cursor, "cursor", "", "nextCursor from the same search criteria")
}

type imapSearchFlags struct {
	query   string
	mailbox string
	listFlags
	subject string
	hasTag  string
	unread  bool
	sinceID string
}

func newIMAPSearchFlags() (*flag.FlagSet, *imapSearchFlags) {
	opts := &imapSearchFlags{}
	fs := newLeafFlagSet("search")
	fs.StringVar(&opts.query, "query", "", "query")
	fs.StringVar(&opts.mailbox, "mailbox", "", "mailbox name (messages only)")
	opts.listFlags.register(fs)
	fs.StringVar(&opts.subject, "subject", "", "subject filter")
	fs.StringVar(&opts.hasTag, "has-tag", "", "imap keyword/tag")
	fs.BoolVar(&opts.unread, "unread", false, "only unread messages")
	fs.StringVar(&opts.sinceID, "since-id", "", "minimum UID (inclusive)")
	return fs, opts
}

type localSearchFlags struct {
	query string
}

func newLocalSearchFlags() (*flag.FlagSet, *localSearchFlags) {
	opts := &localSearchFlags{}
	fs := newLeafFlagSet("search")
	fs.StringVar(&opts.query, "query", "", "query")
	return fs, opts
}
