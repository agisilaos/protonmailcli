package app

import "flag"

func tagUpdateFlags() *flag.FlagSet {
	fs := newLeafFlagSet("tag add/remove")
	fs.String("message-id", "", "message id")
	fs.String("tag", "", "tag name")
	return fs
}

func tagCreateFlags() *flag.FlagSet {
	fs := newLeafFlagSet("tag create")
	fs.String("name", "", "tag name")
	return fs
}

func mailboxResolveFlags() *flag.FlagSet {
	fs := newLeafFlagSet("mailbox resolve")
	fs.String("name", "", "mailbox id or name")
	return fs
}
