package app

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"io"
	"strings"
)

func (cmd *leafCommand) offlineHelp(g globalOptions, stdout io.Writer) (any, bool, error) {
	rest := cmd.args
	// A possible help flag may be a value or follow "--". Only the
	// command's flag parser can decide whether it actually requests help.
	for i := 1; i < len(rest); i++ {
		arg := rest[i]
		if len(arg) < 2 || arg[0] != '-' {
			continue
		}
		name := strings.TrimPrefix(arg[1:], "-")
		if !strings.HasPrefix(name, "h") {
			continue
		}
		name, _, _ = strings.Cut(name, "=")
		switch name {
		case "h", "help":
			cmd.parse()
			if errors.Is(cmd.parseErr, flag.ErrHelp) {
				return renderFlagHelp(cmd.flags, g, cmd.path, stdout)
			}
			return nil, false, nil
		}
	}
	return nil, false, nil
}

func commandHelpNotes(name string) string {
	switch name {
	case "setup":
		return "Start Proton Mail Bridge and open your account’s mailbox details.\nOn macOS, new terminal setups use Keychain. Enter the Bridge password only at the hidden prompt.\nExample: protonmailcli setup --interactive\nNoninteractive setup requires --username. For file credentials pass a path to --smtp-password-file.\nExample: protonmailcli --no-input setup --username user@example.invalid"
	case "doctor":
		return "Checks configured TLS connections and credential prerequisites without logging in.\nBefore setup, checks default local ports and exits 3 for missing configuration.\nExample: protonmailcli doctor"
	case "completion":
		return "Usage: protonmailcli completion <bash|zsh|fish>\nExample: protonmailcli completion bash > protonmailcli.bash"
	case "draft create":
		return "Requires at least one --to and exactly one body source: --body, --body-file or --stdin.\nExample: protonmailcli --dry-run draft create --to user@example.invalid --body Example\nIMAP previews may read Bridge; help does not."
	case "draft update":
		return "Requires --draft-id; supply the subject or body fields to update.\nExample: protonmailcli --dry-run draft update --draft-id 123 --subject Example"
	case "draft get", "draft delete":
		return "Requires --draft-id.\nExample: protonmailcli " + name + " --draft-id 123"
	case "draft create-many", "message send-many":
		return "Requires a manifest via --file or --stdin. Review all recipients and confirmation fields before execution.\nExample: protonmailcli --dry-run " + name + " --file manifest.json\nIMAP previews may read Bridge; help does not."
	case "message get":
		return "Requires --message-id.\nExample: protonmailcli message get --message-id 123"
	case "message send":
		return "Requires --draft-id. Noninteractive confirmation policy may require matching --confirm-send or --force.\nExample: protonmailcli --dry-run message send --draft-id 123 --confirm-send 123\nA preview may read Bridge and validates send policy; it does not send mail."
	case "message follow-up":
		return "Requires --message-id and one body source; creates a follow-up draft. Recipients are derived from the original message unless --to overrides them.\nExample: protonmailcli --dry-run message follow-up --message-id 123 --to user@example.invalid --body Example"
	case "mailbox resolve":
		return "Requires --name.\nExample: protonmailcli mailbox resolve --name Inbox"
	case "search":
		return "Select messages or drafts; optional filters narrow results.\nExample: protonmailcli search messages --query Example"
	case "auth status":
		return "Check local credential availability without a login or authorization prompt.\nExample: protonmailcli auth status"
	case "auth logout":
		return "Remove the selected account's CLI-owned Keychain password after confirmation. File credentials are retained.\nExample: protonmailcli --dry-run auth logout"
	case "auth migrate":
		return "Verify the current account's password file and store the password in macOS Keychain. The original file is retained.\nExample: protonmailcli --dry-run auth migrate --to keychain"
	case "auth login":
		return "For Keychain accounts, enter a password in the terminal to verify and save it.\nFor file accounts, use --username or the configured username. Noninteractive login also needs --password-file or a configured password file; interactive login can prompt for missing values.\nExample: protonmailcli --no-input auth login --username user@example.invalid --password-file /path/to/bridge-password"
	case "bridge account use":
		return "Requires --username.\nExample: protonmailcli " + name + " --username user@example.invalid"
	case "tag create":
		return "Requires --name.\nExample: protonmailcli --dry-run tag create --name Example"
	case "tag add/remove":
		return "Requires --message-id and --tag.\nExample: protonmailcli --dry-run tag add --message-id 123 --tag Example"
	case "filter create":
		return "Requires --name, --contains and --add-tag.\nExample: protonmailcli --dry-run filter create --name Example --contains Example --add-tag Example"
	case "filter delete", "filter test/apply":
		return "Requires --filter-id.\nExample: protonmailcli filter test --filter-id example"
	default:
		return "Example: protonmailcli " + name
	}
}

func printHelp(w io.Writer) {
	fmt.Fprintln(w, `protonmailcli - Proton Mail Bridge CLI

Usage:
  protonmailcli [global flags] <resource> <action> [args]
  protonmailcli setup [flags]
  protonmailcli doctor
  protonmailcli completion <bash|zsh|fish>

Getting started:
  protonmailcli doctor                Check local Bridge ports before setup
  protonmailcli setup --interactive   Enter settings from Proton Mail Bridge
  protonmailcli doctor                Check the saved settings
  protonmailcli mailbox list          Test IMAP login without reading messages

Resources:
  setup
  bridge     account list|use
  auth       login|status|logout|migrate
  draft      create|create-many|update|get|list|delete
  message    send|send-many|get|follow-up
  search     messages|drafts
  mailbox    list|resolve
  tag        list|create|add|remove
  filter     list|create|delete|test|apply

Global flags:
  --json --plain --no-input --dry-run --profile <name> --config <path> --state <path>
  --expect-account <username>  Require this Bridge account for mail, logout or migration
  -h, --help  --version`)
}

func usageForFlagSet(fs *flag.FlagSet) string {
	var b bytes.Buffer
	prev := fs.Output()
	fs.SetOutput(&b)
	fs.PrintDefaults()
	fs.SetOutput(prev)
	return strings.TrimRight("Usage of "+fs.Name()+":\n"+b.String(), "\n") + "\n\n" + commandHelpNotes(fs.Name())
}
