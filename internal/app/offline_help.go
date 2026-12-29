package app

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"io"
	"slices"
	"strings"

	"protonmailcli/internal/eml"
)

func (cmd *leafCommand) offlineHelp(g globalOptions, stdout io.Writer) (any, bool, error) {
	rest := cmd.args
	if path := groupHelp(rest); path != "" {
		return renderFlagHelp(newLeafFlagSet(path), g, path, stdout)
	}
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

type commandGroup struct {
	path, actions, guide string
}

var commandGroups = []commandGroup{
	{"eml", eml.Actions, "Inspect one saved message offline. Use --file or --stdin. No configuration or Bridge needed."},
	{"bridge", "account", "Manage which Bridge username the CLI selects. Start with bridge account --help."},
	{"bridge account", "list use", "Use list to inspect the active username. Use changes the selection in this state file."},
	{"auth", "login status logout migrate", "Check status before login. Keychain operations require Bridge mode. Use migrate to import a password file into Keychain. Logout removes a Keychain password. In file mode, mail access can continue after logout."},
	{"draft", "create create-many update get list delete", "Inspect with list and get. Preview create, create-many, update or delete with --dry-run before the resource."},
	{"message", "send send-many get follow-up", "Read with get. A follow-up creates a draft. Only send and send-many submit drafts to recipients over Bridge."},
	{"search", "messages drafts", "Use messages for INBOX or a selected Bridge mailbox. Use drafts to search saved drafts."},
	{"mailbox", "list resolve", "Use list to find exact server names, then resolve to check which mailbox a name or ID selects."},
	{"tag", "list create add remove", "List existing tags first. On Bridge, create proposes a keyword and add applies it. Use remove to clear it from a message."},
	{"filter", "list create delete test apply", "Filters work on local messages. Create a rule, test its match count, then apply it to add tags."},
}

func groupHelp(args []string) string {
	if len(args) != 2 && len(args) != 3 {
		return ""
	}
	if last := args[len(args)-1]; last != "--help" && last != "-h" {
		return ""
	}
	for _, group := range commandGroups {
		if slices.Equal(args[:len(args)-1], strings.Fields(group.path)) {
			return group.path
		}
	}
	return ""
}

const inspectDraftBody = `Check the sender. Bridge uses the selected username as From and can expose it in place of a draft alias.
Inspect the decoded body with draft get first. In HTML-only drafts,
raw markup and hidden comments can become visible as plain text.`

const bridgeSendLimits = `Bridge sends use plain text and only the addresses in the To field.
They omit attachments, HTML formatting and Cc/Bcc recipients, even after a successful preview.
` + inspectDraftBody

const batchRecovery = `Use a distinct idempotency_key per row from the first attempt for individual retries.
Keep the same state and account. Reconcile earlier outcomes first because new keys
cannot identify earlier successes. Omit the command key for individual retries.`

const localCLI = "PMAIL_USE_LOCAL_STATE=1 protonmailcli --config ./simulation.toml --state ./simulation.json"

func exampleCLI() string {
	if useLocalStateMode() {
		return localCLI
	}
	return "protonmailcli"
}

func mailExample(command string) string {
	if useLocalStateMode() {
		localIDs := strings.NewReplacer(`"${DRAFT_ID:?}"`, "d_123", `"${MESSAGE_ID:?}"`, "m_123")
		return "Use separate config and state files for simulations. Replace any sample IDs.\nExample: " + localCLI + " " + localIDs.Replace(command)
	}
	return bridgeExamples("BRIDGE", command)
}

func draftCreationExample(command string) string {
	if useLocalStateMode() {
		return mailExample(command)
	}
	return `Set DRAFT_KEY to a unique key for this operation from the first attempt.
Keep the key and state. After an interrupted or uncertain creation, SMTP fallback
can leave a copy in INBOX. Check INBOX, Drafts and the original destination even
if the Drafts role changed. Use a fresh key only for a draft confirmed missing
from all those locations.
` + mailExample(command+` --idempotency-key "${DRAFT_KEY:?}"`)
}

func batchExample(command string, inspect bool) string {
	if useLocalStateMode() {
		return mailExample(command)
	}
	if inspect {
		return "Review each draft with the batch settings before previewing the manifest.\n" +
			bridgeExamples("BATCH", "draft list", `draft get --draft-id "${DRAFT_ID:?}"`, command)
	}
	return bridgeExamples("BATCH", command)
}

func bridgeExamples(scope string, commands ...string) string {
	var b strings.Builder
	fmt.Fprintf(&b, `In Bash, set %[1]s_CONFIG and %[1]s_STATE to absolute paths, %[1]s_PROFILE to the profile
and %[1]s_ACCOUNT to the exact Bridge username. Record and reuse all four values.`, scope)
	for _, command := range commands {
		for _, id := range []string{"DRAFT_ID", "MESSAGE_ID"} {
			if strings.Contains(command, id) {
				fmt.Fprintf(&b, "\nUse a JSON parser to decode the full ID before copying it from JSON output.\nRun IFS= read -r %s in Bash, then paste the decoded ID on its own line.", id)
			}
		}
		fmt.Fprintf(&b, `
Example: protonmailcli --config "${%[1]s_CONFIG:?}" --state "${%[1]s_STATE:?}" --profile "${%[1]s_PROFILE:?}" --expect-account "${%[1]s_ACCOUNT:?}" %[2]s`, scope, command)
	}
	return b.String()
}

const setupWarning = `Saving setup replaces file-based settings, including certificate paths and safety options.
To rename an existing profile, edit profile under [defaults] in the config file.
`

func commandHelpNotes(name string) string {
	if strings.HasPrefix(name, "eml ") {
		extra := ""
		if name == "eml extract" {
			extra = " --part 1"
		}
		return "Read one message offline. Output can include private content. Links and markup stay inert.\nExample: protonmailcli " + name + " --file message.eml" + extra
	}
	switch name {
	case "setup":
		if useLocalStateMode() {
			return setupWarning + `Preview setup in a separate directory. Omit --dry-run to save the simulation config there.
Use the same directory for the other local examples.
Example: ` + localCLI + ` --dry-run --no-input setup --credential-store file --username user@example.invalid`
		}
		return setupWarning + `Start Proton Mail Bridge and open your account’s mailbox details.
New interactive Bridge setups in a macOS terminal default to Keychain
when supported and no password file is supplied.
Enter the Bridge password only at the hidden prompt.
Example: protonmailcli setup --interactive
Noninteractive setup requires --username. For file credentials pass a path to --smtp-password-file.
Preview the target and settings without saving them.
Example: protonmailcli --dry-run --no-input setup --username user@example.invalid`
	case "doctor":
		return `Checks configured TLS connections and credential prerequisites without logging in.
Exit 3 indicates missing prerequisites. Exit 4 indicates a connection or TLS failure.
Before setup, checks default local ports and exits 3 for missing configuration.
Doctor checks real connections even in local simulation mode.
Example: ` + exampleCLI() + ` doctor`
	case "completion":
		return `Usage: protonmailcli completion <bash|zsh|fish>
Regenerate your installed script after upgrading the CLI.
Example: protonmailcli completion bash > protonmailcli.bash`
	case "draft list":
		return `Bridge defaults to newest UID first. Local mode returns all matches unless you set --limit.
Use --view envelope to omit bodies or --report count for the number of matches.
` + mailExample("draft list")
	case "draft create":
		return `Requires at least one --to and exactly one body source: --body, --body-file or --stdin.
A fresh preview has no saved draft ID. IMAP previews may read Bridge.
` + draftCreationExample("--dry-run draft create --to user@example.invalid --body Example")
	case "draft update":
		return `Use the full ID from draft list. Bridge replaces the original with plain text.
The replacement drops attachments, HTML formatting and Cc/Bcc recipients.
` + inspectDraftBody + `
Omit --subject or the body options to reuse the decoded subject or body.
Use --subject '' or --body '' to clear that field.
` + mailExample(`--dry-run draft update --draft-id "${DRAFT_ID:?}" --subject Example`)
	case "draft get":
		return `Copy the full --draft-id from draft list, including any mailbox prefix.
` + mailExample(`draft get --draft-id "${DRAFT_ID:?}"`)
	case "draft delete":
		return `Inspect the draft with draft get first. Reuse its exact ID for the preview.
` + mailExample(`--dry-run draft delete --draft-id "${DRAFT_ID:?}"`)
	case "draft create-many":
		return `Supply a JSON array via --file or --stdin. The schema requires a nonempty subject,
a "to" array with at least one email address and one nonempty "body" or "body_file".
For "body_file":"-", use a regular manifest file. --stdin and --file - consume stdin.
Use stdin for at most one row. A skipped row can leave its input for another recipient.
Use separate files for additional bodies. IMAP previews may read Bridge.
` + batchRecovery + `
After uncertain or interrupted Bridge creation, keep the state and keys.
Check INBOX, Drafts and the original destination even if the Drafts role changed.
Use a fresh item key only for a draft confirmed missing from all those locations.
` + batchExample("--dry-run draft create-many --file manifest.json", false)
	case "message get":
		return `Reuse the full ID from search messages. Bridge reads preserve unread status.
` + mailExample(`message get --message-id "${MESSAGE_ID:?}"`)
	case "message send":
		command := `--no-input --dry-run message send --draft-id "${DRAFT_ID:?}" --confirm-send "${DRAFT_ID:?}"`
		retry := "Local single sends do not accept an idempotency key."
		if !useLocalStateMode() {
			command += ` --idempotency-key "${SEND_KEY:?}"`
			retry = `Set SEND_KEY to a unique key for this send. Use it from the first attempt.
Unkeyed sends save no receipt. Keep the key and state file for the same operation.
If delivery is uncertain or interrupted, reconcile the original attempt before retrying.
Even an SMTP rejection after dispatch starts leaves the key pending and blocks replay.
Preserve the receipt. Use a fresh key only after independently confirming non-delivery.
A fresh key cannot identify an earlier send. Never resend a confirmed delivery.
A matching Bridge key can replay a saved receipt before the policy check.`
		}
		return `Copy the reviewed draft ID unchanged into --draft-id and --confirm-send.
Noninteractive sends require confirmation by default. Policy can disable --force.
A fresh preview checks policy and may read Bridge without sending mail.
` + retry + "\n" + bridgeSendLimits + "\n" + mailExample(command)
	case "message send-many":
		return `Supply a JSON array via --file or --stdin. Copy each reviewed draft_id into confirm_send.
Use --no-input to check noninteractive confirmation policy during a fresh preview.
IMAP previews may read Bridge. For partial success (exit 10), inspect results before retrying.
` + bridgeSendLimits + "\n" + batchRecovery + `
Retry only rows independently confirmed unsent. Exclude accepted and uncertain rows.
Keep the original item key for undispatched rows without saved intent.
A pending item key blocks the entire Bridge retry, even after SMTP rejection.
Keep the receipt. Use a fresh item key for that row only after verifying non-delivery.
` + batchExample("--no-input --dry-run message send-many --file manifest.json", true)
	case "message follow-up":
		return `Creates a draft from the original message and one body source.
Bridge needs its Message-ID header for threading. Repeat --to to override derived recipients.
` + draftCreationExample(`--dry-run message follow-up --message-id "${MESSAGE_ID:?}" --to user@example.invalid --body Example`)
	case "mailbox list":
		return `Use name for the exact mailbox spelling and id for the canonical identifier.
` + mailExample("mailbox list")
	case "mailbox resolve":
		return `An exact mailbox name wins over a canonical ID. Quote names to preserve surrounding spaces.
` + mailExample("mailbox resolve --name INBOX")
	case "search messages":
		return `Bridge searches INBOX unless you select another mailbox.
Local --query matches subject, body and recipient addresses.
` + mailExample("search messages --query Example")
	case "search drafts":
		return `Search saved drafts. Bridge discovers the Drafts mailbox automatically.
The --mailbox option belongs to search messages only.
` + mailExample("search drafts --query Example")
	case "auth status":
		if useLocalStateMode() {
			return `Use a file configuration for simulations. The loggedIn field reflects the saved session.
Example: ` + localCLI + ` auth status`
		}
		return `For files, loggedIn reflects the saved session. For Keychain, it reflects local password availability.
This check does not test IMAP login or prompt for authorization.
Example: protonmailcli auth status`
	case "auth logout":
		if useLocalStateMode() {
			return `File logout marks the session logged out and retains the password path.
Example: ` + localCLI + ` --dry-run auth logout`
		}
		return `Keychain logout requires confirmation or --yes and removes the password.
The remembered username remains listed. File logout marks the session logged out but
retains the password path. Configured credentials can still allow mail access.
` + mailExample("--dry-run auth logout")
	case "auth migrate":
		if useLocalStateMode() {
			return `Keychain migration requires Bridge mode. View the Bridge instructions without accessing your account.
Example: PMAIL_USE_LOCAL_STATE=0 protonmailcli auth migrate --help`
		}
		return `Verify and import the selected account's password file into macOS Keychain.
Migration ignores environment passwords and retains the file. Guard the account with --expect-account.
Example: protonmailcli --dry-run --expect-account user@example.invalid auth migrate --to keychain`
	case "auth login":
		if useLocalStateMode() {
			return `Local mail simulations do not require login. To preview file login, supply a test password file.
Example: ` + localCLI + ` --no-input --dry-run auth login --username user@example.invalid --password-file /path/to/test-password`
		}
		return `Keychain login verifies IMAP credentials before saving the password. Enter it at the hidden prompt.
Preview the selected Keychain account without a password prompt or IMAP check.
Example: protonmailcli --dry-run auth login
File mode only: login checks a local password file, including during preview.
Noninteractive file login needs a username and file from flags or configuration.
Example: protonmailcli --dry-run --no-input auth login --username user@example.invalid --password-file /path/to/bridge-password`
	case "bridge account list":
		return `Read data.active in JSON for the effective Bridge username when one is selected.
Example: ` + exampleCLI() + ` --json bridge account list`
	case "bridge account use":
		return `Preview the active username before saving the selection. This does not verify login.
Example: ` + exampleCLI() + ` --dry-run bridge account use --username user@example.invalid`
	case "tag list":
		return `Bridge lists user keywords from INBOX. Local mode lists saved tags.
` + mailExample("tag list")
	case "tag create":
		return `Bridge proposes a keyword without saving it. Use tag add to apply it to a message.
` + mailExample("--dry-run tag create --name Example")
	case "tag add":
		return `Use a full message ID to target its mailbox. Choose a user keyword without spaces or a system flag prefix.
` + mailExample(`--dry-run tag add --message-id "${MESSAGE_ID:?}" --tag Example`)
	case "tag remove":
		return `Remove a keyword from one message. Copy its full ID from search messages.
` + mailExample(`--dry-run tag remove --message-id "${MESSAGE_ID:?}" --tag Example`)
	case "filter list":
		return `List local rules. Use the id of a returned filter as --filter-id.
Example: ` + exampleCLI() + ` filter list`
	case "filter create":
		return `Match text in the local subject and body without regard to case. Test the rule before applying it.
Example: ` + exampleCLI() + ` --dry-run filter create --name Example --contains Example --add-tag Example`
	case "filter delete":
		return `Choose the local rule from filter list. Deleting a rule leaves existing tags in place.
Example: ` + exampleCLI() + ` --dry-run filter delete --filter-id f_123`
	case "filter test":
		return `Count matching local messages without changing their tags.
Example: ` + exampleCLI() + ` filter test --filter-id f_123`
	case "filter apply":
		return `Preview the match count and how many messages would gain a tag. Existing tags count as matches only.
Example: ` + exampleCLI() + ` --dry-run filter apply --filter-id f_123`
	default:
		// Configured Bridge search can request flag help for an unknown action.
		if strings.HasPrefix(name, "search ") {
			name = "search"
		}
		for _, group := range commandGroups {
			if group.path == name {
				return fmt.Sprintf("%s\nActions: %s\nExample: %s %s %s --help", group.guide, group.actions, exampleCLI(), name, strings.Fields(group.actions)[0])
			}
		}
		return "Example: " + exampleCLI() + " --help"
	}
}

func printHelp(w io.Writer) {
	gettingStarted := `Getting started:
  protonmailcli doctor                Check local Bridge ports before setup
  For a new config only (saving setup replaces existing file settings):
  protonmailcli setup --interactive   Enter settings from Proton Mail Bridge
  protonmailcli doctor                Check the saved settings
  To test IMAP login, replace user@example.invalid with the exact Bridge username.
  protonmailcli --expect-account user@example.invalid mailbox list`
	if useLocalStateMode() {
		gettingStarted = `Local simulation (PMAIL_USE_LOCAL_STATE=1):
  Use separate config and state files for simulations. With local settings in place,
  list simulated mailboxes without testing Bridge login.
  ` + localCLI + ` mailbox list`
	}
	fmt.Fprintln(w, `protonmailcli - Proton Mail Bridge CLI

Usage:
  protonmailcli [global flags] <resource> <action> [args]
  protonmailcli setup [flags]
  protonmailcli doctor
  protonmailcli completion <bash|zsh|fish>

`+gettingStarted+`

Resources:
  setup
  eml        `+strings.ReplaceAll(eml.Actions, " ", "|")+`
  bridge     account list|use
  auth       login|status|logout|migrate
  draft      create|create-many|update|get|list|delete
  message    send|send-many|get|follow-up
  search     messages|drafts
  mailbox    list|resolve
  tag        list|create|add|remove
  filter     list|create|delete|test|apply

For offline help, try:
  `+exampleCLI()+` draft --help
  `+exampleCLI()+` draft create --help

Global flags (place before the resource):
  --json                       Print a JSON result envelope
  --plain                      Print tab-delimited fields
  --no-input                   Disable interactive prompts and Keychain authorization UI
  -n, --dry-run                Preview changes (may read Bridge)
  --profile <name>             Set the profile in output metadata
                               New config: setup --profile <name>
                               Saving setup replaces file settings.
                               To rename, edit profile under [defaults].
  --config <path>              Read settings from this file
  --state <path>               Keep the same file for retries with saved keys
  --expect-account <username>  Bridge only: guard mail, logout or migration
  -h, --help  --version`)
}

func usageForFlagSet(fs *flag.FlagSet, name string) string {
	var b bytes.Buffer
	prev := fs.Output()
	fs.SetOutput(&b)
	fs.PrintDefaults()
	fs.SetOutput(prev)
	return strings.TrimRight("Usage of "+fs.Name()+":\n"+b.String(), "\n") + "\n\n" + commandHelpNotes(name)
}
