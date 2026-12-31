# CLI reference

## Usage

```text
protonmailcli [global flags] <resource> <action> [args]
protonmailcli setup [flags]
protonmailcli doctor
protonmailcli completion <bash|zsh|fish>
```

## Global flags

- `-h, --help`
- `--version`
- `--json`
- `--plain`
- `--no-input`
- `-n, --dry-run`
- `--profile <name>` sets output metadata. Use `setup --profile <name>` for a new configuration. To rename an existing profile, edit `profile` under `[defaults]` in the TOML file.
- `--config <path>`
- `--state <path>`
- `--expect-account <username>` requires an exact match with the effective Bridge username for draft, message, search, mailbox, tag, `auth logout` and `auth migrate` commands. File logout also checks the stored session username when present. A mismatch exits 2 before Bridge access or receipt replay. Local-state mode rejects this option.

Place global flags before the resource. Unknown flags and unexpected positional
arguments on known leaf commands exit 2 before configuration or state access.
A value beginning with a dash remains a value, as in `--body --json`.

Command help is available before configuration, state loading or Bridge
access. For example, `draft create --help` shows usage. In
`draft create --subject --help`, the parser consumes `--help` as the subject
value. A `--` terminator also ends flag parsing. Offline help uses explicit output
and profile flags or human output by default.
It does not load saved preferences. Machine help includes `help` and `usage`.

