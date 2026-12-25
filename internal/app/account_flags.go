package app

import "flag"

type setupFlags struct {
	credentialStore, certFile string
	interactive               bool
	nonInteractive            bool
	host                      string
	smtpPort                  int
	smtpImplicitTLS           bool
	imapPort                  int
	username                  string
	passwordFile              string
	profile                   string
}

func newSetupFlags() (*flag.FlagSet, *setupFlags) {
	opts := &setupFlags{}
	fs := newLeafFlagSet("setup")
	fs.StringVar(&opts.credentialStore, "credential-store", "", "keychain or file (new interactive macOS setups use keychain)")
	fs.StringVar(&opts.certFile, "tls-cert-file", "", "trusted Bridge public certificate PEM path")
	fs.BoolVar(&opts.interactive, "interactive", false, "interactive prompts")
	fs.BoolVar(&opts.nonInteractive, "non-interactive", false, "disable prompts")
	fs.StringVar(&opts.host, "bridge-host", "127.0.0.1", "Bridge host")
	fs.IntVar(&opts.smtpPort, "bridge-smtp-port", 1025, "Bridge SMTP port (1-65535)")
	fs.BoolVar(&opts.smtpImplicitTLS, "smtp-implicit-tls", false, "start TLS before the SMTP greeting (default STARTTLS)")
	fs.IntVar(&opts.imapPort, "bridge-imap-port", 1143, "Bridge IMAP port (1-65535)")
	fs.StringVar(&opts.username, "username", "", "Bridge username/email")
	fs.StringVar(&opts.passwordFile, "smtp-password-file", "", "path to Bridge SMTP password file")
	fs.StringVar(&opts.profile, "profile", "default", "Profile name")
	return fs, opts
}

func bridgeAccountUseFlags() *flag.FlagSet {
	fs := newLeafFlagSet("bridge account use")
	fs.String("username", "", "bridge account username/email")
	return fs
}

func authLoginFlags() *flag.FlagSet {
	fs := newLeafFlagSet("auth login")
	fs.String("username", "", "Bridge username/email")
	fs.String("password-file", "", "path to Bridge password file")
	return fs
}

func logoutFlags() (*flag.FlagSet, *bool) {
	fs := newLeafFlagSet("auth logout")
	return fs, fs.Bool("yes", false, "remove the current account's Keychain item without confirmation")
}

func migrateFlags() *flag.FlagSet {
	fs := newLeafFlagSet("auth migrate")
	fs.String("to", "", "credential destination (keychain)")
	return fs
}
