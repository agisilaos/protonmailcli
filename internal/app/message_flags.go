package app

import "flag"

type imapMessageGetFlags struct {
	id           string
	passwordFile string
}

func newIMAPMessageGetFlags() (*flag.FlagSet, *imapMessageGetFlags) {
	opts := &imapMessageGetFlags{}
	fs := newLeafFlagSet("message get")
	fs.StringVar(&opts.id, "message-id", "", "message id")
	fs.StringVar(&opts.passwordFile, "password-file", "", "path to Bridge password file for this IMAP read")
	return fs, opts
}

type imapMessageFollowUpFlags struct {
	msgID   string
	to      sliceFlag
	subject string
	bodyFlags
	idempotencyKey string
}

func newIMAPMessageFollowUpFlags() (*flag.FlagSet, *imapMessageFollowUpFlags) {
	opts := &imapMessageFollowUpFlags{}
	fs := newLeafFlagSet("message follow-up")
	fs.StringVar(&opts.msgID, "message-id", "", "message id")
	fs.StringVar(&opts.subject, "subject", "", "subject override")
	opts.bodyFlags.register(fs)
	registerIdempotencyKey(fs, &opts.idempotencyKey)
	registerRecipients(fs, &opts.to)
	return fs, opts
}

type sendFlags struct {
	draftID      string
	confirm      string
	force        bool
	passwordFile string
}

func (opts *sendFlags) register(fs *flag.FlagSet) {
	fs.StringVar(&opts.draftID, "draft-id", "", "draft id")
	fs.StringVar(&opts.confirm, "confirm-send", "", "confirmation token")
	fs.BoolVar(&opts.force, "force", false, "force send without confirm token")
	fs.StringVar(&opts.passwordFile, "smtp-password-file", "", "path to smtp password file")
}

type imapMessageSendFlags struct {
	sendFlags
	idempotencyKey string
}

func newIMAPMessageSendFlags() (*flag.FlagSet, *imapMessageSendFlags) {
	opts := &imapMessageSendFlags{}
	fs := newLeafFlagSet("message send")
	opts.sendFlags.register(fs)
	registerIdempotencyKey(fs, &opts.idempotencyKey)
	return fs, opts
}

func newLocalMessageSendFlags() (*flag.FlagSet, *sendFlags) {
	opts := &sendFlags{}
	fs := newLeafFlagSet("message send")
	opts.register(fs)
	return fs, opts
}

type imapMessageSendManyFlags struct {
	manifestFlags
	passwordFile   string
	idempotencyKey string
}

func newIMAPMessageSendManyFlags() (*flag.FlagSet, *imapMessageSendManyFlags) {
	opts := &imapMessageSendManyFlags{}
	fs := newLeafFlagSet("message send-many")
	opts.manifestFlags.register(fs)
	fs.StringVar(&opts.passwordFile, "smtp-password-file", "", "path to smtp password file")
	registerIdempotencyKey(fs, &opts.idempotencyKey)
	return fs, opts
}

func newLocalMessageSendManyFlags() (*flag.FlagSet, *manifestFlags) {
	opts := &manifestFlags{}
	fs := newLeafFlagSet("message send-many")
	opts.register(fs)
	return fs, opts
}