Use a group name followed by `-h` or `--help` to see its actions offline, including
`bridge account --help`. Group help uses the same machine envelope as leaf help.
Bridge mail examples use Bash. Set `BRIDGE_CONFIG` and `BRIDGE_STATE` to absolute
paths, `BRIDGE_PROFILE` to the profile and `BRIDGE_ACCOUNT` to the exact Bridge
username. Batch examples use `BATCH_CONFIG`, `BATCH_STATE`, `BATCH_PROFILE` and
`BATCH_ACCOUNT` as in the [batch workflow](agent-manifest-schemas.md#recommended-agent-workflow).
Record and reuse the same four values across commands and retries.
When reviewing a batch, use the batch settings for `draft list` and `draft get`
as shown in `message send-many --help`. A draft ID can occur in multiple accounts.
Use the full ID from the relevant listing in place of example IDs. Run send
previews with `--no-input` to check noninteractive confirmation policy.
In local mode the root guide shows a simulated listing instead of an IMAP login check.
Local mail examples repeat `PMAIL_USE_LOCAL_STATE=1` so they stay local when copied.
From a separate directory, use `./simulation.toml` and `./simulation.json` for the
configuration and state. Stay in that directory when copying examples. Replace
sample IDs such as `d_123` and `m_123` with your own. For Bridge, decode the
ID from JSON with a JSON parser first. For example, the JSON string
`"imap:R\u0026D:41"` represents `imap:R&D:41`. Run
`IFS= read -r DRAFT_ID` in Bash and paste the full ID on its own line. Use
`"${DRAFT_ID:?}"` for both the draft and its confirmation. Read message IDs
the same way into `MESSAGE_ID`. This preserves spaces and apostrophes.
Keychain migration requires Bridge mode. Local migration help links to the offline Bridge guide.

### Shell completion

Generate the script for your shell with `protonmailcli completion bash`,
`protonmailcli completion zsh` or `protonmailcli completion fish`.
Regenerate installed scripts after upgrading. Bash and Zsh suggest group actions,
including `bridge account`, and shell names after `completion`. Type a dash before
the resource for global flags. Both shells complete path prefixes for `--config` and
`--state`, skip global flag values and stop at leaf arguments or `--`.
Bash keeps global values containing `=` or `:` together when locating the action.
For Bash paths, start with an unquoted prefix. Completion supports `~/` and
backslash-escaped spaces in directory names.
Neither suggests leaf flags or dynamic IDs. Fish suggests top-level commands.

## Saved email

[Inspect a saved message](eml.md) with `eml` before setup. Choose `--file` or `--stdin`. Only explicit output and profile flags apply.

## Command tree

```text
setup
doctor

eml
  headers
  contacts
  thread
  lists
  parts
  body
  extract
  check

auth
  login
  status
  logout
  migrate

draft
  create
  create-many
  update
  get
  list
  delete

message
  send
  send-many
  get
  follow-up

search
  messages
  drafts

mailbox
  list
  resolve

tag
  list
  create
  add
  remove

filter
  list
  create
  delete
  test
  apply

completion
  bash
  zsh
  fish

bridge
  account list
  account use
```

## Key subcommand contracts

New receipts for the literal `Drafts` mailbox use `imap-v2:Drafts:<uid>` to
distinguish exact names from the older `imap:Drafts:<uid>` draft alias. Other
mailbox names keep `imap:<mailbox>:<uid>`. All ID flags and manifest fields accept
both formats; reuse the returned ID unchanged.

### `setup`

Saving setup replaces the file configuration. Review existing settings first,
including custom certificate paths and send policy. Use `--dry-run` to preview.

Non-interactive setup requires `--username`. The two mode flags are mutually
exclusive. Global `--no-input` also conflicts with `--interactive`.

Interactive prompts use the setup flags as defaults. Enter keeps a supplied
password file path without echoing it. Human output names the saved file and
suggests a doctor command. A human dry run shows the target, profile, host, ports,
username and whether a password file path was supplied. It neither reads
the password file nor writes settings.

- `--interactive`
- `--non-interactive`
- `--credential-store keychain|file` (defaults to Keychain for a new interactive macOS terminal with cgo, file otherwise)
- `--tls-cert-file <path>` (trusted public certificate PEM)
- `--bridge-host <host>`
- `--bridge-smtp-port <port>`
- `--smtp-implicit-tls` starts TLS before the SMTP greeting. The interactive SMTP port answer accepts an optional `implicit` or `starttls` after the number. Setup lowercases the mode before matching it.
- `--bridge-imap-port <port>`
- `--username <email>`
- `--smtp-password-file <path>`
- `--profile <name>`

See [setup](config-and-security.md#setup) for prompt order, defaults and file handling.

### `auth login|status|logout`

File login accepts `--username` and `--password-file`. It saves local session details.
See [credential sources](config-and-security.md#runtime-credential-sources)
for account selection and password precedence.

### Keychain authentication

- `auth login [--username <username>]` prompts in a terminal without echo.
  Verify IMAP login, update and read back the item, then select that account.
  Use `auth login` again to rotate the password. File-based login retains its
  existing `--password-file` behavior.
  For Keychain, `protonmailcli --dry-run auth login` previews the selected
  account without checking IMAP. Only file mode accepts `--password-file`
  and reads the file even during a preview.
- `auth status` reports `username`, `credentialStore`, `bridge`, `status` and
  `loggedIn` for Keychain accounts. Here `loggedIn` describes a locally
  available password. No remote session is tested. Status values are
  `available`, `missing`, `authorization required` or `unavailable`.
- `auth migrate --to keychain` verifies and imports a password file, preserves
  the file and switches the configuration to Keychain. It ignores environment
  passwords. Use `--expect-account` to guard the selection.
- `auth logout [--yes]` shows the username, host and both ports before removing a Keychain item. A declined
  or missing confirmation, including terminal EOF, exits 7. Missing items count as already removed.
  With `--yes` the target still appears on stderr. Use
  `--no-input --expect-account user@example.invalid auth logout --yes`
  only after reviewing the username. File-mode logout retains the password file path.
  Configured credentials can still allow mail access.
- Global `--dry-run` on Keychain auth commands (including status) previews the username, host and both ports without login or Keychain
  access. Missing or inaccessible credentials exit 3 on mail commands.
  `--no-input` suppresses authorization UI. On other platforms and builds
  without cgo, Keychain storage is unavailable.

### `bridge account list`

- `--query <text>` filters usernames and `--active` keeps only the selected account. The top-level active username remains visible even when filtered out.
- lists known usernames and the effective account in either credential mode
  (explicit selection, login username, then configured username)
- Keychain login and migration remember usernames in the selected state file.
  Logout deletes the password and keeps the username in this list. Use
  `auth status` to check availability for the selected account.

### `bridge account use`

- `--username <email>` required
- sets active Bridge account username in state

### `doctor`

Before setup, `doctor` checks only the default loopback TCP ports. It skips
state and credentials and exits 3 with `config_missing`. JSON and plain
results include `data.ok=false`, `configPath`, `usingDefaults=true` and
`checks`. A malformed configuration remains an error without fallback.
Before setup, the port checks skip TLS negotiation and login.

With a configuration file, doctor returns grouped diagnostics for:
  - config prerequisites
  - auth prerequisites
  - Bridge TCP checks (`imap`, `smtp`) in `checks` and `doctor.bridge.checks`
  - verified handshakes in `doctor.bridge.tls` with `name`, `mode`, `ok` and
    either `version` or a failure `detail`. Both handshakes must succeed for
    `summary.bridge` to pass. No login or delivery is attempted.

When `doctor` reports `doctor_prereq_failed` or `bridge_unreachable`, JSON
retains `data.summary`, `data.checks` and `data.doctor`. A malformed configuration
(`config_error`) stops the command before diagnostics, omits `data` and exits 3.
A missing configuration uses the pre-setup checks above.

An invalid local trust file appears in `data.doctor.config.tlsCertFileError`
even when TCP checks fail. See [Bridge transport](config-and-transport.md).

- `0`: all groups pass
- `3`: config/auth prerequisite failure (`doctor_prereq_failed`)
- `4`: bridge connectivity or TLS failure (`bridge_unreachable`)

### `draft list|get|delete`

- Bridge `draft list` supports `--query`, `--from`, `--to`, `--after`, `--before`,
  `--limit` and `--cursor`. Local `draft list` accepts `--query`, `--limit` and `--cursor`.
- Both listings accept [conditions, views and reports](mail-views.md). Both get commands accept `--view` or `--fields`.
- Both `get` and `delete` require `--draft-id <id>`. See
  [scoped deletion](imap-behavior.md#scoped-deletion) for server requirements.

### `draft create`

For Bridge draft creation and follow-ups, use a unique `--idempotency-key` from
the first attempt. If interrupted, keep the state and key and follow
[draft recovery](imap-workflows.md#draft-creation-and-recovery) before retrying.

- `--to <email>` repeatable (required)
- `--subject <text>`
- exactly one of:
  - `--body <text>`
  - `--body-file <path|->`
  - `--stdin`
- `--idempotency-key <string>`

Local `draft create` accepts repeatable `--tag`. Only Bridge accepts
`--idempotency-key` for this command.

### `draft create-many`

- exactly one of:
  - `--file <path|->`
  - `--stdin`
- `--idempotency-key <string>`

See [manifest formats and key scope](agent-manifest-schemas.md) for both batch commands. Command-level keys require Bridge mode.

### `draft update`

Before updating or sending a Bridge draft, inspect its decoded body with
`draft get`. If the only available body is HTML, the CLI can expose raw
markup and hidden comments as readable plain text.

**Bridge replaces the original draft with a plain text message.** Even a
subject-only edit drops attachments, HTML formatting and Cc/Bcc recipients.
If you need to keep those, edit in a mail client that preserves them.
Omitting the subject or body reuses its decoded value. An explicit empty
`--subject ''` or `--body ''` clears the field.

- `--draft-id <id>` required
- `--subject <text>`
- optional body mutation via one of:
  - `--body <text>`
  - `--body-file <path|->`
  - `--stdin`

### `message get`

- `--message-id <id>` selects the message.
- `--password-file <path>` supplies the Bridge password file for this IMAP read.
  `PMAIL_SMTP_PASSWORD` takes precedence when set.

### `message send`

Bridge draft updates and both send commands use the selected Bridge username
as From. Check the sender before continuing. This can reveal an address that
the original draft hid behind an alias.

**Both Bridge send commands submit plain text only to the addresses in To.**
They omit attachments, HTML formatting and Cc/Bcc recipients. A successful
preview does not check for those omissions. Review the original in your mail
client and send there if you need to preserve any of these features.

- `--draft-id <id>` required
- `--confirm-send <token>` required by default in non-interactive mode unless policy permits and you supply `--force`
- `--force` (subject to safety policy)
- `--smtp-password-file <path>`
- `--idempotency-key <string>`

For Bridge replay protection, choose a unique `SEND_KEY` and supply it with
`--idempotency-key` from the first attempt. Keep the same key and state for the
same operation. An unkeyed send saves no receipt. If delivery is uncertain,
[reconcile the original attempt](imap-workflows.md#interrupted-sends) before any retry.

An SMTP rejection after intent is saved leaves a pending key that blocks replay.
Keep the receipt. Only use a fresh key after independently confirming non-delivery.

The local send simulation accepts no single-send key. Use item keys in
a local batch for replay protection.

### `message send-many`

Local mode accepts only the manifest source flags. Bridge also accepts the
password file and command key below.

- exactly one of:
  - `--file <path|->`
  - `--stdin`
- `--smtp-password-file <path>`
- `--idempotency-key <string>`

### `message follow-up`

- `--message-id <id>` required
  - accepts `imap:<mailbox>:<uid>`, `imap-v2:<mailbox>:<uid>`, or a raw local-state ID
- optional recipients via repeatable `--to <email>`
  - default recipient resolution:
    - received message: original `From`
    - sent message: original `To`
- optional `--subject <text>` override. The default retains an existing `Re:` prefix or adds one.
- body via exactly one of:
  - `--body <text>`
  - `--body-file <path|->`
  - `--stdin`
- `--idempotency-key <string>`

Bridge requires a source Message-ID for threading. See
[headers and threading](imap-workflows.md#headers-and-threading).

### `search messages|drafts`

Both backends support [mail views and reports](mail-views.md) with
`--match`, `--any`, `--exclude`, `--sort`, `--view`, `--fields`, `--report`,
`--min-count`, `--max-count`, `--group-order`, `--group-fields` and `--top`. These opt into a separate result shape. Local
search also supports `--query`, `--limit` and `--cursor`.

[Mail inspection](mail-insights.md) includes text layout, calendar groups and
ranking by a selected numeric `--group-fields` column.
[Grouped reports](mail-rollups.md) support `--group-match`, `--group-any`
and `--group-exclude` before ordering and `--top`, plus `asc:` and `desc:`
ordering on selected fields, count and key.

[Related mail](mail-clusters.md) adds `--cluster-by`, `--cluster-match`,
`--keep` and cluster fields to searches and draft listings on both backends.

[Calendar options](mail-calendar.md) add `--view calendar` and `cal-` fields,
conditions, reports and sort keys in a chosen `--calendar-zone` (default UTC).

[Link inspection](mail-links.md) adds `--view links` on message and draft reads and `--match has-url=TEST` on searches and draft lists.

[Body excerpts](mail-excerpts.md) support `--match has-line=TEST` on searches
and draft lists. Use `--view excerpts` with line options to display selected
lines on these commands and on individual message and draft reads.

The following options apply to Bridge.
See [validation order and pagination](imap-behavior.md#search-validation-order).

- `--query <text>`
- `--from <email>`
- `--to <email>`
- `--subject <text>`
- `--has-tag <name>`
- `--unread`
- `--since-id <uid>`
- `--after <date>` (`YYYY-MM-DD` or RFC3339)
- `--before <date>` (`YYYY-MM-DD` or RFC3339)
- `--limit <n>`
- `--cursor <token>`
- `--mailbox <name>` (messages only)

### `mailbox list`

Use `--query` for name or canonical ID substrings, `--prefix` for the
start of the name, `--kind system|custom` and `--sort name` for ascending
name order. Inventory text searches and prefixes ignore case. Filters
combine with AND and the count reflects the resulting list.

Bridge mailbox discovery accepts both unquoted and quoted names, including the mailbox marked for drafts.

- Returns mailbox objects with:
  - `id` (stable canonical ID)
  - `name` (server mailbox name)
  - `kind` (`system` or `custom`)

### `mailbox resolve`

- `--name <mailbox-id-or-name>` required
- Resolves by:
  - exact mailbox name
  - exact canonical mailbox ID
  - case-insensitive name (only when unique)
- Matching preserves whitespace in server names. Trimming surrounding query
  whitespace is a fallback only when it identifies one mailbox.
- `search messages --mailbox` uses the same lookup and returns the exact server
  name in its mailbox field and message IDs.
- Returns:
  - `mailbox` object (`id`, `name`, `kind`)
  - `matchedBy` (`name_exact`, `id_exact`, `name_casefold`)

Ambiguous mailbox lookups include shell-quoted exact names for a subsequent lookup.

### Tags and filters

| Command | Arguments |
| --- | --- |
| `tag list` | `--query <substring>`, `--prefix <text>` |
| `filter list` | `--query <name substring>`, `--contains <rule text substring>`, `--add-tag <exact tag>`, `--sort name\|created` |
| `tag create` | `--name <name>` |
| `tag add`, `tag remove` | `--message-id <id> --tag <name>` |
| `filter create` | `--name <name> --contains <text> --add-tag <name>` |
| `filter test`, `filter apply`, `filter delete` | `--filter-id <id>` |

Use [local audits](local-audits.md) with `--audit NAME` on `filter list`,
`filter test` and local `tag list` for rule impact, message evidence and
tag usage. The option is unavailable on `filter apply` and Bridge `tag list`.

Tag and filter list searches ignore case except for the exact target tag.
Filtered rules sort by name, or by oldest creation time with `--sort created`.
Bridge `tag list` collects user keywords from INBOX. See
[Bridge tags](imap-workflows.md#search-and-tags) and
[local filters](local-command-behavior.md#local-search-and-filters).

## I/O contract

### stdout

- Human mode uses short text for setup, Keychain status, successful Keychain
  login, logout and migration, a pre-setup doctor report and a successful doctor
  check. Migration identifies the account, host, ports and retained password file.
  Use `--json` for structured results. Other result fields appear as indented JSON. For example, `draft create`
  shows the draft ID you can pass to `draft get`, and `mailbox list` shows the
  available mailbox names and IDs. A fresh `--dry-run draft create` reports a
  creation plan with `wouldCreate`. Local previews retain `createPath: local_state`.
  In every output mode, the local draft plan retains the proposed `draft.to`,
  `draft.subject`, resolved `draft.body` (including file or stdin input), and
  `draft.tags` for review; JSON consumers can still read `.data.draft.to`.
  An untagged draft omits the optional `draft.tags` field in both preview and creation output.
  Only a stored draft has a receipt ID.
  Fresh local `tag create` and `filter create` previews also return plans with
  `action`, `wouldCreate`, and `source: local`, without IDs or creation timestamps.
  Tag plans retain `tag.name` and report `changed: true` for the proposed creation;
  filter plans retain `filter.name`, `filter.contains`, and `filter.addTag`.
  A tag that already exists instead retains its saved `tag.id` and reports `changed: false`.
  A success with no result fields prints `ok`.
  A command-level error shows its code on the first line for both LF- and
  CRLF-delimited messages. Recovery-command text on subsequent lines is preserved
  for copying. Any diagnostic fields
  follow, such as the endpoint checks in a failed `doctor` report.
  When a batch completes with failed items, its result lists each failure in
  `results[].errorCode` and `results[].error`.
- `--plain` prints one tab-delimited line of key/value pairs. Error records
  include `ok`, `error`, `message`, and `hint`. The error text fields escape
  backslash, tab, carriage return, and line feed as `\\`, `\t`, `\r`, and
  `\n`. When a result is available, the final `data` value is compact JSON.
  For an uncertain send batch it identifies the processed rows, including
  confirmed draft IDs and the row whose delivery needs reconciliation.
- `--json` emits one envelope for command results and command-specific help.
  Top-level `--help` and `--version` print text even with `--json`. Successful
  `completion bash`, `completion zsh` and `completion fish` write the shell
  script directly to stdout in every output mode.

### stderr

- diagnostics, warnings, and hints.

### Output delivery failures

For command results, a short or failed stdout write turns success into exit 1. An existing command
failure keeps its status. The CLI reports the output failure on stderr and
does not repeat the operation. If a reader closed the pipe early, a change may
already have taken effect. Inspect the result before retrying.

## JSON contract

Success:

```json
{
  "ok": true,
  "data": {},
  "meta": {
    "requestId": "req_...",
    "profile": "default",
    "durationMs": 0,
    "timestamp": "2026-02-18T00:00:00Z"
  }
}
```

Unset optional timestamps such as an unsent draft’s `sentAt` are omitted.
Bridge creation paths are `imap_append` and `smtp_move_fallback`. Bridge sends
use `smtp`. Local operations use `local_state`. Look for these fields in results.

- `draft create`: `data.createPath`
- `draft create-many`: `data.results[].createPath`
- `message send`: `data.sendPath`
- `message send-many`: `data.results[].sendPath`

Error:

```json
{
  "ok": false,
  "error": {
    "code": "validation_error",
    "category": "usage",
    "message": "...",
    "hint": "...",
    "retryable": false
  },
  "meta": {
    "requestId": "req_...",
    "profile": "default",
    "durationMs": 0,
    "timestamp": "2026-02-18T00:00:00Z"
  }
}
```

Check `error.code` and `error.retryable` before retrying. A command error
can also carry `data` with diagnostics or confirmed results. For an uncertain
delivery, [reconcile the original attempt](imap-workflows.md#interrupted-sends).

## Exit codes

- `0` success
- `1` runtime failure
- `2` usage/validation
- `3` auth/config/session
- `4` network/send failure
- `5` not found
- `6` conflict
- `7` confirmation/safety blocked
- `8` rate limit
- `10` partial success

### Draft batch credential failures

When every Bridge draft row fails with `auth_missing`, `draft create-many`
exits 3. The row error includes recovery guidance. Receipt replay preserves
the same result. Mixed successes and failures still exit 10.
