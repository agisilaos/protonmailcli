package app

import "flag"

func messageGetFlags() *flag.FlagSet {
	fs := newLeafFlagSet("message get")
	fs.String("message-id", "", "message id")
	fs.String("password-file", "", "path to Bridge password file for this IMAP read")
	return fs
}

type messageFollowUpFlags struct {
	msgID   string
	to      sliceFlag
	subject string
	bodyFlags
	idempotencyKey string
}

func newMessageFollowUpFlags() (*flag.FlagSet, *messageFollowUpFlags) {
	opts := &messageFollowUpFlags{}
	fs := newLeafFlagSet("message follow-up")
	fs.StringVar(&opts.msgID, "message-id", "", "message id")
	fs.StringVar(&opts.subject, "subject", "", "subject override")
	opts.bodyFlags.register(fs)
	registerIdempotencyKey(fs, &opts.idempotencyKey)
	registerRecipients(fs, &opts.to)
	return fs, opts
}

type messageSendFlags struct {
	draftID, confirm             string
	force                        bool
	passwordFile, idempotencyKey string
}

func newMessageSendFlags(local bool) (*flag.FlagSet, *messageSendFlags) {
	opts := &messageSendFlags{}
	fs := newLeafFlagSet("message send")
	fs.StringVar(&opts.draftID, "draft-id", "", "draft id")
	fs.StringVar(&opts.confirm, "confirm-send", "", "confirmation token")
	fs.BoolVar(&opts.force, "force", false, "force send without confirm token")
	fs.StringVar(&opts.passwordFile, "smtp-password-file", "", "path to smtp password file")
	if !local {
		registerIdempotencyKey(fs, &opts.idempotencyKey)
	}
	return fs, opts
}

type messageBatchFlags struct {
	manifestFlags
	passwordFile, idempotencyKey string
}

func newMessageBatchFlags(local bool) (*flag.FlagSet, *messageBatchFlags) {
	opts := &messageBatchFlags{}
	fs := newLeafFlagSet("message send-many")
	opts.manifestFlags.register(fs)
	if !local {
		fs.StringVar(&opts.passwordFile, "smtp-password-file", "", "path to smtp password file")
		registerIdempotencyKey(fs, &opts.idempotencyKey)
	}
	return fs, opts
}
